package app

import (
	"context"
	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
	"testing"
)

func TestCaptureEvidence(t *testing.T) {
	movies := []storage.CaptureMovie{{ID: "a", Actors: []string{"Alice"}, Tags: []string{"drama"}, Watched: true, Frames: 60, Positions: 1}, {ID: "b", Actors: []string{"Alice"}, Tags: []string{"drama"}, Watched: true, Positions: 5}, {ID: "c", Actors: []string{"Alice"}, Tags: []string{"drama"}, Watched: true, Positions: 9}, {ID: "d", Watched: true}, {ID: "e", Watched: true}}
	profile := buildCaptureProfile(movies)
	m := contracts.MovieListItemDTO{ID: "new", Actors: []string{"alice"}, Tags: []string{"Drama"}}
	bonus, reason := profile.boost(m)
	if bonus <= 0 || bonus > 10 || reason.Code != "capture_actor" {
		t.Fatal(bonus, reason)
	}
	m.ID = "a"
	if b, _ := profile.boost(m); b != 0 {
		t.Fatal("self counted")
	}
	m.ID = "new"
	m.Actors = nil
	if _, r := profile.boost(m); r.Code != "capture_tag" {
		t.Fatal(r)
	}
	policy := homepageRecommendationFeedbackPolicy{captures: profile}
	rank := func() homepageDailyCandidate {
		return rankHomepageDailyCandidates([]contracts.MovieListItemDTO{m}, "2026-12-20", nil, nil, policy)[0]
	}
	candidate := rank()
	if candidate.score != bonus || homepageRecommendationReasons(candidate, "2026-12-20")[0].Code != "capture_tag" {
		t.Fatal(candidate)
	}
	policy.lessTags = map[string][]storage.HomepageRecommendationFeedbackRecord{"drama": {{ID: "less"}}}
	if rank().score != 0 {
		t.Fatal("overrode feedback")
	}
	low := 1.0
	m.UserRating = &low
	if b, _ := profile.boost(m); b != 0 {
		t.Fatal("low rating")
	}
	m.UserRating = nil
	movies[1].Watched = false
	if b, _ := buildCaptureProfile(movies).boost(m); b != 0 {
		t.Fatal("unwatched capture contributed")
	}
}
func TestCaptureSwitchInvalidatesDailySnapshot(t *testing.T) {
	f := newHomepageRecommendationFixture(t, 18)
	ctx := context.Background()
	day := "2026-12-20"
	for _, enabled := range []bool{false, true, false} {
		if err := f.app.SetCaptureRecommendations(ctx, enabled); err != nil {
			t.Fatal(err)
		}
		dto, err := f.app.GetOrCreateHomepageDailyRecommendations(ctx, day)
		if err != nil || dto.GenerationVersion != captureVersion(enabled) {
			t.Fatal(dto, err)
		}
	}
}
