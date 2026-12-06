// Package clientbroadcast delivers scoped change signals to each instance.
package clientbroadcast

import (
	"context"
	"fmt"

	"github.com/leancodebox/GooseForum/app/bundles/connect/redisconnect"
)

type Backend interface {
	Publish(context.Context, Scope) error
	Close() error
}

type memory struct{ receive func(Scope) }

func NewMemory(receive func(Scope)) Backend { return memory{receive} }
func (m memory) Publish(_ context.Context, scope Scope) error {
	m.receive(scope)
	return nil
}
func (memory) Close() error { return nil }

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
