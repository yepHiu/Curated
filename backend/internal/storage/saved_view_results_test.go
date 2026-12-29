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

// TestSavedViewOrderAndLegacyTabs verifies all grid orderings use effective fields before paging.
func TestSavedViewOrderAndLegacyTabs(t *testing.T) {
	ctx := context.Background()
	s := newSavedViewTestStore(t)
	for _, code := range []string{"ABC-2", "ABC-10"} {
		if _, err := s.PersistScanMovie(ctx, contracts.ScanFileResultDTO{Number: code, Path: "/fixture/" + code + ".mp4"}); err != nil {
			t.Fatal(err)
		}
	}
	_, err := s.db.Exec(`UPDATE movies SET added_at='2020-01-01',studio='',rating=5,year=2020,release_date='2020-01-01';
 UPDATE movies SET added_at='2021-01-01',user_studio='Studio',user_rating=1,user_release_date='2022-01-01' WHERE code='ABC-10';
 INSERT INTO actors(name) VALUES ('Actor');
 INSERT INTO movie_actors(movie_id,actor_id) SELECT m.id,a.id FROM movies m,actors a WHERE m.code='ABC-10' AND a.name='Actor'`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ sort, tab, want string }{
		{"", "all", "ABC-10"}, {"", "new", "ABC-10"}, {"", "top-rated", "ABC-2"},
		{"release", "top-rated", "ABC-10"}, {"rating", "all", "ABC-2"}, {"year", "all", "ABC-10"},
		{"code", "all", "ABC-2"}, {"actor", "all", "ABC-10"}, {"studio", "all", "ABC-10"},
	} {
		f := contracts.SavedViewFiltersV1{SchemaVersion: 1, Mode: "library", Sort: tc.sort, Tab: tc.tab}
		id := tc.tab + "-" + tc.sort
		if _, err := s.CreateSavedView(ctx, id, id, f, time.Now()); err != nil {
			t.Fatal(err)
		}
		page, err := s.RunSavedView(ctx, id, 1, 0)
		if err != nil || page.Total != 2 || len(page.Items) != 1 || page.Items[0].Code != tc.want {
			t.Fatalf("sort %s tab %s: %+v %v", tc.sort, tc.tab, page, err)
		}
	}
}

func TestSavedViewSeries(t *testing.T) {
	s := newSavedViewTestStore(t)
	ctx := t.Context()
	for _, code := range []string{"SONE-001", "sone_002", "SONEX-001", "START-003", "123-456"} {
		if _, err := s.PersistScanMovie(ctx, contracts.ScanFileResultDTO{Number: code, Path: "/fixture/" + code + ".mp4"}); err != nil {
			t.Fatal(err)
		}
	}
	page, err := s.ListMovies(ctx, contracts.ListMoviesRequest{Series: "sone", Limit: 1})
	if err != nil || page.Total != 2 || len(page.Items) != 1 {
		t.Fatalf("series page: %+v, %v", page, err)
	}
	f := contracts.SavedViewFiltersV1{SchemaVersion: 1, Series: "sone,START"}
	if _, err := s.CreateSavedView(ctx, "series", "Series", f, time.Now()); err != nil {
		t.Fatal(err)
	}
	page, err = s.RunSavedView(ctx, "series", 1, 2)
	if err != nil || page.Total != 3 || len(page.Items) != 1 || page.Items[0].Code != "START-003" {
		t.Fatalf("saved series default code sort: %+v, %v", page, err)
	}

	if _, err := s.db.Exec(`UPDATE movies SET added_at=CASE code WHEN 'START-003' THEN '2026-01-03' WHEN 'sone_002' THEN '2026-01-02' ELSE '2026-01-01' END`); err != nil {
		t.Fatal(err)
	}
	fAdded := contracts.SavedViewFiltersV1{SchemaVersion: 1, Series: "sone,START", Sort: "added"}
	if _, err := s.CreateSavedView(ctx, "series-added", "Series Added", fAdded, time.Now()); err != nil {
		t.Fatal(err)
	}
	page, err = s.RunSavedView(ctx, "series-added", 1, 0)
	if err != nil || page.Total != 3 || len(page.Items) != 1 || page.Items[0].Code != "START-003" {
		t.Fatalf("saved series explicit added sort: %+v, %v", page, err)
	}
}
