package page

type HomeProps struct {
	PublicMaxTopicID *uint64             `json:"publicMaxTopicId,omitempty"`
	Sort             string              `json:"sort"`
	Tabs             []TabPayload        `json:"tabs"`
	Topics           []TopicPayload      `json:"topics"`
	Pagination       PaginationPayload   `json:"pagination"`
	Announcement     AnnouncementPayload `json:"announcement"`
}

type TabPayload struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Color  string `json:"color,omitempty"`
	URL    string `json:"url"`
	Active bool   `json:"active"`
}

type PaginationPayload struct {
	Page     int    `json:"page"`
	NextPage int    `json:"nextPage"`
	HasNext  bool   `json:"hasNext"`
	NextURL  string `json:"nextUrl"`
}

type AnnouncementPayload struct {
	Enabled     bool                      `json:"enabled"`
	HTML        string                    `json:"html"`
	PublishedAt int64                     `json:"publishedAt,omitempty"`
	Items       []AnnouncementItemPayload `json:"items"`
}

type AnnouncementItemPayload struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	HTML  string `json:"html"`
}
