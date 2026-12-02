package sharedcache

import (
	"testing"
	"time"
)

func BenchmarkUpdateState(b *testing.B) {
	store := useTempBadger(b, b.TempDir())

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		err := store.Update(b.Context(), "mutate", func(current []byte, exists bool) (Change[[]byte], error) {
			return SetTTL([]byte("benchmark-value"), time.Hour), nil
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkUpdateStateParallelSameKey(b *testing.B) {
	store := useTempBadger(b, b.TempDir())

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			err := store.Update(b.Context(), "parallel", func(current []byte, exists bool) (Change[[]byte], error) {
				return SetTTL([]byte("benchmark-value"), time.Hour), nil
			})
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}
