package users

import (
	"time"
)

type MentionIdentity struct {
	Id                uint64     `json:"-"`
	Username          string     `json:"username"`
	RestrictionStatus string     `json:"-"`
	RestrictionUntil  *time.Time `json:"-"`
}

func (user MentionIdentity) EffectiveRestriction(now time.Time) string {
	return AccountState{RestrictionStatus: user.RestrictionStatus, RestrictionUntil: user.RestrictionUntil}.EffectiveRestriction(now)
}

func MentionIdentities(ids []uint64, names []string) ([]MentionIdentity, error) {
	var result []MentionIdentity
	if len(ids)+len(names) == 0 {
		return result, nil
	}
	keys := make([]string, len(names))
	for i, name := range names {
		keys[i] = identityKey(name)
	}
	err := builder().Model(&EntityComplete{}).Where("id IN ? OR username_lower IN ?", ids, keys).Find(&result).Error
	return result, err
}
