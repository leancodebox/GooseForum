package mailservice

import (
	"errors"
	"fmt"
	"github.com/leancodebox/GooseForum/app/bundles/i18n"
	"github.com/leancodebox/GooseForum/app/http/controllers/markdown2html"
	en "github.com/leancodebox/GooseForum/app/models/forum/eventNotification"
	nm "github.com/leancodebox/GooseForum/app/models/forum/notificationmail"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/taskQueue"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
)

const interactionType = taskQueue.InteractionDigest

type Digest struct {
	User, Revision, Upper uint64
	Claim                 uint64
	IDs                   []uint64
}

var alarms = struct {
	sync.Mutex
	due map[uint64]time.Time
}{due: make(map[uint64]time.Time)}

func ScheduleInteraction(id uint64) {
	cfg := hotdataserve.GetMailSettingsConfigCache()
	if cfg.InteractionsEnabled() {
		wake(id, time.Now().Add(time.Duration(cfg.Interaction.DelayMinutes)*time.Minute))
	}
}
func wake(id uint64, at time.Time) {
	alarms.Lock()
	defer alarms.Unlock()
	if old, ok := alarms.due[id]; ok {
		if at.Before(old) {
			alarms.due[id] = at
		}
		return
	}
	if len(alarms.due) < 50000 {
		alarms.due[id] = at
	} else {
		slog.Warn("interaction mail scheduler full")
	}
}

func dueInteractions(now time.Time) {
	alarms.Lock()
	var ids []uint64
	for id, at := range alarms.due {
		if !at.After(now) {
			ids = append(ids, id)
			delete(alarms.due, id)
			if len(ids) >= 50 {
				break
			}
		}
	}
	alarms.Unlock()
	for _, id := range ids {
		if err := prepareDigest(id, now); err != nil && !errors.Is(err, nm.ErrConflict) {
			slog.Warn("prepare interaction mail", "error", err)
		}
	}
}

func eligible(s *nm.State, p *pageConfig.Interaction, now time.Time) bool {
	if !s.Enabled || s.Visit == 0 || now.Sub(time.UnixMilli(s.Visit)) >= time.Duration(p.InactiveDays)*24*time.Hour {
		return false
	}
	if s.Visit > s.Sent {
		s.Count = 0
	}
	if s.Count >= p.MaxUnreturned {
		return false
	}
	hours := p.MinIntervalHours
	if s.Count > 0 {
		hours = p.BackoffHours[s.Count-1]
	}
	due := time.UnixMilli(s.Sent).Add(time.Duration(hours) * time.Hour)
	if now.Before(due) {
		wake(s.UserID, due)
		return false
	}
	return true
}

func prepareDigest(id uint64, now time.Time) error {
	cfg := hotdataserve.GetMailSettingsConfigCache()
	if !cfg.InteractionsEnabled() {
		return nil
	}
	s, err := nm.Get(id)
	if err != nil {
		return err
	}
	if !eligible(&s, cfg.Interaction, now) {
		return nil
	}
	if s.PendingUntil > now.UnixMilli() {
		wake(id, now.Add(time.Minute))
		return nil
	}
	rows, err := nm.Candidates(s, now, nil)
	if err != nil || len(rows) == 0 {
		return err
	}
	d := Digest{User: id, Revision: s.Revision, Upper: rows[0].Id}
	for _, r := range rows {
		d.IDs = append(d.IDs, r.Id)
	}
	if err := nm.Claim(&s, now); err != nil {
		return err
	}
	d.Claim = s.Pending
	if err := AddToQueue(EmailTask{Type: interactionType, Digest: &d}); err != nil {
		return errors.Join(err, nm.Finish(s, false))
	}
	return nil
}

func mailBase() string {
	return emailSiteBaseURL(hotdataserve.GetSiteSettingsConfigCache().SiteUrl)
}

type interactionItem struct {
	Label, Link, TopicTitle, ActorName, ActorAvatar, Preview, CreatedAt string
	Count                                                               int
}

func previewItems(lang string) []interactionItem {
	return []interactionItem{
		{Label: i18n.T(lang, "email.interaction.post_reply"), Link: "https://example.invalid/p/post/1/2", TopicTitle: i18n.T(lang, "email.interaction.exampleTitle"), ActorName: "Mia", Preview: i18n.T(lang, "email.interaction.exampleBody"), CreatedAt: "2026-12-23 14:30 UTC", Count: 1},
		{Label: i18n.T(lang, "email.interaction.mention"), Link: "https://example.invalid/p/post/2/3", TopicTitle: "Markdown", ActorName: "Alex", Preview: i18n.T(lang, "email.interaction.exampleReply"), CreatedAt: "2026-12-23 12:15 UTC", Count: 3},
	}
}

func fillInteraction(data map[string]any, lang, base string, items []interactionItem) string {
	total := 0
	for _, it := range items {
		total += it.Count
	}
	data["TotalCount"] = total
	data["TopicCount"] = len(items)
	data["Items"] = items[:min(len(items), 5)]
	data["NotificationsLink"] = base + "/notifications"
	data["SettingsLink"] = base + "/settings?tab=notifications"
	data["Summary"] = i18n.T(lang, "email.interaction.summary", "total", total, "topics", len(items))
	if total > 1 {
		data["Subject"] = data["Summary"]
		return "interactionDigest"
	}
	item := items[0]
	data["Subject"] = strings.Join(strings.Fields(item.Label+" · "+item.TopicTitle), " ")
	return "interaction"
}

// Pass only public fields to customizable templates, including the subject.
func interactionDetails(item *interactionItem, public bool, title string, at time.Time, post *posts.Entity) uint64 {
	if !public {
		return 0
	}
	item.TopicTitle = title
	item.CreatedAt = at.UTC().Format("2006-01-02 15:04 UTC")
	item.Preview = markdown2html.ExtractPreviewVersion(post.Content, 180, post.SourceVersion)
	return post.UserId
}

func digestBody(s *nm.State, p *pageConfig.Interaction, rows []en.Entity, lang, username string) (string, string, error) {
	access, err := accesscontrol.Resolve(s.UserID)
	if err != nil {
		return "", "", err
	}
	marks, err := nm.UnreadMarkers(*s)
	if err != nil {
		return "", "", err
	}
	blocked := map[uint64]bool{}
	s.Markers = nil
	for _, m := range marks {
		blocked[m.TopicId] = true
		s.Markers = append(s.Markers, m.Id)
	}
	var tids, pids []uint64
	for _, r := range rows {
		tids = append(tids, r.TopicId)
		pids = append(pids, r.Payload.PostId)
	}
	ts, ps, err := nm.Sources(tids, pids)
	if err != nil {
		return "", "", err
	}
	guest, err := accesscontrol.Resolve(0)
	if err != nil {
		return "", "", err
	}
	shown := map[uint64]int{}
	var authors []uint64
	var items []interactionItem
	base := mailBase()
	for _, comment := range []bool{false, true} {
		for _, r := range rows {
			if (r.EventType == en.EventTypeComment) != comment || !slices.Contains(p.AllowedTypes, r.EventType) || r.CreatedAt.UnixMilli() <= p.Since[r.EventType] {
				continue
			}
			if comment && (blocked[r.TopicId] || len(s.Markers) >= 128) {
				continue
			}
			t, b := ts[r.TopicId], ps[r.Payload.PostId]
			if t.Id == 0 || !t.IsPublished() || t.ModerationStatus == "pending" || !access.CanReadCategory(t.MainCategoryId) || b == nil || b.TopicId != t.Id || b.DeletedAt.Valid || b.ProcessStatus != 0 || b.ModerationStatus == "rejected" || b.ModerationStatus == "denied" || b.ModerationStatus == "pending" {
				continue
			}
			if index, ok := shown[t.Id]; ok {
				items[index].Count++
				continue
			}
			shown[t.Id] = len(items)
			if comment && len(items) < 5 {
				s.Markers = append(s.Markers, r.Id)
			}
			item := interactionItem{Count: 1, Label: i18n.T(lang, "email.interaction."+r.EventType), Link: fmt.Sprintf("%s/p/post/%d/%d", base, t.Id, b.PostNo), TopicTitle: i18n.T(lang, "email.interaction.subject")}
			if len(items) < 5 {
				actor := interactionDetails(&item, guest.CanReadCategory(t.MainCategoryId), t.Title, r.CreatedAt, b)
				authors = append(authors, actor)
			}
			items = append(items, item)
		}
	}
	if len(items) == 0 {
		return "", "", nil
	}
	names, err := nm.Authors(authors)
	if err != nil {
		return "", "", err
	}
	for i, id := range authors {
		if u := names[id]; id != 0 && u != nil && u.EffectiveRestriction(time.Now()) == users.RestrictionNormal {
			items[i].ActorName = u.Nickname
			if u.Nickname == "" {
				items[i].ActorName = u.Username
			}
			items[i].ActorAvatar = assetURL(base, u.GetWebAvatarUrl())
		}
	}
	data := map[string]any{"Lang": lang, "T": i18n.Func(lang), "Username": username, "SiteName": hotdataserve.GetSiteSettingsConfigCache().SiteName, "UnsubscribeLink": fmt.Sprintf("%s/interaction-mail/stop/%d/%s", base, s.UserID, s.Token)}
	id := fillInteraction(data, lang, base, items)
	body, err := renderMail(id, data)
	return body, data["Subject"].(string), err
}

func deliverDigest(task uint64, d *Digest) (sent bool, err error) {
	if d == nil {
		return false, errors.New("empty interaction task")
	}
	s, err := nm.Get(d.User)
	// Previously queued digests used the queue task ID as their claim.
	claim := d.Claim
	if claim == 0 {
		claim = task
	}
	now := time.Now()
	if err != nil || s.Pending != claim || s.PendingUntil <= now.UnixMilli() {
		return false, err
	}
	defer func() { err = errors.Join(err, nm.Finish(s, sent)) }()
	cfg := hotdataserve.GetMailSettingsConfigCache()
	if s.Revision != d.Revision || !cfg.InteractionsEnabled() || !eligible(&s, cfg.Interaction, now) {
		return false, nil
	}
	active, err := nm.RecentlyActive(d.User, now.Add(-10*time.Minute))
	if err != nil {
		return false, err
	}
	if active {
		s.Covered = d.Upper
		return false, nil
	}
	u, err := users.Get(d.User)
	if err != nil {
		return false, err
	}
	if s.Address != u.Email || u.IsActivated != users.ActivationSuccess || u.EffectiveRestriction(now) == users.RestrictionBanned || mailBase() == "" {
		return false, nil
	}
	rows, err := nm.Candidates(s, now, d.IDs)
	if err != nil {
		return false, err
	}
	if len(rows) == 0 {
		s.Covered = d.Upper
		return false, nil
	}
	lang := emailBodyLang(u.Locale)
	body, subject, err := digestBody(&s, cfg.Interaction, rows, lang, u.Username)
	if err != nil {
		return false, err
	}
	if body == "" {
		s.Covered = d.Upper
		return false, nil
	}
	p := cfg.Interaction
	if err = validateConfiguration(cfg); err != nil {
		return false, err
	}
	if err = nm.Reserve(s, time.Now(), p.DailySiteLimit, p.DailyUserLimit); err != nil {
		if errors.Is(err, nm.ErrLimit) {
			s.Covered = d.Upper
			return false, nil
		}
		return false, err
	}

	// A transport error may mean SMTP accepted the message. Never resend blindly.
	s.Covered = d.Upper
	if err = sendTemplatedEmail(interactionType, u.Email, "", subject, body); err != nil {
		return false, err
	}
	s.Count++
	s.Sent = time.Now().UnixMilli()
	return true, nil
}
