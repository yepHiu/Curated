package storage

import (
	"context"
	"testing"
	"time"
)

func TestCaptureMoviesNoImageColumns(t *testing.T) {
	s := newPersonalInsightsTestStore(t)
	ctx := context.Background()
	for _, id := range []string{"a", "b", "trash"} {
		seedPersonalInsightsMovie(t, s, id, "x", nil)
	}
	seedPersonalInsightsWatch(t, s, "2026-03-01", "b", 20)
	// Shadow the table with a metadata-only schema. Referencing any image column fails.
	s.db.SetMaxOpenConns(1)
	_, err := s.db.Exec(`UPDATE movies SET trashed_at='gone' WHERE id='trash';
 CREATE TEMP TABLE curated_frames(movie_id TEXT,file_id TEXT,position_sec REAL,captured_at TEXT);
 INSERT INTO curated_frames VALUES
 ('a','p1',1,'2026-02-28T16:00:00Z'),('a','p1',10,'2026-02-28T16:00:01Z'),('a','p1',11,'2026-02-28T16:00:02Z'),
 ('a','p2',1,'2026-03-01T08:00:01+08:00'),('a','p2',22,'2026-03-01T16:00:00Z'),('trash','p',1,'2026-03-01T01:00:00Z');`)
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.CaptureMovies(ctx, "2026-03-01", "2026-03-01", time.FixedZone("local", 28800))
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].Positions != 3 || out[0].Frames != 4 || !out[0].Days["2026-03-01"] || out[0].Watched || !out[1].Watched || out[1].Frames != 0 {
		t.Fatalf("%+v", out)
	}
	if enabled, err := s.CaptureRecommendationsEnabled(ctx); err != nil || enabled {
		t.Fatal(enabled, err)
	}
	if err := s.SetCaptureRecommendations(ctx, true); err != nil {
		t.Fatal(err)
	}
	if enabled, err := s.CaptureRecommendationsEnabled(ctx); err != nil || !enabled {
		t.Fatal(enabled, err)
	}
}
