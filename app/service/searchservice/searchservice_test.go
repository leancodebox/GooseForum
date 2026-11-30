package searchservice

import "testing"

func TestBuildTopicFilterAlwaysExcludesHiddenTopics(t *testing.T) {
	if got := buildTopicFilter(SearchRequest{}); got != "topicStatus = 1 AND processStatus = 0" {
		t.Fatalf("filter = %q", got)
	}
}

func TestBuildTopicFilterAddsReadableCategories(t *testing.T) {
	got := buildTopicFilter(SearchRequest{
		Categories:         []uint64{2, 7},
		FilterByCategories: true,
	})
	want := "topicStatus = 1 AND processStatus = 0 AND (mainCategory = 2 OR mainCategory = 7)"
	if got != want {
		t.Fatalf("filter = %q, want %q", got, want)
	}
}

func TestQuestionSearchFiltersKeepAudienceAndVisibility(t *testing.T) {
	for filter, predicate := range map[string]string{
		"discussion": "mainCategory NOT IN [7, 9]",
		"question":   "mainCategory IN [7, 9]",
		"solved":     "mainCategory IN [7, 9] AND hasAnswer = true",
		"unsolved":   "mainCategory IN [7, 9] AND hasAnswer = false",
	} {
		got := buildTopicFilter(SearchRequest{QuestionFilter: filter, QuestionCategories: []uint64{7, 9}, FilterByCategories: true, Categories: []uint64{7}})
		want := "topicStatus = 1 AND processStatus = 0 AND " + predicate + " AND (mainCategory = 7)"
		if got != want {
			t.Errorf("%s filter = %q, want %q", filter, got, want)
		}
	}
}
