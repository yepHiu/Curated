package app

import (
	"curated-backend/internal/storage"
	"testing"
)

func TestCaptureSummary(t *testing.T) {
	rows := []storage.CaptureMovie{
		{ID: "a", Title: "First", Actors: []string{"A", "a", "B"}, Tags: []string{"Drama", "1080p", "HEVC", "4K"}, Frames: 60, Positions: 1, Days: map[string]bool{"day": true}},
		{ID: "b", Title: "Second", Watched: true, Actors: []string{"A"}, Tags: []string{"Drama"}, Frames: 3, Positions: 2, Days: map[string]bool{"day": true}},
		{ID: "c", Watched: true, Actors: []string{"A"}}}
	got := summarizeCaptures(rows)
	if got.Total.Frames != 63 || got.Total.Days != 1 || got.Total.Movies != 2 || got.Total.Covered != 1 || got.Total.Watched != 2 || len(got.Tags) != 1 || len(got.Actors) != 2 || got.Actors[0].Movies != 2 || got.Actors[0].Frames != 63 || got.Movies[0].Name != "First" {
		t.Fatalf("%+v", got)
	}
}
