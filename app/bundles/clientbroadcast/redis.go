package clientbroadcast

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	paniclog "github.com/leancodebox/GooseForum/app/bundles/recovery"
	"github.com/redis/go-redis/v9"
)

const timeout = 2 * time.Second

type redisBackend struct {
	client        *redis.Client
	subscription  *redis.PubSub
	topic, origin string
	receive       func(Scope)
	done          chan struct{}
}

func openRedis(client *redis.Client, prefix string, receive func(Scope)) (*redisBackend, error) {
	b := &redisBackend{
		client:  client,
		topic:   fmt.Sprintf("gooseforum:broadcast:v1:%d:%s:%d:changes", len(prefix), prefix, client.Options().DB),
		origin:  uuid.NewString(),
		receive: receive,
		done:    make(chan struct{}),
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	b.subscription = b.client.Subscribe(ctx, b.topic)
	if _, err := b.subscription.Receive(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("subscribe to client changes: %w", err), b.subscription.Close())
	}
	go b.listen(b.subscription.Channel())
	return b, nil
}

func (b *redisBackend) listen(messages <-chan *redis.Message) {
	defer close(b.done)
	for msg := range messages {
		b.handleMessage(msg)
	}
}

func (b *redisBackend) handleMessage(msg *redis.Message) {
	defer paniclog.Recover("client_broadcast_redis")
	// Published envelopes contain only a UUID and one scope; discard unrelated
	// oversized messages before copying or decoding their payload.
	if msg == nil || len(msg.Payload) > 512 {
		return
	}
	var wire envelope
	if json.Unmarshal([]byte(msg.Payload), &wire) == nil && wire.Origin != "" && wire.Origin != b.origin && wire.Scope.valid() {
		invalidateScope(wire.Scope)
		b.receive(wire.Scope)
	}
}

func (b *redisBackend) Publish(ctx context.Context, scope Scope) error {
	b.receive(scope)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	payload, err := json.Marshal(envelope{Origin: b.origin, Scope: scope})
	if err != nil {
		return err
	}
	return b.client.Publish(ctx, b.topic, payload).Err()
}

func (b *redisBackend) Close() error {
	err := b.subscription.Close()
	<-b.done
	return err
}

type envelope struct {
	Origin string `json:"origin"`
	Scope  Scope  `json:"scope"`
}
