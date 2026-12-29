package avatarframes

import (
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	db "github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
)

type RecipientQuery struct {
	Code     string `json:"code"`
	History  bool   `json:"history"`
	Duration string `json:"duration"`
	Search   string `json:"search"`
	Page     int    `json:"page"`
}

type Recipient struct {
	Grant
	Username          string     `json:"username"`
	AvatarUrl         string     `json:"avatarUrl"`
	RestrictionStatus string     `json:"-"`
	RestrictionUntil  *time.Time `json:"-"`
	GrantedByName     string     `json:"grantedByName"`
}

type RecipientPage struct {
	List  []Recipient `json:"list"`
	Total int64       `json:"total"`
	Size  int         `json:"size"`
	AsOf  time.Time   `json:"asOf"`
}

func Recipients(in RecipientQuery) (RecipientPage, error) {
	out := RecipientPage{List: []Recipient{}, Size: 20, AsOf: time.Now()}
	search := strings.TrimSpace(in.Search)
	if in.Code == "" || in.Page < 1 || in.Page > 1_000_000 || utf8.RuneCountInString(search) > 64 {
		return out, errors.New("invalid frame recipient query")
	}
	q := db.Connect().Model(&Grant{}).Where("user_avatar_frames.code = ?", in.Code)
	if !in.History {
		q = activeAt(q, out.AsOf)
	}
	switch in.Duration {
	case "", "all":
	case "forever":
		q = q.Where("expires_at IS NULL")
	case "limited":
		q = q.Where("expires_at IS NOT NULL")
	default:
		return out, errors.New("invalid frame duration")
	}
	const memberJoin = "LEFT JOIN users AS member_user ON member_user.id = user_avatar_frames.user_id AND member_user.deleted_at IS NULL"
	if search != "" {
		q = q.Joins(memberJoin)
		pattern := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(search)) + "%"
		const byName = "member_user.username_lower LIKE ? ESCAPE '!'"
		if id, err := strconv.ParseUint(strings.TrimPrefix(search, "#"), 10, 63); err == nil {
			q = q.Where("("+byName+" OR user_avatar_frames.user_id = ?)", pattern, id)
		} else {
			q = q.Where(byName, pattern)
		}
	}
	if err := q.Count(&out.Total).Error; err != nil {
		return out, err
	}
	if search == "" {
		q = q.Joins(memberJoin)
	}
	err := q.Joins("LEFT JOIN users AS actor ON actor.id = user_avatar_frames.granted_by AND actor.deleted_at IS NULL").
		Select("user_avatar_frames.*, member_user.username, member_user.avatar_url, member_user.restriction_status, member_user.restriction_until, actor.username AS granted_by_name").
		Order("user_avatar_frames.id DESC").Offset((in.Page - 1) * out.Size).Limit(out.Size).Scan(&out.List).Error
	for i := range out.List {
		r := &out.List[i]
		r.AvatarUrl = (&users.EntityComplete{AvatarUrl: r.AvatarUrl, RestrictionStatus: r.RestrictionStatus, RestrictionUntil: r.RestrictionUntil}).GetWebAvatarUrl()
	}
	return out, err
}
