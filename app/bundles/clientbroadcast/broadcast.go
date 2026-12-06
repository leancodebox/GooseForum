// Package clientbroadcast delivers scoped change signals to each instance.
package clientbroadcast

import (
	"context"
	"fmt"
	"strings"

	"github.com/leancodebox/GooseForum/app/bundles/preferences"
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
	driver := strings.ToLower(strings.TrimSpace(preferences.GetString("broadcast.driver", "mem")))
	switch driver {
	case "mem":
		return NewMemory(receive), nil
	case "redis":
		return openRedis(preferences.GetString("broadcast.redis.url", "redis://127.0.0.1:6379/0"), preferences.GetString("broadcast.redis.prefix", "gooseforum"), receive)
	default:
		return nil, fmt.Errorf("unsupported broadcast.driver %q (available: mem, redis)", driver)
	}
}
