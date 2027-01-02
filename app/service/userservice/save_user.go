package userservice

import "github.com/leancodebox/GooseForum/app/models/forum/users"

func SaveUser(userEntity *users.EntityComplete) error {
	if err := users.Save(userEntity); err != nil {
		return err
	}
	InvalidateUserCaches(userEntity.Id)
	current, err := users.Get(userEntity.Id)
	if err != nil {
		return err
	}
	*userEntity = current
	return nil
}
