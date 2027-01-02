package solutions

import (
	"context"
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"time"

	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/topictimers"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Solution struct {
	ID           uint64             `gorm:"primaryKey"`
	TopicID      uint64             `gorm:"not null;uniqueIndex"`
	TopicTimerID *uint64            `gorm:"uniqueIndex:uq_topic_solutions_timer"`
	CreatedAt    time.Time          `gorm:"not null"`
	UpdatedAt    time.Time          `gorm:"not null"`
	Topic        *topics.Entity     `gorm:"foreignKey:TopicID;constraint:OnDelete:CASCADE"`
	Timer        *topictimers.Timer `gorm:"foreignKey:TopicTimerID;constraint:OnDelete:SET NULL"`
}

func (Solution) TableName() string { return "topic_solutions" }

type Answer struct {
	ID         uint64                `gorm:"primaryKey;index:idx_solution_answers_solution_id_id,priority:2"`
	SolutionID uint64                `gorm:"not null;index:idx_solution_answers_solution_id_id,priority:1"`
	PostID     uint64                `gorm:"not null;uniqueIndex"`
	AcceptedBy uint64                `gorm:"not null"`
	CreatedAt  time.Time             `gorm:"not null"`
	Solution   *Solution             `gorm:"foreignKey:SolutionID;constraint:OnDelete:CASCADE"`
	Accepter   *users.EntityComplete `gorm:"foreignKey:AcceptedBy;constraint:OnDelete:RESTRICT"`
}

func (Answer) TableName() string { return "topic_solution_answers" }

type VisibleAnswer struct {
	PostID        uint64 `json:"postId"`
	PostNo        uint64 `json:"postNo"`
	Content       string `json:"-"`
	SourceVersion uint8  `json:"-"`
	Excerpt       string `json:"excerpt"`
}

func Visible(topicID uint64) ([]VisibleAnswer, error) {
	return VisibleWithDB(dbconnect.Connect(), topicID)
}

func VisibleWithDB(db *gorm.DB, topicID uint64) ([]VisibleAnswer, error) {
	var rows []VisibleAnswer
	err := db.Table("topic_solutions s").Select("p.id AS post_id, p.post_no, p.content, p.source_version").
		Joins("JOIN topic_solution_answers a ON a.solution_id = s.id").
		Joins("JOIN posts p ON p.id = a.post_id AND p.topic_id = s.topic_id").
		Where("s.topic_id = ? AND p.deleted_at IS NULL AND p.process_status = 0 AND p.post_no > 1", topicID).
		Order("a.id").Scan(&rows).Error
	return rows, err
}

func SolvedIDs(ctx context.Context, ids []uint64) (map[uint64]bool, error) {
	return SolvedIDsWithDB(dbconnect.Connect().WithContext(ctx), ids)
}

func SolvedIDsWithDB(db *gorm.DB, ids []uint64) (map[uint64]bool, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var solved []uint64
	if err := db.Model(&Solution{}).Where("topic_id IN ?", ids).Pluck("topic_id", &solved).Error; err != nil {
		return nil, err
	}
	result := make(map[uint64]bool, len(solved))
	for _, id := range solved {
		result[id] = true
	}
	return result, nil
}

// Lock the same topic before changing its type, accepted answer, or answer visibility.
func LockTopic(db *gorm.DB, id uint64) (topics.Entity, error) {
	var topic topics.Entity
	err := db.Clauses(clause.Locking{Strength: "UPDATE"}).First(&topic, id).Error
	return topic, err
}

// Accept adds one reply to the current solution while the caller holds the topic lock.
func Accept(tx *gorm.DB, topicID, actorID, postID uint64, closeDays int) error {
	var eligible int64
	if err := tx.Table("posts").Where("id = ? AND topic_id = ? AND post_no > 1 AND process_status = 0 AND deleted_at IS NULL", postID, topicID).Count(&eligible).Error; err != nil {
		return err
	}
	if eligible != 1 {
		return gorm.ErrRecordNotFound
	}
	var current Solution
	result := tx.Where(Solution{TopicID: topicID}).FirstOrCreate(&current)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 1 && closeDays > 0 {
		duration := time.Duration(closeDays) * 24 * time.Hour
		timer := topictimers.Timer{
			TopicID: topicID, Action: topictimers.Close, DurationMinutes: int(duration / time.Minute),
			ExecuteAt: current.CreatedAt.UTC().Add(duration),
		}
		if err := tx.Create(&timer).Error; err != nil {
			return err
		}
		if err := tx.Model(&current).UpdateColumn("topic_timer_id", timer.ID).Error; err != nil {
			return err
		}
	}
	answer := Answer{SolutionID: current.ID, PostID: postID, AcceptedBy: actorID}
	return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "post_id"}}, DoNothing: true}).Create(&answer).Error
}

func Remove(tx *gorm.DB, topicID uint64) error {
	sub := tx.Model(&Solution{}).Select("id").Where("topic_id = ?", topicID)
	if err := tx.Where("solution_id IN (?)", sub).Delete(&Answer{}).Error; err != nil {
		return err
	}
	if err := tx.Where("topic_id = ?", topicID).Delete(&Solution{}).Error; err != nil {
		return err
	}
	return tx.Where("topic_id = ?", topicID).Delete(&topictimers.Timer{}).Error
}

// RemovePost revokes one answer while holding the topic lock.
func RemovePost(tx *gorm.DB, topicID, postID uint64) error {
	solution := tx.Model(&Solution{}).Select("id").Where("topic_id = ?", topicID)
	r := tx.Where("post_id = ? AND solution_id IN (?)", postID, solution).Delete(&Answer{})
	if r.Error != nil || r.RowsAffected == 0 {
		return r.Error
	}
	r = tx.Where("topic_id = ? AND NOT EXISTS (SELECT 1 FROM topic_solution_answers WHERE solution_id = topic_solutions.id)", topicID).Delete(&Solution{})
	if r.Error != nil || r.RowsAffected == 0 {
		return r.Error
	}
	return tx.Where("topic_id = ? AND action = ?", topicID, topictimers.Close).Delete(&topictimers.Timer{}).Error
}
