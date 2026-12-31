package clientbroadcast

import (
	"strconv"
	"sync"
	"testing"
)

func BenchmarkSiteHistory(b *testing.B) {
	store := newRingStore()
	ctx := b.Context()
	for range 128 {
		if err := store.Append(ctx, Site(), PublicTopics); err != nil {
			b.Fatal(err)
		}
	}
	last, _ := store.Read(ctx, Site(), "")
	if err := store.Append(ctx, Site(), PublicTopics); err != nil {
		b.Fatal(err)
	}
	current, _ := store.Read(ctx, Site(), "")
	for _, tc := range []struct {
		name, cursor string
		changes      int
	}{{"idle", current.Cursor, 0}, {"replay", last.Cursor, 1}} {
		b.Run(tc.name, func(b *testing.B) {
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					batch, err := store.Read(ctx, Site(), tc.cursor)
					if err != nil || batch.Cursor != current.Cursor || len(batch.Changes) != tc.changes {
						b.Error(batch, err)
						return
					}
				}
			})
		})
	}
}

// Measure a shared public wakeup and replay, excluding HTTP and socket costs.
func BenchmarkSiteWake(b *testing.B) {
	for _, readers := range []int{1000, 5000, 10000} {
		b.Run(strconv.Itoa(readers), func(b *testing.B) {
			store := newRingStore()
			ctx := b.Context()
			var ready, done sync.WaitGroup
			ready.Add(readers)
			for range readers {
				done.Go(func() {
					cursor := "0"
					for range b.N {
						signal := SiteChanged()
						ready.Done()
						<-signal
						batch, err := store.Read(ctx, Site(), cursor)
						if err != nil || len(batch.Changes) != 1 || batch.Reset {
							b.Errorf("unexpected replay: %+v %v", batch, err)
						}
						cursor = batch.Cursor
					}
				})
			}
			ready.Wait()
			b.ResetTimer()
			for i := range b.N {
				if i+1 < b.N {
					ready.Add(readers)
				}
				if err := store.Append(ctx, Site(), PublicTopics); err != nil {
					b.Fatal(err)
				}
				deliver(Site())
				ready.Wait()
			}
			done.Wait()
		})
	}
}
