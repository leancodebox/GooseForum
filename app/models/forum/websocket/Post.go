package wsmodel

type Post struct {
	ID     int64  `json:"id"`
	PostNo int64  `json:"postNo"`
	URL    string `json:"url"`
}