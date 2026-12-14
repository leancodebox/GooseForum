package cluster

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/leancodebox/GooseForum/app/internal/redistest"
	"github.com/leancodebox/GooseForum/app/service/sitebundle"
	"github.com/redis/go-redis/v9"
)

func TestThemeReady(t *testing.T) {
	report := &sitebundle.Status{Generation: 5, Missing: []string{"candidate"}}
	view := Overview{Mode: "redis", InstanceID: "a", Nodes: []Node{{InstanceID: "b", State: "ready", Theme: report}}}
	if view.ThemeReady(5, "candidate") || view.ThemeReady(6, "previous") {
		t.Fatal("accepted missing package or stale catalog")
	}
	if !view.ThemeReady(5, "previous") || !view.ThemeReady(6, sitebundle.Builtin) {
		t.Fatal("blocked rollback")
	}
	view.Nodes[0].State = "stopped"
	if !view.ThemeReady(5, "candidate") {
		t.Fatal("stopped node blocked release")
	}
	view.Incomplete = true
	if view.ThemeReady(5, "candidate") || !view.ThemeReady(5, sitebundle.Builtin) {
		t.Fatal("incomplete cluster data must allow only built-in recovery")
	}
}

func TestReleaseReady(t *testing.T) {
	peer := &sitebundle.Status{Generation: 2, Profiles: true, PluginAssets: []string{"notice"}}
	view := Overview{Mode: "redis", Nodes: []Node{{InstanceID: "peer", State: "ready", Theme: peer}}}
	ready := func(plugins ...string) bool { return view.ReleaseReady(2, "theme", true, plugins) }
	if ready("notice") || !ready() {
		t.Fatal("only enabled plugins require the runtime")
	}
	peer.PluginRuntime = true
	if !ready("notice") || ready("notice", "missing") {
		t.Fatal("a peer must have every required asset")
	}
	peer.Profiles = false
	if ready() || !view.ReleaseReady(2, "theme", false, nil) {
		t.Fatal("profile capability mismatch")
	}
}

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
