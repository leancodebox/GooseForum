package clientbroadcast

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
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

func openRedis(url, prefix string, receive func(Scope)) (*redisBackend, error) {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return nil, errors.New("broadcast.redis.prefix must not be empty")
	}
	options, err := redis.ParseURL(strings.TrimSpace(url))
	if err != nil {
		return nil, errors.New("invalid broadcast.redis.url")
	}
	options.ContextTimeoutEnabled = true
	options.MaxRetries = -1
	options.DialTimeout = timeout
	options.ReadTimeout = timeout
	options.WriteTimeout = timeout
	b := &redisBackend{
		client:  redis.NewClient(options),
		topic:   fmt.Sprintf("gooseforum:broadcast:v2:%d:%s:%d:changes", len(prefix), prefix, options.DB),
		origin:  uuid.NewString(),
		receive: receive,
		done:    make(chan struct{}),
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	b.subscription = b.client.Subscribe(ctx, b.topic)
	if _, err = b.subscription.Receive(ctx); err != nil {
		b.subscription.Close()
		b.client.Close()
		return nil, fmt.Errorf("subscribe to client changes: %w", err)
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
	var wire envelope
	if json.Unmarshal([]byte(msg.Payload), &wire) == nil && wire.Origin != "" && wire.Origin != b.origin && wire.Scope.valid() {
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
	return errors.Join(err, b.client.Close())
}

type envelope struct {
	Origin string `json:"origin"`
	Scope  Scope  `json:"scope"`
}
