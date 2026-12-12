package app

import (
	"sort"
	"strings"
	"testing"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

// TestHomepageTopicRepresentatives 将跨页结果与全量排名对照，并核对两种排除规则。
func TestHomepageTopicRepresentatives(t *testing.T) {
	f := newHomepageRecommendationFixture(t, 108)
	ctx := t.Context()
	if err := f.store.SaveTopicVocabulary(ctx, []storage.TopicDefinition{{Name: "Archive"}}); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 108; i++ {
		if err := f.store.PatchMovieUserPrefs(ctx, strings.ToLower(testMovieCode(i)), contracts.PatchMovieInput{UserTagsSet: true, UserTags: []string{"Archive"}}); err != nil {
			t.Fatal(err)
		}
	}
	topics, err := f.store.ListLibraryTopics(ctx, 100, 0)
	if err != nil || len(topics) != 1 {
		t.Fatal(topics, err)
	}
	topic := topics[0]
	topic.MovieCount = 100 // 模拟计数后继续入库，强制读取第二页。
	page, err := f.store.ListMovies(ctx, contracts.ListMoviesRequest{Mode: "library", TopicID: topic.ID, Limit: 200})
	if err != nil || len(page.Items) != 108 {
		t.Fatal(page.Total, err)
	}
	const day = "2026-12-13"
	// 全量排序仅用于校验流式选取的名次。
	sort.SliceStable(page.Items, func(i, j int) bool {
		return topicDailyRank(day, page.Items[i].ID) < topicDailyRank(day, page.Items[j].ID)
	})
	policy := homepageRecommendationFeedbackPolicy{excludedMovieIDs: map[string]struct{}{page.Items[0].ID: {}}}
	got, err := f.app.topicRepresentatives(ctx, topic, day, policy, map[string]bool{page.Items[1].ID: true})
	if err != nil || len(got) != 6 {
		t.Fatal(len(got), err)
	}
	for i, m := range got {
		if m.ID != page.Items[i+2].ID {
			t.Fatal(i, m.ID, page.Items[i+2].ID)
		}
	}
}
