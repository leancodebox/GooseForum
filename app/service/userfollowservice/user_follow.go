package userfollowservice

import (
	"context"
	"errors"
	"gorm.io/gorm"

	"github.com/leancodebox/GooseForum/app/bundles/eventbus"
	"github.com/leancodebox/GooseForum/app/models/forum/userFollow"
	"github.com/leancodebox/GooseForum/app/service/eventhandlers"
	"github.com/leancodebox/GooseForum/app/service/userservice"
)

var ErrUserNotFound = errors.New("user not found")

func SetFollowed(userID, followedUserID uint64, followed bool) error {
	name, changed, err := userFollow.SetFollowed(userID, followedUserID, followed)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrUserNotFound
	}
	if err != nil || !changed {
		return err
	}
	if followed {
		eventbus.Publish(context.Background(), &eventhandlers.UserFollowedEvent{
			UserId: followedUserID, FollowerId: userID, FollowerName: name,
		})
	}
	userservice.InvalidateUserPublicProfileCache(userID)
	userservice.InvalidateUserPublicProfileCache(followedUserID)
	return nil
}
