package pageConfig

import "slices"

func CloneFriendLinks(groups []FriendLinksGroup) []FriendLinksGroup {
	if groups == nil {
		return nil
	}
	cloned := make([]FriendLinksGroup, len(groups))
	for i, group := range groups {
		cloned[i] = group
		cloned[i].Links = slices.Clone(group.Links)
	}
	return cloned
}

func CloneSponsorsConfig(config SponsorsConfig) SponsorsConfig {
	config.Sponsors.Level0 = slices.Clone(config.Sponsors.Level0)
	config.Sponsors.Level1 = slices.Clone(config.Sponsors.Level1)
	config.Sponsors.Level2 = slices.Clone(config.Sponsors.Level2)
	config.Sponsors.Level3 = slices.Clone(config.Sponsors.Level3)
	config.Rules = slices.Clone(config.Rules)
	return config
}
