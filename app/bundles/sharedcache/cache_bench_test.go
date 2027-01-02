package sharedcache

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math/bits"
	"runtime"
	"runtime/metrics"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/leancodebox/GooseForum/app/internal/redistest"
	"github.com/redis/go-redis/v9"
)

func silenceBenchmarkLogs(b *testing.B) {
	b.Helper()
	original := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	b.Cleanup(func() { slog.SetDefault(original) })
}

func BenchmarkCacheParallelHits(b *testing.B) {
	silenceBenchmarkLogs(b)
	keys := make([]string, 1024)
	cache := NewLocal[int]("benchmark-hits", 1024)
	var loads atomic.Int64
	load := func(context.Context) (int, error) { loads.Add(1); return 1, nil }
	for i := range keys {
		keys[i] = strconv.Itoa(i)
		if _, err := cache.GetOrLoad(b.Context(), keys[i], time.Hour, load); err != nil {
			b.Fatal(err)
		}
	}
	loads.Store(0)
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			value, err := cache.GetOrLoad(b.Context(), keys[i%len(keys)], time.Hour, load)
			if err != nil || value != 1 {
				b.Errorf("hit = %d, %v", value, err)
			}
			i++
		}
	})
	b.StopTimer()
	if loads.Load() != 0 {
		b.Fatalf("warm hits reloaded %d times", loads.Load())
	}
}

func BenchmarkCacheOverwrite(b *testing.B) {
	c := NewLocal[int]("overwrite", 1)
	ctx := b.Context()
	b.ReportAllocs()
	for b.Loop() {
		if err := c.Set(ctx, "x", 42, time.Hour); err != nil {
			b.Fatal(err)
		}
	}
}

// Each iteration is one cold key with 64 callers waiting on the same load.
func BenchmarkCacheWaiters(b *testing.B) {
	const waiters = 64
	c := NewLocal[int]("waiters", 1)
	ctx := b.Context()
	wait := &joinedContext{ctx, make(chan struct{}, waiters)}
	start := make(chan struct{})
	defer close(start)
	done := make(chan struct{}, waiters)
	unexpected := func(context.Context) (int, error) {
		b.Error("duplicate load")
		return 0, nil
	}
	for range waiters {
		go func() {
			for range start {
				if v, err := c.GetOrLoad(wait, "x", time.Hour, unexpected); v != 1 || err != nil {
					b.Errorf("waiter got %d, %v", v, err)
				}
				done <- struct{}{}
			}
		}()
	}
	load := func(context.Context) (int, error) {
		for range waiters {
			start <- struct{}{}
		}
		for range waiters {
			<-wait.joined
		}
		return 1, nil
	}
	b.ReportAllocs()
	for b.Loop() {
		if err := c.Delete(ctx, "x"); err != nil {
			b.Fatal(err)
		}
		if _, err := c.GetOrLoad(ctx, "x", time.Hour, load); err != nil {
			b.Fatal(err)
		}
		for range waiters {
			<-done
		}
	}
}

func BenchmarkCacheParallelInvalidation(b *testing.B) {
	silenceBenchmarkLogs(b)
	c := New[int]("benchmark-invalidation", 1024)
	keys := make([]string, 1024)
	var loads atomic.Int64
	load := func(context.Context) (int, error) { loads.Add(1); return 1, nil }
	for i := range keys {
		keys[i] = "user:" + strconv.Itoa(i) + ":audience:all"
		c.Set(b.Context(), keys[i], 1, time.Hour)
	}
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			key := keys[i%len(keys)]
			if i%100 == 0 {
				c.Delete(b.Context(), key)
			}
			if value, err := c.GetOrLoad(b.Context(), key, time.Hour, load); !errors.Is(err, errLoadChanged) && (value != 1 || err != nil) {
				b.Errorf("load = %d, %v", value, err)
			}
			i++
		}
	})
	b.StopTimer()
	b.ReportMetric(float64(loads.Load())/float64(b.N), "loads/op")
}

func BenchmarkCacheMixed(b *testing.B) {
	silenceBenchmarkLogs(b)
	for _, invalidate := range []bool{false, true} {
		name := "reads-only"
		if invalidate {
			name = "group-1-percent"
		}
		b.Run(name, func(b *testing.B) {
			c := NewGrouped[int]("benchmark-group-workload", 2048)
			keys, prefixes := make([]string, 2048), make([]string, 2048)
			for i := range keys {
				prefixes[i] = strconv.Itoa(i) + ":"
				keys[i] = prefixes[i] + "audience:all"
				c.Set(b.Context(), keys[i], 1, time.Hour)
			}
			var loads atomic.Int64
			var latency [64]atomic.Uint64
			wait := []metrics.Sample{{Name: "/sync/mutex/wait/total:seconds"}}
			metrics.Read(wait)
			startWait := wait[0].Value.Float64()
			load := func(context.Context) (int, error) { loads.Add(1); return 1, nil }
			b.ReportAllocs()
			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				i := 0
				for pb.Next() {
					index := i % len(keys)
					if invalidate && i%100 == 0 {
						if err := c.DeleteGroup(b.Context(), prefixes[index]); err != nil {
							b.Error(err)
						}
					}
					started := time.Now()
					value, err := c.GetOrLoad(b.Context(), keys[index], time.Hour, load)
					elapsed := uint64(time.Since(started).Nanoseconds())
					latency[bits.Len64(elapsed)].Add(1)
					if !errors.Is(err, errLoadChanged) && (value != 1 || err != nil) {
						b.Errorf("group workload load = %d, %v", value, err)
					}
					i++
				}
			})
			b.StopTimer()
			b.ReportMetric(float64(loads.Load())/float64(b.N), "loads/op")
			metrics.Read(wait)
			b.ReportMetric((wait[0].Value.Float64()-startWait)*1e9/float64(b.N), "mutex-ns/op")
			var cumulative uint64
			for bucket := range latency {
				cumulative += latency[bucket].Load()
				if cumulative >= (uint64(b.N)*95+99)/100 {
					// Report the logarithmic bucket's upper bound, not exact latency.
					b.ReportMetric(float64(uint64(1)<<bucket), "read-p95-upper-ns")
					break
				}
			}
		})
	}
}

func BenchmarkCacheGroupInvalidation(b *testing.B) {
	silenceBenchmarkLogs(b)
	c := NewGrouped[int]("benchmark-group", 2048)
	for i := range 2048 {
		c.Set(b.Context(), strconv.Itoa(i)+":audience:all", 1, time.Hour)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		c.DeleteGroup(b.Context(), "missing:")
	}
}

func BenchmarkCacheIdle(b *testing.B) {
	silenceBenchmarkLogs(b)
	if b.N != 1 {
		b.Skip("run with -benchtime=1x")
	}
	before := runtime.NumGoroutine()
	for i := range 32 {
		c := NewLocal[int](strconv.Itoa(i), 10)
		c.Set(b.Context(), "x", 1, time.Hour)
	}
	time.Sleep(50 * time.Millisecond)
	b.ReportMetric(float64(runtime.NumGoroutine()-before)/32, "workers/cache")
}

func BenchmarkRedisCache(b *testing.B) {
	_, options := redistest.Probe(b)
	client := redis.NewClient(options)
	defer client.Close()
	c := newRedisBackend[int](client, uuid.NewString(), "benchmark")
	ctx := b.Context()
	defer c.Clear(ctx)
	if err := c.Set(ctx, "k", 1, time.Minute); err != nil {
		b.Fatal(err)
	}
	b.Run("hit", func(b *testing.B) {
		for b.Loop() {
			if _, err := c.GetOrLoad(ctx, "k", time.Minute, func(context.Context) (int, error) { return 0, ErrNotFound }); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("update", func(b *testing.B) {
		for b.Loop() {
			if err := c.Update(ctx, "k", func(n int, _ bool) (Change[int], error) { return Replace(n + 1), nil }); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// Include repopulation so every iteration deletes a real group.
func BenchmarkCacheGroupChurn(b *testing.B) {
	silenceBenchmarkLogs(b)
	for _, size := range []int{1, 256, 10000} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			c := NewGrouped[int]("group-churn", uint64(size))
			keys := make([]string, size)
			for i := range keys {
				keys[i] = "group:" + strconv.Itoa(i)
			}
			b.ReportAllocs()
			for b.Loop() {
				for i, key := range keys {
					if err := c.Set(b.Context(), key, i, time.Minute); err != nil {
						b.Fatal(err)
					}
				}
				if err := c.DeleteGroup(b.Context(), "group:"); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
