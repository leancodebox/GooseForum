package wsmodel

type ClientMsg struct {
	Type     string  `json:"type"`
	TopicIDs []int64 `json:"topic_ids,omitempty"`
}