package storage

import (
	"context"
	"curated-backend/internal/contracts"
	"testing"
)

// TestMetadataGaps checks local poster registration, overrides, trash exclusion and empty pages.
func TestMetadataGaps(t *testing.T) {
	ctx := context.Background()
	s := newSavedViewTestStore(t)
	for _, code := range []string{"ABC-101", "ABC-102", "ABC-103"} {
		if _, err := s.PersistScanMovie(ctx, contracts.ScanFileResultDTO{Number: code, Path: "/fixture/" + code + ".mp4"}); err != nil {
			t.Fatal(err)
		}
	}
	_, err := s.db.Exec(`UPDATE movies SET trashed_at='removed' WHERE code='ABC-103';
 UPDATE movies SET user_summary='Personal summary' WHERE code='ABC-101';
 INSERT INTO media_assets(id,movie_id,type,local_path) SELECT 'poster',id,'local_poster','fixture' FROM movies WHERE code='ABC-102'`)
	if err != nil {
		t.Fatal(err)
	}
	for field, want := range map[string]string{"cover": "ABC-101", "summary": "ABC-102"} {
		items, total, err := s.ListMetadataGaps(ctx, field, 1, 0)
		if err != nil || total != 1 || len(items) != 1 || items[0].Code != want || len(items[0].Missing) != 1 || items[0].Missing[0] != field {
			t.Fatalf("%s: %+v %d %v", field, items, total, err)
		}
	}
	items, total, err := s.ListMetadataGaps(ctx, "all", 2, 2)
	if err != nil || len(items) != 0 || total != 2 {
		t.Fatalf("empty page: %+v %d %v", items, total, err)
	}
}
