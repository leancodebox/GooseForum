package page

import "github.com/leancodebox/GooseForum/app/models/forum/attachments"

type PublishPageProps struct {
	TopicID    uint64                   `json:"topicId"`
	IsEditing  bool                     `json:"isEditing"`
	Categories []PublishCategoryPayload `json:"categories"`
	Topic      PublishTopicPayload      `json:"topic"`
}

type PublishCategoryPayload struct {
	ID           uint64 `json:"id"`
	Name         string `json:"name"`
	Color        string `json:"color"`
	IsRestricted bool   `json:"isRestricted"`
	IsQuestion   bool   `json:"isQuestion,omitempty"`
	CanCreate    bool   `json:"canCreate"`
}

type ModerationPageProps struct {
	CategoryTabs []TabPayload      `json:"categoryTabs"`
	Topics       []TopicPayload    `json:"topics"`
	Pagination   PaginationPayload `json:"pagination"`
}

type PublishTopicPayload struct {
	PostID        uint64             `json:"postId,omitempty"`
	OneboxHTML    string             `json:"oneboxHtml,omitempty"`
	Attachments   []attachments.Info `json:"attachments"`
	Version       uint64             `json:"version"`
	SourceVersion uint8              `json:"sourceVersion"`
	Title         string             `json:"title"`
	Content       string             `json:"content"`
	CategoryIDs   []uint64           `json:"categoryIds"`
	TopicStatus   int8               `json:"topicStatus"`
}
