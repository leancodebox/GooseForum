package forum

import (
	"testing"

	"github.com/leancodebox/GooseForum/app/http/controllers/vo"
	"github.com/leancodebox/GooseForum/app/service/badgeservice"
)

func TestBuildParticipantsPreservesWornBadges(t *testing.T) {
	moderator := &badgeservice.UserBadge{Code: "moderator"}
	robot := &badgeservice.UserBadge{Code: "robot"}
	topic := &vo.TopicsSimpleVo{
		AuthorId:  1,
		Username:  "author",
		WornBadge: moderator,
		Posters:   []vo.PosterVo{{Id: 2, Username: "poster", WornBadge: robot}},
	}

	participants := buildParticipants(topic)
	if len(participants) != 2 {
		t.Fatalf("participants length = %d, want 2", len(participants))
	}
	if participants[0].WornBadge == nil || participants[0].WornBadge.Code != "robot" {
		t.Fatalf("poster worn badge = %#v", participants[0].WornBadge)
	}
	if participants[1].WornBadge == nil || participants[1].WornBadge.Code != "moderator" {
		t.Fatalf("author worn badge = %#v", participants[1].WornBadge)
	}
}

func TestBuildParticipantsKeepsFirstFourDistinctPosters(t *testing.T) {
	topic := &vo.TopicsSimpleVo{AuthorId: 8, Posters: []vo.PosterVo{{Id: 0}, {Id: 3}, {Id: 3}, {Id: 2}, {Id: 8}, {Id: 4}, {Id: 5}}}
	got := buildParticipants(topic)
	if len(got) != 4 || got[0].ID != 3 || got[1].ID != 2 || got[2].ID != 8 || got[3].ID != 4 {
		t.Fatal(got)
	}
	if got := buildParticipants(&vo.TopicsSimpleVo{}); got == nil || len(got) != 0 {
		t.Fatal("empty participants must serialize as []")
	}
}
