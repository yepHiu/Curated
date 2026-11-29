package storage

import (
	"context"
	"testing"
	"time"

	"curated-backend/internal/contracts"
)

// TestRunSavedView checks category, date, favorite and runtime filters before natural-sort pagination.
func TestRunSavedView(t *testing.T) {
	s := newSavedViewTestStore(t)
	ctx := context.Background()
	for _, code := range []string{"FC2-10", "FC2-2", "FC2-3", "FC2-4", "FC2-5", "ABC-123"} {
		_, err := s.PersistScanMovie(ctx, contracts.ScanFileResultDTO{Number: code, Path: "/fixture/" + code + ".mp4"})
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := s.db.Exec(`UPDATE movies SET runtime_minutes=CASE code WHEN 'FC2-3' THEN 150 ELSE 45 END,is_favorite=(code!='FC2-4'),added_at=CASE code WHEN 'FC2-5' THEN '2000-01-01' ELSE CURRENT_TIMESTAMP END`)
	if err != nil {
		t.Fatal(err)
	}
	f := contracts.SavedViewFiltersV1{SchemaVersion: 1, Mode: "fc2", Sort: "code", FavoriteOnly: true, Runtime: "short", AddedWithinDays: 1, Query: "fc2"}
	if _, err := s.CreateSavedView(ctx, "short", "Short", f, time.Now()); err != nil {
		t.Fatal(err)
	}
	for offset, want := range []string{"FC2-2", "FC2-10"} {
		page, err := s.RunSavedView(ctx, "short", 1, offset)
		if err != nil || page.Total != 2 || len(page.Items) != 1 || page.Items[0].Code != want {
			t.Fatalf("page %d: %+v, %v", offset, page, err)
		}
	}
}
