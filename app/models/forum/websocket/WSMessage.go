package wsmodel

type WSMessage struct {
	Type           string `json:"type"`
	User           User   `json:"user,omitempty"`
	ContentPreview string `json:"contentPreview,omitempty"`
	Topic          Topic  `json:"topic,omitempty"`
	Post           Post   `json:"post,omitempty"`
	Timestamp      int64  `json:"timestamp,omitempty"`
}