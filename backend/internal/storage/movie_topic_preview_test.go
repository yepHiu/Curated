package storage

import (
	"context"
	"curated-backend/internal/contracts"
	"testing"
)

// TestMovieTopicPreview confirms that a source tag cannot satisfy a user tag edit and a preview leaves no writes.
func TestMovieTopicPreview(t *testing.T) {
	s := newSavedViewTestStore(t)
	ctx := context.Background()
	movie, err := s.PersistScanMovie(ctx, contracts.ScanFileResultDTO{Number: "ABC-101", Path: "/fixture/movie.mp4"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO tags(name,type) VALUES ('Mystery','nfo'); INSERT INTO movie_tags(movie_id,tag_id) SELECT ?,id FROM tags WHERE name='Mystery'`, movie.MovieID); err != nil {
		t.Fatal(err)
	}
	ids := []string{movie.MovieID, "missing", movie.MovieID}
	add := []string{"Mystery"}
	preview, err := s.PreviewMovieTopicChanges(ctx, ids, nil, add, nil)
	if err != nil || len(preview.Changed) != 1 || len(preview.Unchanged) != 0 || len(preview.Missing) != 1 {
		t.Fatalf("add: %+v %v", preview, err)
	}
	empty := []string{}
	preview, err = s.PreviewMovieTopicChanges(ctx, ids, &empty, add, add)
	if err != nil || len(preview.Unchanged) != 1 || len(preview.Changed) != 0 {
		t.Fatalf("set/add/remove: %+v %v", preview, err)
	}
	var writes int
	if err := s.db.QueryRow(`SELECT (SELECT count(*) FROM mcp_snapshot_batches)+(SELECT count(*) FROM tags WHERE type='user' AND name='Mystery')`).Scan(&writes); err != nil || writes != 0 {
		t.Fatalf("writes after preview: %d %v", writes, err)
	}
}
