package searchservice

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/leancodebox/GooseForum/app/bundles/connect/meiliconnect"
	"github.com/meilisearch/meilisearch-go"
	"github.com/samber/lo"
)

// SearchRequest is a topic search request.
type SearchRequest struct {
	QuestionCategories []uint64 `json:"-"`
	QuestionFilter     string   `json:"qa,omitempty"`
	Query              string   `json:"query"`
	Sort               string   `json:"sort"`
	Categories         []uint64 `json:"categories"`
	FilterByCategories bool     `json:"filterByCategories"`
	Limit              int      `json:"limit"`
	Offset             int      `json:"offset"`
	IncludeMatches     bool     `json:"-"`
}

// SearchResult is one search hit.
type SearchResult struct {
	ID    uint64       `json:"id"`
	Title string       `json:"title"`
	Match *SearchMatch `json:"match,omitempty"`
}

// SearchResponse is the topic search response.
type SearchResponse struct {
	Results []SearchResult `json:"results"`
	Total   int64          `json:"total"`
}

// SearchTopics returns topic IDs and titles directly from Meilisearch.
func SearchTopics(req SearchRequest) (*SearchResponse, error) {
	questionsOnly := req.QuestionFilter == "question" || req.QuestionFilter == "solved" || req.QuestionFilter == "unsolved"
	if (req.FilterByCategories && len(req.Categories) == 0) || (questionsOnly && len(req.QuestionCategories) == 0) {
		return &SearchResponse{Results: []SearchResult{}}, nil
	}
	if !meiliconnect.IsAvailable() {
		return &SearchResponse{
			Results: []SearchResult{},
			Total:   0,
		}, nil
	}

	client := meiliconnect.GetClient()
	index := client.Index(TopicIndex)

	searchReq := &meilisearch.SearchRequest{
		Query:  req.Query,
		Limit:  int64(req.Limit),
		Offset: int64(req.Offset),
	}

	searchReq.Filter = buildTopicFilter(req)

	searchReq.AttributesToRetrieve = []string{"id", "title"}
	if req.IncludeMatches {
		searchReq.AttributesToRetrieve = append(searchReq.AttributesToRetrieve, "searchContent", "searchPosts")
		searchReq.ShowMatchesPosition = true
	}
	switch req.Sort {
	case "new":
		searchReq.Sort = []string{"createdAt:desc"}
	case "updated":
		searchReq.Sort = []string{"updatedAt:desc"}
	}

	searchResp, err := index.Search(context.Background(), req.Query, searchReq)
	if err != nil {
		return nil, fmt.Errorf("搜索失败: %w", err)
	}

	hits := lo.FilterMap(searchResp.Hits, func(hit meilisearch.Hit, _ int) (searchHit, bool) {
		itemResult := searchHit{}
		if err := hit.Decode(&itemResult); err != nil {
			slog.Error("failed to decode search hit", "err", err)
			return searchHit{}, false
		}
		return itemResult, itemResult.ID > 0
	})
	results, err := buildSearchResults(hits, req.IncludeMatches)
	if err != nil {
		return nil, err
	}

	return &SearchResponse{
		Results: results,
		Total:   searchResp.EstimatedTotalHits,
	}, nil
}

func buildTopicFilter(req SearchRequest) string {
	filters := []string{"topicStatus = 1", "processStatus = 0"}
	if req.QuestionFilter != "" && req.QuestionFilter != "all" && len(req.QuestionCategories) > 0 {
		ids := lo.Map(req.QuestionCategories, func(id uint64, _ int) string { return fmt.Sprint(id) })
		operator := "IN"
		if req.QuestionFilter == "discussion" {
			operator = "NOT IN"
		}
		filters = append(filters, "mainCategory "+operator+" ["+strings.Join(ids, ", ")+"]")
		if req.QuestionFilter == "solved" || req.QuestionFilter == "unsolved" {
			filters = append(filters, fmt.Sprintf("hasAnswer = %t", req.QuestionFilter == "solved"))
		}
	}
	if req.FilterByCategories {
		categories := lo.Map(req.Categories, func(categoryID uint64, _ int) string {
			return fmt.Sprintf("mainCategory = %d", categoryID)
		})
		filters = append(filters, fmt.Sprintf("(%s)", strings.Join(categories, " OR ")))
	}
	return strings.Join(filters, " AND ")
}
