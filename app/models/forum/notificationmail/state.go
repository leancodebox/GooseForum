package notificationmail

import (
	"errors"
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/eventNotification"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/userStatistics"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type State struct {
	UserID                    uint64 `gorm:"primaryKey;autoIncrement:false"`
	Enabled                   bool
	Revision                  uint64
	Address                   string
	Types                     []string `gorm:"serializer:json;type:text"`
	Token                     string   `gorm:"size:64"`
	Visit, Sent, PendingUntil int64
	Count                     int
	Covered, Pending          uint64
	Markers                   []uint64 `gorm:"serializer:json;type:text"`
}

func (State) TableName() string { return "notification_mail_state" }

type Quota struct {
	Day    string `gorm:"primaryKey;size:10"`
	UserID uint64 `gorm:"primaryKey;autoIncrement:false"`
	Used   int
}

func (Quota) TableName() string { return "notification_mail_daily_quota" }

var ErrLimit = errors.New("interaction quota exceeded")
var ErrConflict = errors.New("subscription changed")

func Usage(now time.Time) (int, error) {
	var v Quota
	err := dbconnect.Connect().Where("day = ? AND user_id = 0", now.UTC().Format(time.DateOnly)).Find(&v).Error
	return v.Used, err
}

func reserve(tx *gorm.DB, day string, id uint64, limit int) error {
	q := Quota{Day: day, UserID: id}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&q).Error; err != nil {
		return err
	}
	r := tx.Model(&Quota{}).Where("day = ? AND user_id = ? AND used < ?", day, id, limit).Update("used", gorm.Expr("used + 1"))
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return ErrLimit
	}
	return nil
}

func Reserve(db *gorm.DB, s State, now time.Time, site, user int) error {
	day := now.UTC().Format(time.DateOnly)
	return db.Transaction(func(tx *gorm.DB) error {
		if err := reserve(tx, day, 0, site); err != nil {
			return err
		}
		if err := reserve(tx, day, s.UserID, user); err != nil {
			return err
		}
		return check(owner(tx, s).Where("enabled = ? AND visit = ? AND pending_until > ?", true, s.Visit, now.UnixMilli()).Update("pending_until", now.Add(15*time.Minute).UnixMilli()+1))
	})
}
func check(r *gorm.DB) error {
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return ErrConflict
	}
	return nil
}
func owner(tx *gorm.DB, s State) *gorm.DB {
	return tx.Model(&State{}).Where("user_id = ? AND revision = ? AND pending = ?", s.UserID, s.Revision, s.Pending)
}

func Get(id uint64) (State, error) {
	s := State{UserID: id}
	err := dbconnect.Connect().Where("user_id = ?", id).Find(&s).Error
	return s, err
}

func Save(s State) error {
	db := dbconnect.Connect()
	if s.Revision == 0 {
		s.Revision = 1
		return db.Create(&s).Error
	}
	rev := s.Revision
	s.Revision++
	return check(db.Model(&State{}).Where("user_id = ? AND revision = ?", s.UserID, rev).Select("Revision", "Types", "Enabled", "Address", "Token", "Visit").Updates(&s))
}
func Disable(id uint64, token string) error {
	if token == "" {
		return ErrConflict
	}
	// Keep the disabled subscription's token for idempotent repeat clicks.
	r := dbconnect.Connect().Model(&State{}).Where("user_id = ? AND token = ? AND enabled = ?", id, token, true).Updates(map[string]any{"enabled": false, "revision": gorm.Expr("revision + 1")})
	if r.Error != nil || r.RowsAffected == 1 {
		return r.Error
	}
	s, err := Get(id)
	if err != nil {
		return err
	}
	if s.Token == token && !s.Enabled {
		return nil
	}
	return ErrConflict
}
func Visit(id uint64, now time.Time) error {
	return dbconnect.Connect().Model(&State{}).Where("user_id = ? AND enabled = ? AND visit < ?", id, true, now.Add(-time.Minute).UnixMilli()).Update("visit", now.UnixMilli()).Error
}

func RecentlyActive(id uint64, since time.Time) (bool, error) {
	var count int64
	err := dbconnect.Connect().Model(&userStatistics.Entity{}).Where("user_id = ? AND last_active_time > ?", id, since).Count(&count).Error
	return count != 0, err
}

// Query errors must not be treated as deleted topics or posts.
func Authors(ids []uint64) (map[uint64]*users.EntityComplete, error) {
	out := make(map[uint64]*users.EntityComplete)
	if len(ids) == 0 {
		return out, nil
	}
	var authors []*users.EntityComplete
	if err := dbconnect.Connect().Select("id", "username", "nickname", "avatar_url", "restriction_status", "restriction_until").Where("id IN ?", ids).Find(&authors).Error; err != nil {
		return nil, err
	}
	for _, v := range authors {
		out[v.Id] = v
	}
	return out, nil
}

func Sources(tids, pids []uint64) (map[uint64]topics.Entity, map[uint64]*posts.Entity, error) {
	var ts []topics.Entity
	var ps []*posts.Entity
	db := dbconnect.Connect()
	if err := db.Where("id IN ?", tids).Find(&ts).Error; err != nil {
		return nil, nil, err
	}
	if err := db.Where("id IN ?", pids).Find(&ps).Error; err != nil {
		return nil, nil, err
	}
	tm := make(map[uint64]topics.Entity, len(ts))
	pm := make(map[uint64]*posts.Entity, len(ps))
	for _, t := range ts {
		tm[t.Id] = t
	}
	for _, p := range ps {
		pm[p.Id] = p
	}
	return tm, pm, nil
}

func Candidates(s State, now time.Time, ids []uint64) ([]eventNotification.Entity, error) {
	var rows []eventNotification.Entity
	q := dbconnect.Connect().Where("user_id = ? AND is_read = ? AND id > ? AND created_at > ? AND event_type IN ?", s.UserID, false, s.Covered, time.UnixMilli(max(s.Visit, now.Add(-24*time.Hour).UnixMilli())), s.Types)
	if ids != nil {
		q = q.Where("id IN ?", ids)
	}
	err := q.Order("id desc").Limit(150).Find(&rows).Error
	return rows, err
}

func UnreadMarkers(s State) ([]eventNotification.Entity, error) {
	var rows []eventNotification.Entity
	if len(s.Markers) == 0 {
		return nil, nil
	}
	err := dbconnect.Connect().Where("user_id = ? AND is_read = ? AND id IN ?", s.UserID, false, s.Markers).Find(&rows).Error
	return rows, err
}

func Enqueue(s State, now time.Time, add func(*gorm.DB) (uint64, error)) error {
	return dbconnect.Connect().Transaction(func(tx *gorm.DB) error {
		id, err := add(tx)
		if err != nil {
			return err
		}
		return check(owner(tx, s).Where("covered = ? AND sent = ? AND pending_until <= ?", s.Covered, s.Sent, now.UnixMilli()).Updates(map[string]any{"pending": id, "pending_until": now.Add(15 * time.Minute).UnixMilli()}))
	})
}

func Finish(s State, success bool) error {
	fields := []string{"Pending", "PendingUntil", "Covered"}
	if success {
		fields = append(fields, "Count", "Sent", "Markers")
	}
	// A preference edit during SMTP must not lose the successful send timestamp.
	q := dbconnect.Connect().Model(&State{}).Where("user_id = ? AND pending = ?", s.UserID, s.Pending)
	s.Pending = 0
	s.PendingUntil = 0
	return check(q.Select(fields).Updates(&s))
}
