package storage

import (
	"context"
	"curated-backend/internal/contracts"
	"testing"
)

// TestResumeCandidates exercises per-part progress, unknown duration, and historical movie-level fallback.
func TestResumeCandidates(t *testing.T) {
	s := newSavedViewTestStore(t)
	ctx := context.Background()
	seeded, err := s.PersistScanMovie(ctx, contracts.ScanFileResultDTO{Number: "ABC-101", Path: "/fixture/ABC-101-CD1.mp4"})
	if err != nil {
		t.Fatal(err)
	}
	files, err := s.ListMovieFiles(ctx, seeded.MovieID, "ABC-101")
	if err != nil || len(files) != 1 {
		t.Fatalf("files: %+v %v", files, err)
	}
	first := files[0].ID
	if _, err := s.db.Exec(`INSERT INTO movie_files(id,movie_id,location,part_index) VALUES ('part2',?,'/fixture/part2.mp4',2)`, seeded.MovieID); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertPlaybackProgress(contracts.WithMovieFileSelection(ctx, first), seeded.MovieID, 900, 1800); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertPlaybackProgress(contracts.WithMovieFileSelection(ctx, "part2"), seeded.MovieID, 300, 0); err != nil {
		t.Fatal(err)
	}
	items, err := s.ListResumeCandidates(ctx, 15, 20, 0)
	if err != nil || len(items) != 1 || items[0].FileID != first || items[0].PartIndex != 1 || *items[0].RemainingSec != 900 {
		t.Fatalf("budget: %+v %v", items, err)
	}
	items, err = s.ListResumeCandidates(ctx, 0, 20, 0)
	if err != nil || len(items) != 2 || items[0].RemainingSec != nil {
		t.Fatalf("unbounded: %+v %v", items, err)
	}
	if _, err := s.db.Exec(`DELETE FROM movie_file_progress WHERE file_id='part2'; UPDATE playback_progress SET file_id=''; UPDATE movie_file_progress SET position_sec=duration_sec`); err != nil {
		t.Fatal(err)
	}
	items, err = s.ListResumeCandidates(ctx, 0, 20, 0)
	if err != nil || len(items) != 1 || items[0].FileID != "" {
		t.Fatalf("legacy: %+v %v", items, err)
	}
}
