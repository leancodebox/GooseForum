package sharedcache

import (
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/preferences"
)

func useBenchmarkBadger(b *testing.B) {
	b.Helper()
	resetBadgerForTest()
	preferences.Set("badger.path", b.TempDir())
	b.Cleanup(CloseState)
}

func BenchmarkUpdateState(b *testing.B) {
	useBenchmarkBadger(b)

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		err := UpdateState("mutate", 0, func(current []byte, exists bool) (StateAction, []byte, error) {
			return StateSet, []byte("benchmark-value"), nil
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkUpdateStateParallelSameKey(b *testing.B) {
	useBenchmarkBadger(b)

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			err := UpdateState("parallel", 0, func(current []byte, exists bool) (StateAction, []byte, error) {
				return StateSet, []byte("benchmark-value"), nil
			})
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}
