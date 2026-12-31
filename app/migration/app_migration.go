package migration

import (
	"context"
	"errors"
	"fmt"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroups"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"gorm.io/gorm"
	"log/slog"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/connect/meiliconnect"
	paniclog "github.com/leancodebox/GooseForum/app/bundles/recovery"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/service/badgeservice"
	"github.com/leancodebox/GooseForum/app/service/datamigration"
	"github.com/leancodebox/GooseForum/app/service/searchservice"
	"github.com/leancodebox/GooseForum/app/service/topicrankservice"
)

// Allocate migration versions for release upgrades, not each development edit.
// Unreleased steps may be consolidated only after confirming none were deployed.
// Once deployed, preserve their numbers and behavior; append new migrations instead.
func runVersionedDataMigrations() error {
	currentVersion, err := migrationCursor(dbconnect.Connect())
	if err != nil {
		return fmt.Errorf("read migration cursor: %w", err)
	}
	if currentVersion >= pageConfig.AppMigrationVersion {
		return nil
	}

	slog.Info("app migration start", "currentVersion", currentVersion, "targetVersion", pageConfig.AppMigrationVersion)
	if currentVersion < 1 {
		if err := datamigration.EnsureDefaultData(); err != nil {
			return fmt.Errorf("seed default data: %w", err)
		}
		result := datamigration.RebuildReplyMarkdown()
		slog.Info("app migration rebuild reply markdown done", "processed", result.Processed, "skipped", result.Skipped, "failed", result.Failed)
		if result.Failed > 0 {
			slog.Error("app migration rebuild reply markdown has failures", "failed", result.Failed)
			return fmt.Errorf("rebuild reply markdown: %d failures", result.Failed)
		}
		if err := syncMigrationVersion(1); err != nil {
			return err
		}
		currentVersion = 1
	}
	if currentVersion < 2 {
		result := datamigration.BackfillReplySequence()
		slog.Info("app migration backfill reply sequence done", "articles", result.Articles, "replies", result.Replies, "skipped", result.Skipped, "failed", result.Failed)
		if result.Failed > 0 {
			slog.Error("app migration backfill reply sequence has failures", "failed", result.Failed, "lastFailed", result.LastFailed)
			return fmt.Errorf("backfill reply sequence: last failed topic %d", result.LastFailed)
		}
		if err := syncMigrationVersion(2); err != nil {
			return err
		}
		currentVersion = 2
	}
	if currentVersion < 3 {
		result := datamigration.BackfillArticleUserAction()
		slog.Info("app migration backfill article user action done", "processed", result.Processed, "skipped", result.Skipped, "failed", result.Failed)
		if result.Failed > 0 {
			slog.Error("app migration backfill article user action has failures", "failed", result.Failed)
			return fmt.Errorf("backfill article user action: %d failures", result.Failed)
		}
		if err := syncMigrationVersion(3); err != nil {
			return err
		}
		currentVersion = 3
	}
	if currentVersion < 4 {
		result := datamigration.MigrateSiteChromeContent()
		slog.Info("app migration site chrome content done", "migrated", result.Migrated, "failed", result.Failed)
		if result.Failed > 0 {
			slog.Error("app migration site chrome content has failures", "failed", result.Failed)
			return fmt.Errorf("migrate site chrome content: %d failures", result.Failed)
		}
		if err := syncMigrationVersion(4); err != nil {
			return err
		}
		currentVersion = 4
	}
	if currentVersion < 5 {
		result := datamigration.BackfillTopicPostModel()
		slog.Info("app migration topic post model done", "topics", result.Topics, "posts", result.Posts, "categories", result.Categories, "topicCategoryIndexes", result.TopicCategoryIndexes, "topicUserActions", result.TopicUserActions, "topicUserStats", result.TopicUserStats, "mappings", result.Mappings, "notifications", result.Notifications, "reportsChecked", result.ReportsChecked, "reportsMissing", result.ReportsMissing, "moderationLogs", result.ModerationLogs, "moderationLogsMissing", result.ModerationLogsMissing, "skipped", result.Skipped, "failed", result.Failed, "lastFailed", result.LastFailed)
		if result.Failed > 0 {
			slog.Error("app migration topic post model has failures", "failed", result.Failed, "lastFailed", result.LastFailed)
			return fmt.Errorf("backfill topic post model: %s", result.LastFailed)
		}
		if err := syncMigrationVersion(5); err != nil {
			return err
		}
		currentVersion = 5
	}
	if currentVersion < 6 {
		result := datamigration.BackfillModerationLogsTopicPost()
		slog.Info("app migration moderation log topic post migration done", "moderationLogs", result.ModerationLogs, "moderationLogsMissing", result.ModerationLogsMissing, "failed", result.Failed, "lastFailed", result.LastFailed)
		if result.Failed > 0 {
			slog.Error("app migration moderation log topic post migration has failures", "failed", result.Failed, "lastFailed", result.LastFailed)
			return fmt.Errorf("backfill moderation log topic post: %s", result.LastFailed)
		}
		if err := syncMigrationVersion(6); err != nil {
			return err
		}
		currentVersion = 6
	}
	if currentVersion < 7 {
		result := datamigration.BackfillFileUsagesTopicPost()
		slog.Info("app migration file usage topic post migration done", "fileUsages", result.FileUsages, "fileUsagesMissing", result.FileUsagesMissing, "failed", result.Failed, "lastFailed", result.LastFailed)
		if result.Failed > 0 {
			slog.Error("app migration file usage topic post migration has failures", "failed", result.Failed, "lastFailed", result.LastFailed)
			return fmt.Errorf("backfill file usages topic post: %s", result.LastFailed)
		}
		if err := syncMigrationVersion(7); err != nil {
			return err
		}
		currentVersion = 7
	}
	if currentVersion < 8 {
		result := datamigration.MigrateTopicCountNaming()
		slog.Info("app migration topic count naming done", "userStatisticsMigrated", result.UserStatisticsMigrated, "dailyStatsMigrated", result.DailyStatsMigrated, "failed", result.Failed, "lastFailed", result.LastFailed)
		if result.Failed > 0 {
			slog.Error("app migration topic count naming has failures", "failed", result.Failed, "lastFailed", result.LastFailed)
			return fmt.Errorf("migrate topic count naming: %s", result.LastFailed)
		}
		if err := syncMigrationVersion(8); err != nil {
			return err
		}
		currentVersion = 8
	}
	if currentVersion < 9 {
		result := datamigration.MigrateTopicSearchIndex()
		slog.Info("app migration topic search index done", "skipped", result.Skipped, "rebuilt", result.Rebuilt, "processed", result.ProcessedCount, "failedCount", result.FailedCount, "legacyIndexDeleteTried", result.LegacyIndexDeleteTried, "legacyIndexDeleted", result.LegacyIndexDeleted, "failed", result.Failed, "lastFailed", result.LastFailed)
		if result.Failed > 0 || result.FailedCount > 0 {
			slog.Error("app migration topic search index has failures", "failed", result.Failed, "failedCount", result.FailedCount, "lastFailed", result.LastFailed)
			slog.Warn("app migration topic search index skipped failure", "err", result.LastFailed)
		}
		if err := syncMigrationVersion(9); err != nil {
			return err
		}
		currentVersion = 9
	}
	if currentVersion < 10 {
		result := datamigration.DropReportLegacyColumns()
		slog.Info("app migration report legacy columns done", "articleIDColumnDropped", result.ArticleIDColumnDropped, "statusArticleIndexDrop", result.StatusArticleIndexDrop, "articleIndexDrop", result.ArticleIndexDrop, "failed", result.Failed, "lastFailed", result.LastFailed)
		if result.Failed > 0 {
			slog.Error("app migration report legacy columns has failures", "failed", result.Failed, "lastFailed", result.LastFailed)
			return fmt.Errorf("drop report legacy columns: %s", result.LastFailed)
		}
		if err := syncMigrationVersion(10); err != nil {
			return err
		}
		currentVersion = 10
	}
	if currentVersion < 11 {
		result := datamigration.MigratePointsRecordAction()
		slog.Info("app migration points record action done", "backfilled", result.Backfilled, "changeReasonColumnDropped", result.ChangeReasonColumnDropped, "failed", result.Failed, "lastFailed", result.LastFailed)
		if result.Failed > 0 {
			slog.Error("app migration points record action has failures", "failed", result.Failed, "lastFailed", result.LastFailed)
			return fmt.Errorf("migrate points record action: %s", result.LastFailed)
		}
		if err := syncMigrationVersion(11); err != nil {
			return err
		}
		currentVersion = 11
	}
	if currentVersion < 12 {
		result := datamigration.RebuildPostMarkdown()
		slog.Info("app migration rebuild post markdown done", "processed", result.Processed, "failed", result.Failed, "lastFailed", result.LastFailed)
		if result.Failed > 0 {
			slog.Error("app migration rebuild post markdown has failures", "failed", result.Failed, "lastFailed", result.LastFailed)
			return fmt.Errorf("rebuild post markdown: %s", result.LastFailed)
		}
		if err := syncMigrationVersion(12); err != nil {
			return err
		}
		currentVersion = 12
	}
	if currentVersion < 13 {
		result := datamigration.BackfillAccessControlDefaults()
		slog.Info("app migration access control defaults done", "groups", result.Groups, "categories", result.Categories, "grants", result.Grants, "failed", result.Failed, "lastFailed", result.LastFailed)
		if result.Failed > 0 {
			slog.Error("app migration access control defaults has failures", "failed", result.Failed, "lastFailed", result.LastFailed)
			return fmt.Errorf("backfill access control defaults: %s", result.LastFailed)
		}
		if err := syncMigrationVersion(13); err != nil {
			return err
		}
		currentVersion = 13
	}
	if currentVersion < 14 {
		result := datamigration.BackfillUserActivityTopicIDs()
		slog.Info("app migration user activity topic ids done", "topics", result.Topics, "posts", result.Posts, "missing", result.Missing, "failed", result.Failed, "lastFailed", result.LastFailed)
		if result.Failed > 0 {
			slog.Error("app migration user activity topic ids has failures", "failed", result.Failed, "lastFailed", result.LastFailed)
			return fmt.Errorf("backfill user activity topic ids: %s", result.LastFailed)
		}
		if err := syncMigrationVersion(14); err != nil {
			return err
		}
		currentVersion = 14
	}
	if currentVersion < 15 {
		result := datamigration.BackfillNotificationTopicIDs()
		slog.Info("app migration notification topic ids done", "updated", result.Updated, "failed", result.Failed, "lastFailed", result.LastFailed)
		if result.Failed > 0 {
			slog.Error("app migration notification topic ids has failures", "failed", result.Failed, "lastFailed", result.LastFailed)
			return fmt.Errorf("backfill notification topic ids: %s", result.LastFailed)
		}
		if err := syncMigrationVersion(15); err != nil {
			return err
		}
		currentVersion = 15
	}
	if currentVersion < 16 {
		result := datamigration.BackfillTopicMainCategory()
		slog.Info("app migration topic main category done", "updated", result.Updated, "orphaned", result.Orphaned, "failed", result.Failed, "lastFailed", result.LastFailed)
		if result.Failed > 0 {
			slog.Error("app migration topic main category has failures", "failed", result.Failed, "lastFailed", result.LastFailed)
			return fmt.Errorf("backfill topic main category: %s", result.LastFailed)
		}
		logTopicMainCategorySearchIndex("topic main category")
		if err := syncMigrationVersion(16); err != nil {
			return err
		}
		currentVersion = 16
	}
	if currentVersion < 17 {
		result := datamigration.EnforceSingleRestrictedTopicCategory()
		slog.Info("app migration single restricted topic category done", "updated", result.Updated, "removedCategoryLinks", result.RemovedCategoryLinks, "failed", result.Failed, "lastFailed", result.LastFailed)
		if result.Failed > 0 {
			slog.Error("app migration single restricted topic category has failures", "failed", result.Failed, "lastFailed", result.LastFailed)
			return fmt.Errorf("enforce single restricted topic category: %s", result.LastFailed)
		}
		// Always retry the search rebuild while v17 is pending. The database repair
		// may have committed on a previous start whose search rebuild then failed.
		logTopicMainCategorySearchIndex("single restricted topic category")
		if err := syncMigrationVersion(17); err != nil {
			return err
		}
		currentVersion = 17
	}
	if currentVersion < 18 {
		result := datamigration.EnsurePostingSettingsTopicLimit()
		slog.Info("app migration posting settings topic limit done", "updated", result.Updated, "skipped", result.Skipped, "failed", result.Failed, "lastFailed", result.LastFailed)
		if result.Failed > 0 {
			slog.Error("app migration posting settings topic limit has failures", "failed", result.Failed, "lastFailed", result.LastFailed)
			return fmt.Errorf("migrate posting settings topic limit: %s", result.LastFailed)
		}
		if err := syncMigrationVersion(18); err != nil {
			return err
		}
		currentVersion = 18
	}
	if currentVersion < 19 {
		result := datamigration.BackfillCategoryTopicCounts()
		slog.Info("app migration category topic counts done", "categories", result.Categories, "failed", result.Failed, "lastFailed", result.LastFailed)
		if result.Failed > 0 {
			slog.Error("app migration category topic counts has failures", "failed", result.Failed, "lastFailed", result.LastFailed)
			return fmt.Errorf("backfill category topic counts: %s", result.LastFailed)
		}
		if err := syncMigrationVersion(19); err != nil {
			return err
		}
		currentVersion = 19
	}
	if currentVersion < 20 {
		result := datamigration.EnforceOAuthBindingUniqueness()
		slog.Info("app migration OAuth binding uniqueness done", "duplicatesRemoved", result.DuplicatesRemoved, "failed", result.Failed, "lastFailed", result.LastFailed)
		if result.Failed > 0 {
			return fmt.Errorf("enforce OAuth binding uniqueness: %s", result.LastFailed)
		}
		if err := datamigration.ClearStoredOAuthTokens(); err != nil {
			return fmt.Errorf("clear stored OAuth tokens: %w", err)
		}
		if err := syncMigrationVersion(20); err != nil {
			return err
		}
		currentVersion = 20
	}
	if currentVersion < 21 {
		result := datamigration.MigrateLegacyOAuthSettings()
		slog.Info("app migration legacy OAuth settings done", "migrated", result.Migrated, "skipped", result.Skipped, "failed", result.Failed, "lastFailed", result.LastFailed)
		if result.Failed > 0 {
			return fmt.Errorf("migrate legacy OAuth settings: %s", result.LastFailed)
		}
		if err := syncMigrationVersion(21); err != nil {
			return err
		}
		currentVersion = 21
	}
	if currentVersion < 22 {
		if err := topicrankservice.Backfill(context.Background()); err != nil {
			return fmt.Errorf("backfill topic ranks: %w", err)
		}
		if err := syncMigrationVersion(22); err != nil {
			return err
		}
		currentVersion = 22
	}
	if currentVersion < 23 {
		if err := datamigration.MigrateTopicRankSchedule(context.Background()); err != nil {
			return fmt.Errorf("migrate topic rank schedule: %w", err)
		}
		if err := syncMigrationVersion(23); err != nil {
			return err
		}
		currentVersion = 23
	}
	if currentVersion < 24 {
		if err := syncMigrationVersion(24); err != nil {
			return err
		}
		currentVersion = 24
		// Search is optional. Attempt the rebuild without delaying startup;
		// operators can rebuild manually if this attempt fails or is interrupted.
		if meiliconnect.IsConfigured() {
			go rebuildReplySearchIndex()
		}
	}
	if currentVersion < 25 {
		if err := datamigration.InitializeTrustLevels(); err != nil {
			return err
		}
		if err := syncMigrationVersion(25); err != nil {
			return err
		}
		currentVersion = 25
	}
	if currentVersion < 26 {
		if err := datamigration.MigrateParticipationSettings(); err != nil {
			return err
		}
		if err := syncMigrationVersion(26); err != nil {
			return err
		}
		currentVersion = 26
	}
	if currentVersion < 27 {
		if err := datamigration.MigrateRegistrationCooldown(); err != nil {
			return err
		}
		if err := syncMigrationVersion(27); err != nil {
			return err
		}
		currentVersion = 27
	}
	if currentVersion < 28 {
		if err := datamigration.MigrateAttachments(); err != nil {
			return err
		}
		if err := syncMigrationVersion(28); err != nil {
			return err
		}
		currentVersion = 28
	}
	if currentVersion < 29 {
		if err := datamigration.MigrateAttachmentPermissions(); err != nil {
			return err
		}
		if err := syncMigrationVersion(29); err != nil {
			return err
		}
		currentVersion = 29
	}
	if currentVersion < 30 {
		if err := datamigration.PrunePostHistory(); err != nil {
			return err
		}
		if err := syncMigrationVersion(30); err != nil {
			return err
		}
		currentVersion = 30
	}
	if currentVersion < 31 {
		if err := migrateBadgeStatsWithDB(dbconnect.Connect(), badgeservice.SystemCodes()); err != nil {
			return err
		}
		currentVersion = 31
	}
	if currentVersion < 32 {
		logTopicMainCategorySearchIndex("question filters")
		if err := syncMigrationVersion(32); err != nil {
			return err
		}
		currentVersion = 32
	}
	if currentVersion < 33 {
		if err := syncMigrationVersion(33); err != nil {
			return err
		}
		currentVersion = 33
	}
	if currentVersion < 34 {
		if err := datamigration.MoveRegistrationAgreements(dbconnect.Connect()); err != nil {
			return err
		}
		if err := syncMigrationVersion(34); err != nil {
			return err
		}
		currentVersion = 34
	}
	if currentVersion < 35 {
		cfg := pageConfig.GetConfigByPageType(pageConfig.PostingSettings, pageConfig.PostingContent{})
		if err := migrateLinkPreviews(dbconnect.Connect(), cfg.Onebox.Domains); err != nil {
			return fmt.Errorf("migrate link previews: %w", err)
		}
		if err := syncMigrationVersion(35); err != nil {
			return err
		}
		currentVersion = 35
	}
	if currentVersion < 36 {
		if err := migrateTopicListIndex(dbconnect.Connect()); err != nil {
			return fmt.Errorf("migrate topic list index: %w", err)
		}
		currentVersion = 36
	}
	if currentVersion < 37 {
		if err := migrateServerTopicListIndex(dbconnect.Connect()); err != nil {
			return fmt.Errorf("migrate server topic list index: %w", err)
		}
		currentVersion = 37
	}
	slog.Info("app migration end", "version", currentVersion)
	return nil
}

func rebuildReplySearchIndex() {
	defer paniclog.Recover("reply_search_index_migration")
	result, err := searchservice.BuildMeilisearchIndex()
	if err != nil {
		slog.Warn("app migration reply search index rebuild skipped failure", "err", err)
		return
	}
	if result.FailedCount > 0 {
		slog.Warn("app migration reply search index partially rebuilt", "processed", result.ProcessedCount, "failedCount", result.FailedCount)
		return
	}
	slog.Info("app migration reply search index done", "processed", result.ProcessedCount)
}

func logTopicMainCategorySearchIndex(stage string) {
	searchResult := datamigration.RebuildTopicMainCategorySearchIndex()
	slog.Info("app migration "+stage+" search index done", "skipped", searchResult.Skipped, "rebuilt", searchResult.Rebuilt, "processed", searchResult.ProcessedCount, "failedCount", searchResult.FailedCount, "failed", searchResult.Failed, "lastFailed", searchResult.LastFailed)
	if searchResult.Failed > 0 || searchResult.FailedCount > 0 {
		slog.Error("app migration "+stage+" search index has failures", "failed", searchResult.Failed, "failedCount", searchResult.FailedCount, "lastFailed", searchResult.LastFailed)
		slog.Warn("app migration "+stage+" search index skipped failure", "err", searchResult.LastFailed)
	}
}

func syncMigrationVersion(version uint32) error {
	if err := pageConfig.SyncMigrationVersionWithDB(dbconnect.Connect(), version); err != nil {
		return fmt.Errorf("persist app migration version %d: %w", version, err)
	}
	return nil
}

// Pre-version installations can contain articles, but not migrated topics or access groups.
func migrationCursor(db *gorm.DB) (uint32, error) {
	version, err := pageConfig.GetMigrationVersionWithDB(db)
	missing := errors.Is(err, gorm.ErrRecordNotFound)
	if !missing && (err != nil || version != 0) {
		return version, err
	}
	for _, model := range []any{&topics.Entity{}, &accessGroups.Entity{}} {
		var found int
		result := db.Unscoped().Model(model).Select("1").Limit(1).Scan(&found)
		if result.Error != nil {
			return 0, result.Error
		}
		if found != 0 {
			return 0, errors.New("missing migration history in populated database; verify backup before upgrading")
		}
	}
	if missing {
		return 0, db.Create(&pageConfig.Entity{PageType: pageConfig.Migration, Config: "0"}).Error
	}
	return 0, nil
}
