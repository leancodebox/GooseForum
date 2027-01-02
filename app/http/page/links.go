package page

import "github.com/leancodebox/GooseForum/app/models/forum/pageConfig"

type LinksPageProps struct {
	Groups     []LinkGroupPayload `json:"groups"`
	TotalCount int                `json:"totalCount"`
}

type LinkGroupPayload struct {
	Name  string              `json:"name"`
	Emoji string              `json:"emoji"`
	Color string              `json:"color"`
	Links []FriendLinkPayload `json:"links"`
}

type FriendLinkPayload struct {
	Name    string `json:"name"`
	Desc    string `json:"desc"`
	URL     string `json:"url"`
	LogoURL string `json:"logoUrl"`
}

type SponsorsPageProps struct {
	Sections   []SponsorSectionPayload  `json:"sections"`
	TotalCount int                      `json:"totalCount"`
	Content    SponsorsPageIntroPayload `json:"content"`
	Contact    SponsorsContactPayload   `json:"contact"`
	Rules      []SponsorsRulePayload    `json:"rules"`
}

type SponsorSectionPayload struct {
	Key      string           `json:"key"`
	Label    string           `json:"label"`
	Tone     string           `json:"tone"`
	Sponsors []SponsorPayload `json:"sponsors"`
}

type SponsorPayload struct {
	Name      string `json:"name"`
	Message   string `json:"message"`
	Link      string `json:"link"`
	AvatarURL string `json:"avatarUrl"`
}

type SponsorsPageIntroPayload = pageConfig.SponsorsPageIntro

type SponsorsContactPayload = pageConfig.SponsorsContact

type SponsorsRulePayload = pageConfig.SponsorsRule
