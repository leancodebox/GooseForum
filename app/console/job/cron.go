package job

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/closer"
	"github.com/leancodebox/GooseForum/app/bundles/connect/db4fileconnect"
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/logging"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/models/forum/dailyStats"
	"github.com/leancodebox/GooseForum/app/service/attachmentservice"
	"github.com/leancodebox/GooseForum/app/service/authsessionservice"
	"github.com/leancodebox/GooseForum/app/service/filestorage"
	"github.com/leancodebox/GooseForum/app/service/mailservice"
	"github.com/leancodebox/GooseForum/app/service/topicservice"
	"github.com/robfig/cron/v3"
)

var scheduler = cron.New(
	cron.WithLogger(cron.VerbosePrintfLogger(logging.CronLogging{})),
)
var running = false

func Run() {
	closer.RegisterPriority(closer.PriorityProducer, Stop)
	slog.Info("start cron")
	timerJob := cron.SkipIfStillRunning(cron.DefaultLogger)(cron.FuncJob(upCmd(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := topicservice.ProcessDueTimers(ctx); err != nil {
			slog.Warn("scan topic timers", "err", err)
		}
	})))
	entryID, err := scheduler.AddJob("@every 1m", timerJob)
	slog.Info("register topic timers", "entryID", entryID, "err", err)
	entryID, err = scheduler.AddFunc("17 * * * *", upCmd(cleanupOIDC))
	slog.Info("reg OIDC cleanup", "entryID", entryID, "spec", "17 * * * *", "err", err)
	entryID, err = scheduler.AddFunc("27 3 * * *", upCmd(func() {
		if err := authsessionservice.Cleanup(); err != nil {
			slog.Error("auth session cleanup failed", "err", err)
		}
	}))
	slog.Info("reg auth session cleanup", "entryID", entryID, "err", err)
	backupSpec := preferences.Get("db.spec", "0 3 * * *")
	entryID, err = scheduler.AddFunc(backupSpec, upCmd(func() {
		dbconnect.BackupSQLiteHandle()
		db4fileconnect.BackupSQLiteHandle()
	}))
	slog.Info("reg cron", "entryID", entryID, "spec", backupSpec, "err", err)
	entryID, err = scheduler.AddFunc("3 3 * * *", upCmd(func() {
		// 实现未来7天的创建。检查除了今天以外6天的是否创建，如果没有创建则进行创建
		now := time.Now()
		keys := []dailyStats.StatType{
			dailyStats.StatTypeRegCount,
			dailyStats.StatTypeTopicCount,
			dailyStats.StatTypeReplyCount,
		}
		for i := range 7 {
			date := now.AddDate(0, 0, i)
			for _, key := range keys {
				_ = dailyStats.InitStats(date, key)
			}
		}
	}))
	slog.Info("reg cron", "entryID", entryID, "spec", backupSpec, "err", err)
	entryID, err = scheduler.AddFunc("17 * * * *", upCmd(func() {
		if err := attachmentservice.Cleanup(context.Background()); err != nil {
			slog.Warn("attachment cleanup failed", "error", err)
		}
		removed, cleanupErr := filestorage.CleanupPending(context.Background(), time.Now().Add(-2*time.Hour), 500)
		if cleanupErr != nil || removed > 0 {
			slog.Info("cleanup pending uploads", "removed", removed, "err", cleanupErr)
		}
	}))
	slog.Info("reg pending upload cleanup", "entryID", entryID, "err", err)

	// ==================== 新增：注册社区摘要定时任务 ====================
	summaryCron := preferences.Get("emailsummary.cron", "0 9 * * *")
	entryID, err = scheduler.AddFunc(summaryCron, upCmd(func() {
		mailservice.BuildTopicSummaryURL(dbconnect.Connect())
	}))
	slog.Info("reg email digest task", "entryID", entryID, "spec", summaryCron, "err", err)
	// =================================================================

	running = true
	scheduler.Start()
}

func Stop() error {
	if !running {
		return nil
	}
	ctx := scheduler.Stop()
	select {
	case <-ctx.Done():
		running = false
		return nil
	case <-time.After(10 * time.Second):
		slog.Error("timed out waiting for job to stop")
		return errors.New("timed out waiting for job to stop")
	}
}

func upCmd(cmd func()) func() {
	return func() {
		defer func() {
			if p := recover(); p != nil {
				slog.Error("cron panic ", "p", p)
			}
		}()
		cmd()
	}
}
