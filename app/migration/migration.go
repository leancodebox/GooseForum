package migration

import (
	_ "embed"
	"fmt"
	"log/slog"

	"github.com/leancodebox/GooseForum/app/bundles/connect/db4fileconnect"
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/setting"
	"github.com/leancodebox/GooseForum/app/models/chat/imConversations"
	"github.com/leancodebox/GooseForum/app/models/chat/imUserChatConfigs"
	"github.com/leancodebox/GooseForum/app/models/chat/messages"
	"github.com/leancodebox/GooseForum/app/models/filemodel/filedata"
	"github.com/leancodebox/GooseForum/app/models/filemodel/storageprofile"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroupMembers"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroups"
	"github.com/leancodebox/GooseForum/app/models/forum/accountrestrictions"
	"github.com/leancodebox/GooseForum/app/models/forum/agenttokens"
	"github.com/leancodebox/GooseForum/app/models/forum/attachments"
	"github.com/leancodebox/GooseForum/app/models/forum/authsessions"
	"github.com/leancodebox/GooseForum/app/models/forum/avatarframes"
	"github.com/leancodebox/GooseForum/app/models/forum/badgeStats"
	"github.com/leancodebox/GooseForum/app/models/forum/badges"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/categoryGroupPermissions"
	"github.com/leancodebox/GooseForum/app/models/forum/dailyStats"
	"github.com/leancodebox/GooseForum/app/models/forum/eventNotification"
	"github.com/leancodebox/GooseForum/app/models/forum/fileUsage"
	"github.com/leancodebox/GooseForum/app/models/forum/invitations"
	"github.com/leancodebox/GooseForum/app/models/forum/migrationMapping"
	"github.com/leancodebox/GooseForum/app/models/forum/moderationLog"
	"github.com/leancodebox/GooseForum/app/models/forum/moderators"
	"github.com/leancodebox/GooseForum/app/models/forum/notificationmail"
	"github.com/leancodebox/GooseForum/app/models/forum/oidcProviderStore"
	"github.com/leancodebox/GooseForum/app/models/forum/optRecord"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/pointsRecord"
	"github.com/leancodebox/GooseForum/app/models/forum/postRevisions"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/reports"
	"github.com/leancodebox/GooseForum/app/models/forum/role"
	"github.com/leancodebox/GooseForum/app/models/forum/rolePermissionRs"
	"github.com/leancodebox/GooseForum/app/models/forum/sensitiveWord"
	"github.com/leancodebox/GooseForum/app/models/forum/solutions"
	"github.com/leancodebox/GooseForum/app/models/forum/taskQueue"
	"github.com/leancodebox/GooseForum/app/models/forum/themecatalog"
	"github.com/leancodebox/GooseForum/app/models/forum/topicCategoryIndex"
	"github.com/leancodebox/GooseForum/app/models/forum/topicUserAction"
	"github.com/leancodebox/GooseForum/app/models/forum/topicUserStat"
	"github.com/leancodebox/GooseForum/app/models/forum/topicrank"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/topictimers"
	"github.com/leancodebox/GooseForum/app/models/forum/trusthistory"
	"github.com/leancodebox/GooseForum/app/models/forum/userActivities"
	"github.com/leancodebox/GooseForum/app/models/forum/userBadges"
	"github.com/leancodebox/GooseForum/app/models/forum/userFollow"
	"github.com/leancodebox/GooseForum/app/models/forum/userOAuth"
	"github.com/leancodebox/GooseForum/app/models/forum/userPoints"
	"github.com/leancodebox/GooseForum/app/models/forum/userStatistics"
	"github.com/leancodebox/GooseForum/app/models/forum/usermfa"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
)

func M() error {
	if !setting.UseMigration() {
		return nil
	}
	if err := migrateSchema(); err != nil {
		return err
	}
	return runVersionedDataMigrations()
}

func migrateSchema() error {
	var err error

	db := dbconnect.Connect()
	if err := users.PrepareIdentitySchema(); err != nil {
		return fmt.Errorf("prepare user identity schema: %w", err)
	}
	if err = db.AutoMigrate(defaultSchemaModels()...); err != nil {
		slog.Error("dbconnect migration err", "err", err)
		return fmt.Errorf("migrate default database schema: %w", err)
	} else {
		slog.Info("dbconnect migration end")
	}

	if err := avatarframes.Seed(db); err != nil {
		return fmt.Errorf("seed avatar frames: %w", err)
	}
	db4file := db4fileconnect.Connect()
	if err = db4file.AutoMigrate(
		&filedata.Entity{}, &storageprofile.Connection{}, &storageprofile.Settings{},
	); err != nil {
		slog.Error("db4fileconnect migration err", "err", err)
		return fmt.Errorf("migrate file database schema: %w", err)
	} else {
		slog.Info("db4fileconnect migration end")
	}
	return nil
}

// Keep the post foreign key in the migration registry to avoid a posts/solutions import cycle.
type answerSchema struct {
	solutions.Answer
	Post *posts.Entity `gorm:"foreignKey:PostID;constraint:OnDelete:CASCADE"`
}

// defaultSchemaModels shares the OIDC schema registry with the store migration.
func defaultSchemaModels() []any {
	return append([]any{
		&accessGroups.Entity{},
		&agenttokens.Entity{},
		&invitations.Entity{},
		&accessGroupMembers.Entity{},
		&categoryGroupPermissions.Entity{},
		&avatarframes.Frame{}, &avatarframes.Grant{},
		&badges.Entity{},
		&badgeStats.Entity{},
		&eventNotification.Entity{},
		&notificationmail.State{}, &notificationmail.Quota{},
		&fileUsage.Entity{},
		&attachments.Entity{},
		&moderationLog.Entity{},
		&migrationMapping.Entity{},
		&moderators.Entity{},
		&optRecord.Entity{},
		&pageConfig.Entity{},
		&themecatalog.Entity{},
		&themecatalog.Profile{},
		&themecatalog.Plugins{},
		&pointsRecord.Entity{},
		&reports.Entity{},
		&sensitiveWord.Entity{},
		&topics.Entity{},
		&topicrank.Entity{},
		&posts.Entity{},
		&topictimers.Timer{},
		&solutions.Solution{},
		&answerSchema{},
		&postRevisions.Entity{},
		&category.Entity{},
		&topicCategoryIndex.Entity{},
		&topicUserAction.Entity{},
		&topicUserStat.Entity{},
		&role.Entity{},
		&rolePermissionRs.Entity{},
		&taskQueue.Entity{},
		&userFollow.Entity{},
		&userBadges.Entity{},
		&userOAuth.Entity{},
		&userPoints.Entity{},
		&users.EntityComplete{},
		&trusthistory.History{},
		&authsessions.Token{},
		&authsessions.Log{},
		&accountrestrictions.History{},
		&usermfa.Factor{},
		&usermfa.RecoveryCode{},
		&userStatistics.Entity{},
		&imConversations.Entity{},
		&imUserChatConfigs.Entity{},
		&messages.Entity{},
		&dailyStats.Entity{},
		&userActivities.Entity{},
	}, oidcProviderStore.Models()...)
}
