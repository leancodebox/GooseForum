// Package configbroadcast synchronizes process-local configuration snapshots.
package configbroadcast

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/closer"
	"github.com/leancodebox/GooseForum/app/bundles/connect/redisconnect"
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
	topic   string
	reload  func(context.Context) error
	gate    *semaphore.Weighted
}

func New(topic string, reload func(context.Context) error) *Domain {
	return NewWithTimeout(topic, reload, 5*time.Second)
}

func NewWithTimeout(topic string, reload func(context.Context) error, timeout time.Duration) *Domain {
	return &Domain{topic: topic, reload: reload, gate: semaphore.NewWeighted(1), timeout: timeout}
}

func (d *Domain) Refresh(ctx context.Context) error {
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
		pubErr = bus.client.Publish(publish, bus.prefix+d.topic, "").Err()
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

// Start is called once per domain by the server before opening its startup gate.
func (d *Domain) Start(parent context.Context, recoverableInitialError error) error {
	bus, err := configured(parent)
	if err != nil {
		return err
	}
	stop, err := d.listen(parent, bus, recoverableInitialError, time.Minute+time.Duration(rand.Int64N(int64(5*time.Second))))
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
				case _, ok := <-messages:
					if !ok {
						return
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
		for {
			select {
			case <-ctx.Done():
				return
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
