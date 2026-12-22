package oneboxservice

import (
	"context"
	"fmt"
	"hash/crc32"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/localcache"
	"github.com/leancodebox/GooseForum/app/http/controllers/markdown2html"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/service/filestorage"
	"github.com/leancodebox/GooseForum/app/service/sensitivewordservice"
)

type job struct {
	id      uint64
	version uint64
}

var jobs = make(chan job, 128)
var start sync.Once
var hosts [128]sync.Mutex

type draftPreview struct {
	row     posts.LinkPreview
	cover   []byte
	failure string
}

var failures = localcache.New[string]("onebox-failures", 512)
var drafts = localcache.New[draftPreview]("onebox-drafts", 256)
var slots = make(chan struct{}, 4)
var postLocks [128]sync.Mutex

func Enqueue(post *posts.Entity) {
	if post.Id == 0 || post.ProcessStatus != 0 || !approved(post.ModerationStatus) || !strings.Contains(post.RenderedHTML, marker) {
		return
	}
	p := settings()
	if !p.active() {
		return
	}
	start.Do(func() {
		for range 4 {
			go func() {
				for j := range jobs {
					j.run()
				}
			}()
		}
	})
	select {
	case jobs <- job{post.Id, post.ModerationVersion}:
	default:
	}
}

func (j job) current() (posts.Entity, bool) {
	post := posts.Get(j.id)
	if post.Id == 0 || post.ProcessStatus != 0 || !approved(post.ModerationStatus) || post.ModerationVersion != j.version {
		return post, false
	}
	topic := topics.Get(post.TopicId)
	return post, topic.Id != 0 && public(&topic)
}

func (j job) run() {
	lock := &postLocks[j.id%uint64(len(postLocks))]
	lock.Lock()
	defer lock.Unlock()
	post, ok := j.current()
	if !ok {
		return
	}
	_, links := settings().parse(markdown2html.PostMarkdownToHTMLVersion(post.Content, post.SourceVersion))
	var snapshots []posts.LinkPreview
	var files []string
	changed := false
	for _, link := range links {
		if link.topicID != 0 {
			continue
		}
		row := find(post.LinkPreviews, link.key)
		if row.Title == "" || (row.InlineOnly && !link.inline) {
			draft := capture(post.UserId, link)
			if draft.row.Title == "" {
				if row.Title != "" {
					snapshots = append(snapshots, row)
				}
				continue
			}
			row = draft.row
			row.InlineOnly = link.inline
			changed = true
			if len(draft.cover) > 0 {
				if _, ok := j.current(); !ok {
					discard(files)
					return
				}
				if settings().target(link.address.String()) == nil {
					continue
				}
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				file, err := filestorage.SaveFileFromUpload(ctx, post.UserId, draft.cover, "preview.jpg", "onebox")
				cancel()
				if err == nil {
					row.Cover = file.GetAccessPath()
					files = append(files, file.Name)
				} else {
					slog.Warn("onebox cover save failed", "postId", post.Id)
				}
			}
		}
		snapshots = append(snapshots, row)
	}
	if changed {
		saved, err := posts.StoreLinkPreviews(dbconnect.Connect(), post.Id, j.version, snapshots)
		if err != nil {
			slog.Warn("store post link previews", "postId", post.Id, "error", err)
		}
		if !saved {
			discard(files)
		}
	}
}

func discard(files []string) {
	for _, name := range files {
		if err := filestorage.Delete(context.Background(), name); err != nil {
			slog.Warn("remove unused onebox cover", "name", name)
		}
	}
}

var quota struct {
	sync.Mutex
	minute  int64
	authors map[uint64]int
}

func allow(author uint64) bool {
	quota.Lock()
	defer quota.Unlock()
	now := time.Now().Unix() / 60
	if quota.minute != now {
		quota.minute = now
		quota.authors = make(map[uint64]int)
	}
	if quota.authors[author] >= 6 {
		return false
	}
	quota.authors[author]++
	return true
}

// An editor and its publication share one short-lived entry, never across users.
func capture(author uint64, link candidate) draftPreview {
	key := fmt.Sprintf("%d:%t:%t:%s", author, settings().AllowAll, link.inline, link.key)
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if reason, ok, _ := failures.Get(ctx, key); ok {
		return draftPreview{failure: reason}
	}
	result, err := drafts.GetOrLoad(ctx, key, 10*time.Minute, func(ctx context.Context) (draftPreview, error) {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			return draftPreview{}, fmt.Errorf("oneboxBusy")
		}
		lock := &hosts[crc32.ChecksumIEEE([]byte(link.address.Hostname()))%uint32(len(hosts))]
		lock.Lock()
		defer lock.Unlock()
		if ctx.Err() != nil || settings().target(link.address.String()) == nil || !allow(author) {
			return draftPreview{}, fmt.Errorf("oneboxBusy")
		}
		m, reason := fetch(ctx, link.address)
		if reason != "" {
			ttl := 30 * time.Second
			if reason == "oneboxDenied" || reason == "oneboxUnavailable" {
				ttl = 5 * time.Minute
			}
			_ = failures.Set(ctx, key, reason, ttl)
			return draftPreview{}, fmt.Errorf("%s", reason)
		}
		title, desc := review(ctx, m.title, m.description)
		if title == "" {
			return draftPreview{}, fmt.Errorf("oneboxUnavailable")
		}
		draft := draftPreview{row: posts.LinkPreview{URLHash: link.key, Title: title, Description: desc}}
		if !link.inline {
			draft.cover = thumbnail(ctx, link.address, m.cover)
		}
		return draft, nil
	})
	if err != nil {
		if ctx.Err() != nil {
			return draftPreview{failure: "oneboxTimeout"}
		}
		return draftPreview{failure: err.Error()}
	}
	return result
}

func review(ctx context.Context, title, desc string) (string, string) {
	cfg, err := sensitivewordservice.ReviewConfig()
	if err != nil {
		return "", ""
	}
	if !cfg.Enabled {
		return title, desc
	}
	items := []sensitivewordservice.Item{{Key: "title", Text: title}}
	if desc != "" {
		items = append(items, sensitivewordservice.Item{Key: "body", Text: desc})
	}
	results, err := sensitivewordservice.CheckItems(ctx, cfg, items...)
	if err != nil || !results["title"].Passed || desc != "" && !results["body"].Passed {
		return "", ""
	}
	return clean(results["title"].Content, 160), clean(results["body"].Content, 320)
}
