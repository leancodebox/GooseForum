package dailyStats

import (
	"context"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/queryopt"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/users"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// StatType 统计项枚举
type StatType string

const (
	StatTypeRegCount   StatType = "reg_count"   // 注册用户数
	StatTypeTopicCount StatType = "topic_count" // 主题发布数
	StatTypeReplyCount StatType = "reply_count" // 回复发布数
)

// Increment 增加统计值 (Upsert)
func Increment(date time.Time, key StatType, delta int64) error {
	return incrementWithDB(builder(), date, key, delta)
}

func incrementWithDB(db *gorm.DB, date time.Time, key StatType, delta int64) error {
	dateStr := date.Format("2006-01-02")

	return db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "stat_date"}, {Name: "stat_key"}},
		DoUpdates: clause.Assignments(map[string]any{
			fieldStatValue: gorm.Expr("? + ?", clause.Column{Table: tableName, Name: fieldStatValue}, delta),
		}),
	}).Create(map[string]any{
		"stat_date":  dateStr,
		"stat_key":   string(key),
		"stat_value": delta,
	}).Error
}

// InitStats 初始化某天的统计项（如果不存在则创建，初始值为 0）
func InitStats(date time.Time, key StatType) error {
	dateStr := date.Format("2006-01-02")

	return builder().Clauses(clause.OnConflict{
		DoNothing: true,
	}).Create(map[string]any{
		"stat_date":  dateStr,
		"stat_key":   string(key),
		"stat_value": 0,
	}).Error
}

// GetStatsInRange 获取指定时间范围内的统计项列表
func GetStatsInRange(keys []StatType, startDate, endDate string) ([]*Entity, error) {
	var results []*Entity
	err := builder().
		Where("stat_key IN ?", keys).
		Where("stat_date >= ?", startDate).
		Where("stat_date <= ?", endDate).
		Order("stat_date ASC").
		Find(&results).Error
	return results, err
}

type Totals struct {
	UserMaxID       uint64
	UserMonthCount  int64
	TopicMaxID      uint64
	TopicMonthCount int64
	PostMaxID       uint64
}

// SiteTotals keeps the historical max-ID semantics and each model's soft-delete scope.
func SiteTotals(ctx context.Context, now time.Time) (Totals, error) {
	var row Totals
	maxID := func(model any) *gorm.DB {
		return dbconnect.Connect().WithContext(ctx).Model(model).Select("id").Order(queryopt.Desc("id")).Limit(1)
	}
	err := builder().WithContext(ctx).Select(`
      COALESCE((?), 0) AS user_max_id,
      COALESCE((?), 0) AS topic_max_id,
      COALESCE((?), 0) AS post_max_id,
      COALESCE(SUM(CASE WHEN stat_key = ? THEN stat_value ELSE 0 END), 0) AS user_month_count,
      COALESCE(SUM(CASE WHEN stat_key = ? THEN stat_value ELSE 0 END), 0) AS topic_month_count`,
		maxID(&users.EntityComplete{}), maxID(&topics.Entity{}), maxID(&posts.Entity{}), StatTypeRegCount, StatTypeTopicCount).
		Where("stat_date >= ?", now.Format("2006-01")+"-01").Scan(&row).Error
	return row, err
}
