package hotdataserve

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"gorm.io/gorm/logger"
)

type qaSQLRecorder struct {
	logger.Interface
	reads, qaReads int
}

func (r *qaSQLRecorder) Trace(ctx context.Context, start time.Time, fc func() (string, int64), err error) {
	sql, _ := fc()
	if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(sql)), "SELECT") {
		r.reads++
		if strings.Contains(sql, "topic_solutions") || strings.Contains(sql, "topic_solution_answers") || strings.Contains(sql, "topic_timers") {
			r.qaReads++
		}
	}
}
func measureReads(t *testing.T, name string, run func()) (int, int) {
	t.Helper()
	db := dbconnect.Connect()
	previous := db.Logger
	r := &qaSQLRecorder{Interface: previous}
	db.Logger = r
	defer func() { db.Logger = previous }()
	run()
	t.Logf("%s: %d SELECTs (%d on Q&A tables)", name, r.reads, r.qaReads)
	return r.reads, r.qaReads
}
