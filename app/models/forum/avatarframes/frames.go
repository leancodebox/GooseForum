package avatarframes

import (
	"errors"
	"time"

	db "github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Frame struct {
	Code    string `gorm:"primaryKey;size:64" json:"code"`
	Name    string `gorm:"size:80;not null" json:"name"`
	URL     string `gorm:"size:1024;not null" json:"url"`
	Enabled bool   `gorm:"not null" json:"enabled"`
	SVGData []byte `json:"-"`
}

func (Frame) TableName() string { return "avatar_frames" }

type Grant struct {
	ID           uint64     `gorm:"index:idx_frame_history,priority:2" json:"id"`
	UserID       uint64     `gorm:"not null;index:idx_frame_owner,priority:1" json:"userId"`
	Code         string     `gorm:"size:64;not null;index:idx_frame_owner,priority:2;index:idx_frame_history,priority:1" json:"code"`
	Wearer       *uint64    `gorm:"->;-:migration" json:"wearer,omitempty"`
	Reason       string     `gorm:"size:255" json:"reason"`
	GrantedBy    uint64     `json:"grantedBy"`
	GrantedAt    time.Time  `json:"grantedAt"`
	ExpiresAt    *time.Time `json:"expiresAt,omitempty"`
	RevokedBy    uint64     `json:"revokedBy,omitempty"`
	RevokedAt    *time.Time `json:"revokedAt,omitempty"`
	RevokeReason string     `gorm:"size:255" json:"revokeReason,omitempty"`
}

func (Grant) TableName() string { return "user_avatar_frames" }

func Seed(conn *gorm.DB) error {
	staticCodes := []string{"goose", "crown"}
	var frames []Frame
	for _, code := range staticCodes {
		frames = append(frames, Frame{Code: code, Name: code, URL: "/static/frames/" + code + ".svg", Enabled: true})
	}
	for _, code := range []string{"peek", "comet"} {
		frames = append(frames, Frame{Code: code, Name: code, URL: "/static/frames/motion/" + code + ".svg", Enabled: true})
	}
	if err := conn.Clauses(clause.OnConflict{DoNothing: true}).Create(&frames).Error; err != nil {
		return err
	}
	for _, code := range staticCodes {
		base := "/static/frames/" + code
		if err := conn.Model(&Frame{}).Where("code = ? AND url = ?", code, base+".webp").
			Update("url", base+".svg").Error; err != nil {
			return err
		}
	}
	return nil
}

func List() ([]Frame, error) {
	frames := []Frame{}
	err := db.Connect().Omit("SVGData").Order("CASE code WHEN 'goose' THEN 1 WHEN 'peek' THEN 2 WHEN 'crown' THEN 3 WHEN 'comet' THEN 4 ELSE 5 END, code").Find(&frames).Error
	return frames, err
}
func Create(f Frame) error { return db.Connect().Create(&f).Error }
func SVG(code string) ([]byte, error) {
	var frame Frame
	err := db.Connect().Select("svg_data").Where("code = ? AND svg_data IS NOT NULL", code).First(&frame).Error
	return frame.SVGData, err
}

func Toggle(code string, enabled bool) error {
	return db.Connect().Model(&Frame{}).Where("code = ?", code).Update("enabled", enabled).Error
}

func active(q *gorm.DB) *gorm.DB {
	return activeAt(q, time.Now())
}

func activeAt(q *gorm.DB, now time.Time) *gorm.DB {
	return q.Where("revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?)", now)
}

func Owned(uid uint64) ([]Grant, error) {
	items := []Grant{}
	err := active(db.Connect().Model(&Grant{})).
		Select("user_avatar_frames.*, users.id AS wearer").
		Joins("LEFT JOIN users ON users.id = user_avatar_frames.user_id AND users.worn_frame_grant_id = user_avatar_frames.id").
		Where("user_avatar_frames.user_id = ?", uid).
		Order("user_avatar_frames.id DESC").Find(&items).Error
	return items, err
}
func History(code string, before uint64) ([]Grant, error) {
	items := []Grant{}
	q := db.Connect().Where("code = ?", code)
	if before != 0 {
		q = q.Where("id < ?", before)
	}
	err := q.Order("id DESC").Limit(30).Find(&items).Error
	return items, err
}

type Display struct {
	Wearer    uint64     `json:"userId"`
	URL       string     `json:"url"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
}

func displayQuery(q *gorm.DB, ids []uint64) *gorm.DB {
	return active(q.Model(&Grant{})).Select("users.id AS wearer, avatar_frames.url, expires_at").
		Joins("JOIN users ON users.id = user_avatar_frames.user_id AND users.worn_frame_grant_id = user_avatar_frames.id").
		Joins("JOIN avatar_frames ON avatar_frames.code = user_avatar_frames.code").
		Where("users.deleted_at IS NULL AND users.id IN ? AND avatar_frames.enabled = ?", ids, true)
}
func Displays(ids []uint64) ([]Display, error) {
	out := []Display{}
	err := displayQuery(db.Connect(), ids).Scan(&out).Error
	return out, err
}

func lockUser(tx *gorm.DB, uid uint64) error {
	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").First(&users.EntityComplete{}, uid).Error
}
func Give(g Grant) error {
	return db.Connect().Transaction(func(tx *gorm.DB) error {
		if err := lockUser(tx, g.UserID); err != nil {
			return err
		}
		if err := tx.Select("code").Where("code = ? AND enabled = ?", g.Code, true).First(&Frame{}).Error; err != nil {
			return err
		}
		var count int64
		if err := active(tx.Model(&Grant{})).Where("user_id = ? AND code = ?", g.UserID, g.Code).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return errors.New("already granted")
		}
		return tx.Create(&g).Error
	})
}
func Revoke(id, actor uint64, reason string) error {
	r := active(db.Connect().Model(&Grant{})).Where("id = ?", id).Updates(map[string]any{"revoked_at": time.Now(), "revoked_by": actor, "revoke_reason": reason})
	if r.Error == nil && r.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return r.Error
}
func Wear(uid, id uint64) error {
	q := db.Connect().Model(&users.EntityComplete{}).Where("id = ?", uid)
	if id != 0 {
		allowed := active(db.Connect().Model(&Grant{})).Select("user_id").
			Joins("JOIN avatar_frames ON avatar_frames.code = user_avatar_frames.code").
			Where("user_avatar_frames.id = ? AND avatar_frames.enabled = ?", id, true)
		q = q.Where("id IN (?)", allowed)
	}
	result := q.Session(&gorm.Session{}).Update("worn_frame_grant_id", id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 && id != 0 {
		// MySQL may report zero for an unchanged, still-valid selection.
		var count int64
		err := q.Where("worn_frame_grant_id = ?", id).Count(&count).Error
		if err != nil {
			return err
		}
		if count == 0 {
			return gorm.ErrRecordNotFound
		}
	}
	return nil
}
