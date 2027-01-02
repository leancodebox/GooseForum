package transform

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/leancodebox/GooseForum/app/http/controllers/vo"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/service/badgeservice"
	"github.com/leancodebox/GooseForum/app/service/urlconfig"
)

func TopicAuthorMap(ids []uint64) map[uint64]*users.TopicAuthor {
	authors, err := topicAuthors(context.Background(), ids)
	if err != nil {
		slog.Error("load topic authors", "err", err)
		return map[uint64]*users.TopicAuthor{}
	}
	return authors
}

func topicAuthors(ctx context.Context, ids []uint64) (map[uint64]*users.TopicAuthor, error) {
	rows, err := users.TopicAuthors(ctx, ids)
	authors := make(map[uint64]*users.TopicAuthor, len(rows))
	for _, author := range rows {
		authors[author.Id] = author
	}
	return authors, err
}

func Topics2Vo(data []*topics.Entity, categoryMap map[uint64]*category.Entity) []*vo.TopicsSimpleVo {
	rows, err := LoadTopicRows(context.Background(), data, categoryMap)
	if err != nil {
		slog.Error("load topic rows", "err", err)
	}
	return rows
}

func LoadTopicRows(ctx context.Context, data []*topics.Entity, categoryMap map[uint64]*category.Entity) ([]*vo.TopicsSimpleVo, error) {
	userIDs := make([]uint64, 0, len(data)*2)
	seenUserIDs := make(map[uint64]struct{}, len(data)*2)
	for _, topic := range data {
		if topic == nil {
			continue
		}
		if _, ok := seenUserIDs[topic.UserId]; !ok {
			seenUserIDs[topic.UserId] = struct{}{}
			userIDs = append(userIDs, topic.UserId)
		}
		for _, poster := range topic.GetPosters() {
			if _, ok := seenUserIDs[poster.UserID]; ok {
				continue
			}
			seenUserIDs[poster.UserID] = struct{}{}
			userIDs = append(userIDs, poster.UserID)
		}
	}
	userMap, err := topicAuthors(ctx, userIDs)
	worn, badgeErr := badgeservice.LoadWornBadges(ctx, SelectedWornBadgeCodes(userMap))
	return topicRows(data, categoryMap, userMap, worn), errors.Join(err, badgeErr)
}

func topicRows(data []*topics.Entity, categoryMap map[uint64]*category.Entity, userMap map[uint64]*users.TopicAuthor, wornBadges map[uint64]*badgeservice.UserBadge) []*vo.TopicsSimpleVo {
	posterFor := func(id uint64) vo.PosterVo {
		poster := vo.PosterVo{Id: id, WornBadge: wornBadges[id]}
		if user := userMap[id]; user != nil {
			poster.Username = user.Username
			poster.Nickname = user.Nickname
			poster.AvatarUrl = user.GetWebAvatarUrl()
		} else {
			poster.AvatarUrl = urlconfig.GetDefaultAvatar()
		}
		return poster
	}
	res := make([]*vo.TopicsSimpleVo, 0, len(data))
	for _, t := range data {
		if t == nil {
			continue
		}

		categoryNames := make([]string, 0, len(t.CategoryIds))
		for _, item := range t.CategoryIds {
			if category, ok := categoryMap[item]; ok && category != nil {
				categoryNames = append(categoryNames, category.Name)
				continue
			}
			categoryNames = append(categoryNames, "")
		}

		author := posterFor(t.UserId)
		posters := t.GetPosters()
		postersVo := make([]vo.PosterVo, 0, len(posters))
		for _, poster := range posters {
			postersVo = append(postersVo, posterFor(poster.UserID))
		}

		res = append(res, &vo.TopicsSimpleVo{
			Id:               t.Id,
			Title:            t.Title,
			Description:      t.Excerpt,
			FirstImageURL:    t.FirstImageURL,
			LastUpdateTime:   t.UpdatedAt.Format(time.DateTime),
			CreateTime:       t.CreatedAt.Format(time.DateTime),
			AuthorId:         t.UserId,
			Username:         author.Username,
			Nickname:         author.Nickname,
			AvatarUrl:        author.AvatarUrl,
			WornBadge:        author.WornBadge,
			ViewCount:        t.ViewCount,
			CommentCount:     t.ReplyCount,
			PinWeight:        t.PinWeight,
			Categories:       categoryNames,
			CategoriesId:     t.CategoryIds,
			ProcessStatus:    t.ProcessStatus,
			IsQuestion:       categoryMap[t.MainCategoryId].IsQuestion(),
			DiscussionClosed: t.DiscussionState != topics.DiscussionOpen,
			Posters:          postersVo,
			LastPostId:       t.LastPostId,
			LastPostedAt:     timeValue(t.LastPostedAt),
		})
	}
	return res
}

// SelectedWornBadgeCodes keeps the badge lookup input consistent across
// topic list and topic detail payload assembly.
func SelectedWornBadgeCodes(userMap map[uint64]*users.TopicAuthor) map[uint64]string {
	selected := make(map[uint64]string, len(userMap))
	for userID, user := range userMap {
		if user != nil && user.WornBadgeCode != "" {
			selected[userID] = user.WornBadgeCode
		}
	}
	return selected
}

func timeValue(value *time.Time) time.Time {
	if value == nil {
		return time.Time{}
	}
	return *value
}
