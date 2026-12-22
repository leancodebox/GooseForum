package pageConfig

import "time"

type Interaction struct {
	Enabled          bool             `json:"enabled"`
	AllowedTypes     []string         `json:"allowedTypes"`
	DelayMinutes     int              `json:"delayMinutes"`
	MinIntervalHours int              `json:"minIntervalHours"`
	DailyUserLimit   int              `json:"dailyUserLimit"`
	DailySiteLimit   int              `json:"dailySiteLimit"`
	MaxUnreturned    int              `json:"maxUnreturned"`
	BackoffHours     []int            `json:"backoffHours"`
	InactiveDays     int              `json:"inactiveDays"`
	Since            map[string]int64 `json:"since"`
}

func DefaultInteraction() *Interaction {
	return &Interaction{AllowedTypes: []string{"comment", "post_reply", "mention"}, DelayMinutes: 10, MinIntervalHours: 2, DailyUserLimit: 3, DailySiteLimit: 1000, MaxUnreturned: 5, BackoffHours: []int{24, 72, 168, 360}, InactiveDays: 90}
}

func (p *Interaction) Valid() bool {
	if p == nil || p.DelayMinutes < 5 || p.DelayMinutes > 60 || p.MinIntervalHours < 2 || p.MinIntervalHours > 24 || p.MaxUnreturned < 1 || p.MaxUnreturned > 5 || len(p.BackoffHours) != p.MaxUnreturned-1 || p.InactiveDays < 7 || p.InactiveDays > 90 || p.DailySiteLimit < 1 || p.DailyUserLimit < 1 || p.DailySiteLimit > 100000000 || p.DailyUserLimit > 100000000 || (p.Enabled && len(p.AllowedTypes) == 0) {
		return false
	}
	last := p.MinIntervalHours
	for _, v := range p.BackoffHours {
		if v < last || v > 720 {
			return false
		}
		last = v
	}
	return ValidMailTypes(p.AllowedTypes)
}

func ValidMailTypes(types []string) bool {
	seen := map[string]bool{}
	for _, t := range types {
		if seen[t] || (t != "mention" && t != "comment" && t != "post_reply") {
			return false
		}
		seen[t] = true
	}
	return true
}

func (m MailSettingsConfig) InteractionsEnabled() bool {
	return m.EnableMail && m.Interaction.Valid() && m.Interaction.Enabled
}

func (m *MailSettingsConfig) PrepareInteraction(old MailSettingsConfig, now time.Time) bool {
	if m.Interaction == nil {
		m.Interaction = DefaultInteraction()
	}
	p := m.Interaction
	if !p.Valid() || (m.InteractionsEnabled() && (m.SmtpHost == "" || m.SmtpPort <= 0 || m.SmtpPort > 65535)) {
		return false
	}
	p.Since = map[string]int64{}
	if m.InteractionsEnabled() {
		for _, t := range p.AllowedTypes {
			since := now.UnixMilli()
			if old.InteractionsEnabled() && old.Interaction.Since[t] > 0 {
				since = old.Interaction.Since[t]
			}
			p.Since[t] = since
		}
	}
	return true
}
