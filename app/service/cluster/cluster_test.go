package cluster

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/leancodebox/GooseForum/app/internal/redistest"
	"github.com/redis/go-redis/v9"
)

func TestLocal(t *testing.T) {
	r := registry{local: Node{State: "starting", InstanceID: "local"}}
	r.report("ready")
	v := r.snapshot(t.Context())
	if v.Mode != "memory" || v.Incomplete || len(v.Nodes) != 1 || v.Nodes[0].State != "ready" {
		t.Fatal(v)
	}
	r.report("draining")
	r.report("ready")
	if r.local.State != "draining" {
		t.Fatal("late startup reopened a draining node")
	}
}

func TestRedisPresence(t *testing.T) {
	_, opts := redistest.Probe(t)
	client := redis.NewClient(opts)
	defer client.Close()
	ctx := t.Context()
	key := "presence-test:" + uuid.NewString()
	defer client.Del(ctx, key, key+":other")
	newNode := func(id string) *registry {
		return &registry{local: Node{Protocol: 1, InstanceID: id, Name: "same-host", State: "starting"}, client: client, key: key}
	}
	a, b, other := newNode("a"), newNode("b"), newNode("other")
	other.key += ":other"
	other.report("ready")
	a.report("ready")
	b.report("ready")
	check := func(state string) {
		t.Helper()
		v := a.snapshot(ctx)
		if v.Mode != "redis" || v.Incomplete || len(v.Nodes) != 2 || v.Nodes[1].State != state || v.Nodes[1].InstanceID != "b" {
			t.Fatalf("%+v", v)
		}
	}
	check("ready")
	client.HPExpire(ctx, key, retention-time.Minute, "b")
	check("lost")
	b.report("")
	check("ready")
	b.report("stopped")
	client.HPExpire(ctx, key, retention-time.Minute, "b")
	check("stopped")
	client.HPExpire(ctx, key, 0, "b")
	if v := a.snapshot(ctx); v.Incomplete || len(v.Nodes) != 1 {
		t.Fatal(v)
	}
	client.Del(ctx, key)
	if !a.snapshot(ctx).Incomplete {
		t.Fatal("missing registration")
	}
	a.report("")
	b.report("")
	check("stopped")
	client.HSet(ctx, key, "b", "invalid")
	client.HPExpire(ctx, key, retention, "b")
	if v := a.snapshot(ctx); !v.Incomplete || len(v.Nodes) != 1 || v.Nodes[0].InstanceID != "a" {
		t.Fatal(v)
	}
	disconnected := redis.NewClient(opts)
	disconnected.Close()
	a.client = disconnected
	if v := a.snapshot(ctx); !v.Incomplete || v.Mode != "redis" || len(v.Nodes) != 1 {
		t.Fatal(v)
	}
}
