package hotdataserve

import (
	"slices"

	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
)

func GetTrustSettings() (pageConfig.TrustConfig, error) {
	p := currentPageConfigs()
	v := p.trust
	v.PromotionRules = slices.Clone(v.PromotionRules)
	v.LevelLimits = slices.Clone(v.LevelLimits)
	for i := range v.LevelLimits {
		l := &v.LevelLimits[i]
		l.MaxDailyUploads = clonePtr(l.MaxDailyUploads)
		l.MaxDailyReplies = clonePtr(l.MaxDailyReplies)
		l.MaxDailyTopics = clonePtr(l.MaxDailyTopics)
		l.MaxImagesPerPost = clonePtr(l.MaxImagesPerPost)
		l.MaxExternalLinksPerPost = clonePtr(l.MaxExternalLinksPerPost)
		l.MaxMentionsPerPost = clonePtr(l.MaxMentionsPerPost)
	}
	return v, p.trustErr
}
