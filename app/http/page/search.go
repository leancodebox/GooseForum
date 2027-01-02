package page

import "github.com/leancodebox/GooseForum/app/service/searchservice"

type SearchPageProps struct {
	QuestionFilter string                                `json:"questionFilter"`
	Query          string                                `json:"query"`
	Sort           string                                `json:"sort"`
	Matches        map[uint64]*searchservice.SearchMatch `json:"matches"`
	Topics         []TopicPayload                        `json:"topics"`
	Total          int64                                 `json:"total"`
	TotalPages     int                                   `json:"totalPages"`
	Pagination     PaginationPayload                     `json:"pagination"`
}
