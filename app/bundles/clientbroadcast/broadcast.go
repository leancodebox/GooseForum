// Package clientbroadcast delivers scoped change signals to each instance.
package clientbroadcast

import (
	"context"
	"fmt"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/redisconnect"
)

type Backend interface {
	globalReportCursor(context.Context) (string, error)
	categoryHeads(context.Context, []uint64) ([]string, error)
	Append(context.Context, Scope, Kind) error
	Read(context.Context, Scope, string) (Batch, error)
	Publish(context.Context, Scope) error
	Close() error
}

type memory struct {
	ringStore
	receive func(Scope)
	stop    context.CancelFunc
}

func NewMemory(receive func(Scope)) Backend {
	ctx, cancel := context.WithCancel(context.Background())
	m := memory{newRingStore(), receive, cancel}
	go m.cleanup(ctx)
	return m
}

func (m memory) cleanup(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.ringStore[UserKind].channels.DeleteExpired()
			m.ringStore[CategoryKind].channels.DeleteExpired()
		}
	}
}
func (m memory) Publish(_ context.Context, scope Scope) error {
	m.receive(scope)
	return nil
}
func (m memory) Close() error {
	if m.stop != nil {
		m.stop()
	}
	return nil
}

func Open(receive func(Scope)) (Backend, error) {
	conn, err := redisconnect.Connect(context.Background())
	if err != nil {
		return nil, fmt.Errorf("client broadcast: %w", err)
	}
	if conn.Client == nil {
		return NewMemory(receive), nil
	}
	return openRedis(conn.Client, conn.Prefix, receive)
}
