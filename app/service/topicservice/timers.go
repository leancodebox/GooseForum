package topicservice

import (
	"context"
	"log/slog"
	"time"

	"github.com/leancodebox/GooseForum/app/models/forum/topictimers"
	"github.com/leancodebox/GooseForum/app/models/forum/topicwrite"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

// ProcessDueTimers runs one bounded batch. Candidates may have changed since the scan.
func ProcessDueTimers(ctx context.Context) error {
	due, err := topictimers.Due(ctx, time.Now(), 100)
	if err != nil {
		return err
	}
	for _, candidate := range due {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		closed, err := topicwrite.ProcessTimer(ctx, candidate, time.Now())
		if closed {
			hotdataserve.ClearTopicListCache()
		}
		if err != nil {
			slog.Error("process topic timer", "id", candidate.ID, "topic", candidate.TopicID, "err", err)
		}
	}
	return nil
}
