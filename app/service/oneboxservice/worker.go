package oneboxservice

import (
	"context"
	"errors"
	"fmt"
	"hash/crc32"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/localcache"
	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/http/controllers/markdown2html"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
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

// Only reviewed public metadata is shared. Draft HTML and image bytes stay local.
type cachedPage struct {
	Title       string
	Description string
	CoverURL    string
}

var failures = sharedcache.New[string]("onebox-failures", 512)
var drafts = sharedcache.New[cachedPage]("onebox-metadata", 256)
var thumbnails = localcache.New[[]byte]("onebox-thumbnails", 256)
var inFlight atomic.Int32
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

type previewError string

func (e previewError) Error() string { return string(e) }

func acquireSlot(ctx context.Context, host string) (func(), error) {
	limit := int32(hotdataserve.GetOneboxLimits().Concurrency)
	for {
		n := inFlight.Load()
		if n >= limit {
			metrics.add(counts{Limited: 1})
			return nil, errBusy
		}
		if inFlight.CompareAndSwap(n, n+1) {
			break
		}
	}
	lock := &hosts[crc32.ChecksumIEEE([]byte(host))%uint32(len(hosts))]
	lock.Lock()
	release := func() {
		lock.Unlock()
		inFlight.Add(-1)
	}
	if ctx.Err() != nil {
		release()
		return nil, ctx.Err()
	}
	return release, nil
}

func loadPage(ctx context.Context, author uint64, link candidate) (cachedPage, error) {
	if reason, ok, err := failures.Get(ctx, link.key); err != nil {
		return cachedPage{}, err
	} else if ok {
		return cachedPage{}, previewError(reason)
	}
	release, err := acquireSlot(ctx, link.address.Hostname())
	if err != nil {
		return cachedPage{}, err
	}
	defer release()
	if settings().target(link.address.String()) == nil {
		return cachedPage{}, previewError("oneboxPolicy")
	}
	if !allow(ctx, author, time.Now()) {
		metrics.add(counts{Limited: 1})
		return cachedPage{}, errBusy
	}
	m, reason := fetch(ctx, link.address)
	if reason == "oneboxBusy" {
		return cachedPage{}, errBusy
	}
	result := counts{Fetches: 1}
	if reason == "" {
		result.Successes = 1
	}
	metrics.add(result)
	if reason != "" {
		limits := hotdataserve.GetOneboxLimits()
		ttl := time.Duration(limits.FailureSeconds) * time.Second
		if reason == "oneboxDenied" || reason == "oneboxUnavailable" {
			ttl = time.Duration(limits.DeniedSeconds) * time.Second
		}
		_ = failures.Set(context.Background(), link.key, reason, ttl)
		return cachedPage{}, previewError(reason)
	}
	title, desc := review(ctx, m.title, m.description)
	if title == "" {
		return cachedPage{}, previewError("oneboxUnavailable")
	}
	page := cachedPage{Title: title, Description: desc}
	if cover := coverTarget(link.address, m.cover); cover != nil {
		page.CoverURL = cover.String()
	}
	return page, nil
}

func capture(author uint64, link candidate) draftPreview {
	policy := settings()
	limits := policy.EffectiveLimits()
	previewTTL := time.Duration(limits.CacheMinutes) * time.Minute
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(limits.CaptureSeconds)*time.Second)
	defer cancel()
	if policy.target(link.address.String()) == nil {
		return draftPreview{failure: "oneboxPolicy"}
	}
	key := fmt.Sprintf("%t:%s", policy.AllowAll, link.key)
	loaded := false
	page, err := drafts.GetOrLoad(ctx, key, previewTTL, func(ctx context.Context) (cachedPage, error) {
		loaded = true
		return loadPage(ctx, author, link)
	})
	lookup := counts{Lookups: 1}
	if !loaded && err == nil {
		lookup.Hits = 1
	}
	metrics.add(lookup)
	if err != nil {
		if ctx.Err() != nil {
			return draftPreview{failure: "oneboxTimeout"}
		}
		var reason previewError
		if errors.As(err, &reason) {
			return draftPreview{failure: string(reason)}
		}
		// Cache backend errors must not leak into the editor or bypass limits.
		return draftPreview{failure: "oneboxBusy"}
	}
	result := draftPreview{row: posts.LinkPreview{URLHash: link.key, Title: page.Title, Description: page.Description}}
	if !link.inline && page.CoverURL != "" && policy.target(page.CoverURL) != nil {
		result.cover, _ = thumbnails.GetOrLoad(ctx, page.CoverURL, previewTTL, func(ctx context.Context) ([]byte, error) {
			release, err := acquireSlot(ctx, link.address.Hostname())
			if err != nil {
				return nil, err
			}
			defer release()
			return thumbnail(ctx, link.address, page.CoverURL), nil
		})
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
