// Package cluster tracks recently observed HTTP server processes.
package cluster

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/leancodebox/GooseForum/app/bundles/buildinfo"
	"github.com/leancodebox/GooseForum/app/bundles/connect/redisconnect"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/service/sitebundle"
	"github.com/leancodebox/GooseForum/resource"
	"github.com/redis/go-redis/v9"
)

const (
	interval  = 10 * time.Second
	retention = 10 * time.Minute
)

type Node struct {
	Theme        *sitebundle.Status `json:"theme,omitempty"`
	Protocol     int                `json:"protocol"`
	InstanceID   string             `json:"instanceId"`
	Name         string             `json:"name"`
	Version      string             `json:"version"`
	DeploymentID string             `json:"deploymentId"`
	StartedAt    time.Time          `json:"startedAt"`
	State        string             `json:"state"`
	AgeSeconds   *int64             `json:"ageSeconds,omitempty"`
}

type Overview struct {
	Mode       string    `json:"mode"`
	InstanceID string    `json:"instanceId"`
	ObservedAt time.Time `json:"observedAt"`
	Incomplete bool      `json:"incomplete"`
	Nodes      []Node    `json:"nodes"`
}

type registry struct {
	mu     sync.Mutex
	local  Node
	client *redis.Client
	retry  bool
	key    string
	done   chan struct{}
}

var current registry

func Start(ctx context.Context) {
	host, _ := os.Hostname()
	name := strings.TrimSpace(preferences.GetString("server.nodeName", ""))
	if name == "" {
		name = host
	}
	conn, err := redisconnect.Connect(ctx)
	if err != nil {
		slog.Warn("cluster registration unavailable", "err", err)
	}
	current = registry{
		local: Node{
			Protocol: 1, InstanceID: uuid.NewString(), Name: name,
			Version: buildinfo.Get().Version, DeploymentID: resource.DeploymentID(),
			StartedAt: time.Now().UTC(), State: "starting",
		},
		client: conn.Client,
		retry:  err != nil,
		key:    "gooseforum:presence:" + conn.Prefix,
		done:   make(chan struct{}),
	}
	go current.run(ctx)
}

func (r *registry) run(ctx context.Context) {
	defer close(r.done)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		r.report("")
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func Ready() { current.report("ready") }
func Drain() {
	if current.done != nil {
		<-current.done
		current.report("draining")
	}
}
func Stop() {
	if current.done != nil {
		current.report("stopped")
	}
}

func (r *registry) report(state string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if state == "ready" && r.local.State != "starting" {
		return
	}
	if state != "" {
		r.local.State = state
	}
	if r.retry {
		conn, err := redisconnect.Connect(context.Background())
		if err != nil {
			return
		}
		r.client = conn.Client
		r.key = "gooseforum:presence:" + conn.Prefix
		r.retry = false
	}
	if r.client == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	local := r.local
	local.Theme = sitebundle.Site.Status()
	data, err := json.Marshal(local)
	if err == nil {
		_, err = r.client.TxPipelined(ctx, func(p redis.Pipeliner) error {
			p.HSet(ctx, r.key, r.local.InstanceID, data)
			p.HPExpire(ctx, r.key, retention, r.local.InstanceID)
			return nil
		})
	}
	if err != nil {
		slog.Warn("cluster heartbeat failed", "err", err)
	}
}

func Nodes(ctx context.Context) Overview { return current.snapshot(ctx) }

// Check only the candidate package. A missing unrelated theme must not block rollback.
func (v Overview) ThemeReady(generation uint64, digest string) bool {
	if v.Mode == "memory" || digest == sitebundle.Builtin {
		return true
	}
	if v.Incomplete {
		return false
	}
	for _, node := range v.Nodes {
		if node.State != "ready" || node.InstanceID == v.InstanceID {
			continue
		}
		if node.Theme == nil || node.Theme.Generation != generation || slices.Contains(node.Theme.Missing, digest) {
			return false
		}
	}
	return true
}

func (v Overview) ReleaseReady(generation uint64, digest string, profiles bool, plugins []string) bool {
	if !v.ThemeReady(generation, digest) {
		return false
	}
	if (digest == sitebundle.Builtin || !profiles) && len(plugins) == 0 {
		return true
	}
	for _, node := range v.Nodes {
		if node.State != "ready" {
			continue
		}
		if node.Theme == nil || !node.Theme.Profiles {
			return false
		}
		for _, plugin := range plugins {
			if !node.Theme.PluginRuntime || !slices.Contains(node.Theme.PluginAssets, plugin) {
				return false
			}
		}
	}
	return true
}

func (r *registry) snapshot(ctx context.Context) Overview {
	r.mu.Lock()
	local := r.local
	local.Theme = sitebundle.Site.Status()
	client, key, retry := r.client, r.key, r.retry
	r.mu.Unlock()
	view := Overview{Mode: "memory", InstanceID: local.InstanceID, ObservedAt: time.Now().UTC(), Nodes: []Node{local}}
	if retry {
		view.Mode = "redis"
		view.Incomplete = true
		return view
	}
	if client == nil {
		return view
	}
	view.Mode = "redis"
	view.Incomplete = true
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	ids, err := client.HKeys(ctx, key).Result()
	if err != nil || len(ids) == 0 {
		return view
	}
	slices.Sort(ids)
	// Read each report and its remaining lease in the same Redis transaction.
	pipe := client.TxPipeline()
	reports := pipe.HMGet(ctx, key, ids...)
	leases := pipe.HPTTL(ctx, key, ids...)
	if _, err = pipe.Exec(ctx); err != nil {
		return view
	}
	view.Incomplete = !slices.Contains(ids, local.InstanceID)
	for i, id := range ids {
		ttl := leases.Val()[i]
		if ttl == -2 && id != local.InstanceID {
			continue
		}
		raw, ok := reports.Val()[i].(string)
		var node Node
		if !ok || ttl < 0 || ttl > retention.Milliseconds() || json.Unmarshal([]byte(raw), &node) != nil || node.InstanceID != id || node.Protocol != 1 || !slices.Contains([]string{"starting", "ready", "draining", "stopped"}, node.State) {
			view.Incomplete = true
			continue
		}
		age := retention.Milliseconds() - ttl
		seconds := age / 1000
		if id == local.InstanceID {
			view.Nodes[0].AgeSeconds = &seconds
			if age > 3*interval.Milliseconds() {
				view.Incomplete = true
			}
			continue
		}
		node.AgeSeconds = &seconds
		if age > 3*interval.Milliseconds() && node.State != "stopped" {
			node.State = "lost"
		}
		view.Nodes = append(view.Nodes, node)
	}
	return view
}
