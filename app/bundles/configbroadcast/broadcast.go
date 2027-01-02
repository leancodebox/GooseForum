// Package configbroadcast synchronizes process-local configuration snapshots.
package configbroadcast

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/leancodebox/GooseForum/app/bundles/closer"
	"github.com/leancodebox/GooseForum/app/bundles/connect/redisconnect"
	"github.com/leancodebox/GooseForum/app/bundles/recovery"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/semaphore"
)

type transport struct {
	client *redis.Client
	prefix string
}

func configured(ctx context.Context) (transport, error) {
	conn, err := redisconnect.Connect(ctx)
	if err != nil || conn.Client == nil {
		return transport{}, err
	}
	return transport{conn.Client, fmt.Sprintf("gooseforum:config:%d:%s:%d:", len(conn.Prefix), conn.Prefix, conn.Client.Options().DB)}, nil
}

var ErrRefresh = errors.New("configuration saved but local refresh failed")
var ErrPublish = errors.New("configuration saved but cross-instance notification failed")

type Domain struct {
	timeout time.Duration
	sender  string
	topic   string
	reload  func(context.Context) error
	gate    *semaphore.Weighted
	delayed chan time.Duration
}

// Snapshot publishes only complete, successful loads. Readers must treat
// the returned value and everything reachable from it as immutable.
type Snapshot[T any] struct {
	*Domain
	current atomic.Pointer[T]
	// Configure before startup. Runs under the refresh gate after publication.
	AfterSwap func(previous, next *T)
}

func NewSnapshot[T any](topic string, load func(context.Context) (*T, error)) *Snapshot[T] {
	s := &Snapshot[T]{}
	s.Domain = New(topic, func(ctx context.Context) error {
		next, err := load(ctx)
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if next == nil {
			return errors.New("nil configuration snapshot")
		}
		prev := s.current.Swap(next)
		if s.AfterSwap != nil {
			s.AfterSwap(prev, next)
		}
		return nil
	})
	return s
}

func (s *Snapshot[T]) Load() *T { return s.current.Load() }

func New(topic string, reload func(context.Context) error) *Domain {
	return NewWithTimeout(topic, reload, 5*time.Second)
}

func NewWithTimeout(topic string, reload func(context.Context) error, timeout time.Duration) *Domain {
	return &Domain{sender: uuid.NewString(), topic: topic, reload: reload, gate: semaphore.NewWeighted(1), timeout: timeout, delayed: make(chan time.Duration, 1)}
}

func (d *Domain) Refresh(ctx context.Context) (err error) {
	defer func() {
		if v := recover(); v != nil {
			recovery.LogPanic("configuration refresh", v, "topic", d.topic)
			err = errors.New("configuration refresh panicked")
		}
	}()
	load, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()
	if err := d.gate.Acquire(load, 1); err != nil {
		return err
	}
	defer d.gate.Release(1)
	return d.reload(load)
}

// Changed runs only after commit. Both operations get their own deadline.
func (d *Domain) Changed(ctx context.Context) error {
	ctx = context.WithoutCancel(ctx)
	err := d.Refresh(ctx)
	if err != nil {
		err = errors.Join(ErrRefresh, err)
	}
	bus, pubErr := configured(ctx)
	if pubErr == nil && bus.client != nil {
		publish, cancel := context.WithTimeout(ctx, 2*time.Second)
		pubErr = bus.client.Publish(publish, bus.prefix+d.topic, d.sender).Err()
		cancel()
	}
	if pubErr != nil {
		err = errors.Join(err, ErrPublish, pubErr)
	}
	if err != nil {
		slog.Error("synchronize saved configuration", "topic", d.topic, "err", err)
	}
	return err
}

// ScheduleRefresh merges local, non-urgent refreshes during a fixed window. The
// subscription worker owns the timer, so idle domains have no extra ticker.
func (d *Domain) ScheduleRefresh(delay time.Duration) {
	select {
	case d.delayed <- delay:
	default:
	}
}

// Start is called once per domain by the server before opening its startup gate.
func (d *Domain) Start(parent context.Context, recoverableInitialError error) error {
	bus, err := configured(parent)
	if err != nil {
		return err
	}
	interval := time.Minute + time.Duration(rand.Int64N(int64(5*time.Second)))
	stop, err := d.listen(parent, bus, recoverableInitialError, interval)
	if err == nil {
		closer.RegisterPriority(closer.PriorityProducer, stop)
	}
	return err
}

func (d *Domain) listen(parent context.Context, bus transport, recoverableInitialError error, interval time.Duration) (func() error, error) {
	ctx, cancel := context.WithCancel(parent)
	var closeSub func() error
	var messages <-chan any
	if bus.client != nil {
		handshake, stop := context.WithTimeout(ctx, 5*time.Second)
		sub := bus.client.Subscribe(handshake, bus.prefix+d.topic)
		closeOnce := sync.OnceValue(sub.Close)
		interrupt := context.AfterFunc(ctx, func() { _ = closeOnce() })
		closeSub = func() error { interrupt(); return closeOnce() }
		_, err := sub.Receive(handshake)
		stop()
		if err != nil {
			cancel()
			closeSub()
			return nil, err
		}
		messages = sub.ChannelWithSubscriptions()
	}
	// Subscribe first, so changes during the initial load are buffered.
	if err := d.Refresh(ctx); err != nil && (ctx.Err() != nil || !errors.Is(err, recoverableInitialError)) {
		cancel()
		if closeSub != nil {
			closeSub()
		}
		return nil, err
	}
	var wg sync.WaitGroup
	wake := make(chan struct{}, 1)
	if closeSub != nil {
		wg.Go(func() {
			for {
				select {
				case <-ctx.Done():
					return
				case msg, ok := <-messages:
					if !ok {
						return
					}
					if m, ok := msg.(*redis.Message); ok && m.Payload == d.sender {
						continue
					}
					select {
					case wake <- struct{}{}:
					default:
					}
				}
			}
		})
	}
	wg.Go(func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		var due <-chan time.Time
		for {
			select {
			case <-ctx.Done():
				return
			case delay := <-d.delayed:
				if due == nil {
					due = time.After(delay)
				}
				continue
			case <-due:
				due = nil
			case <-ticker.C:
			case <-wake:
			}
			if err := d.Refresh(ctx); err != nil && ctx.Err() == nil {
				slog.Error("refresh configuration", "topic", d.topic, "err", err)
			}
		}
	})
	return func() error {
		cancel()
		var err error
		if closeSub != nil {
			err = closeSub()
		}
		wg.Wait()
		return err
	}, nil
}
