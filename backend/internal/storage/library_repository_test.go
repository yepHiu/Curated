package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"curated-backend/internal/contracts"
	"curated-backend/internal/scraper"
)

func TestListMovies_RecentModeUsesThirtyDayWindow(t *testing.T) {
	t.Parallel()

	store, err := NewSQLiteStore(filepath.Join(t.TempDir(), "recent-mode.db"))
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("failed to migrate store: %v", err)
	}

	insertMovie := func(id string, addedAt time.Time) {
		t.Helper()
		if _, err := store.db.ExecContext(ctx, `
			INSERT INTO movies (
				id, title, code, studio, summary, runtime_minutes, rating, is_favorite,
				added_at, location, resolution, year, created_at, updated_at
			) VALUES (?, ?, ?, '', '', 0, 0, 0, ?, ?, '1080p', 0, ?, ?)`,
			id,
			id,
			id,
			addedAt.Format(time.RFC3339Nano),
			filepath.Join(t.TempDir(), id+".mp4"),
			addedAt.Format(time.RFC3339Nano),
			addedAt.Format(time.RFC3339Nano),
		); err != nil {
			t.Fatalf("insert %s: %v", id, err)
		}
	}

	now := time.Now().UTC()
	insertMovie("recent-movie", now.Add(-24*time.Hour))
	insertMovie("old-movie", now.Add(-31*24*time.Hour))

	page, err := store.ListMovies(ctx, contracts.ListMoviesRequest{Mode: "recent", Limit: 10})
	if err != nil {
		t.Fatalf("list recent movies: %v", err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != "recent-movie" {
		t.Fatalf("recent page = %#v, want only recent-movie", page)
	}
}

func TestListMovies_QueryKeepsScrapedTitleReachableAfterUserTitleOverride(t *testing.T) {
	t.Parallel()
	store, err := NewSQLiteStore(filepath.Join(t.TempDir(), "title-alias.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO movies (id, title, user_title, code, studio, summary, runtime_minutes, rating, is_favorite, added_at, location, resolution, year, created_at, updated_at)
		VALUES ('m-title', 'Scraped Original Title', 'My Display Title', 'ABC-123', '', '', 0, 0, 0, ?, 'D:/Media/ABC-123.mp4', '1080p', 0, ?, ?)`, now, now, now); err != nil {
		t.Fatal(err)
	}
	page, err := store.ListMovies(ctx, contracts.ListMoviesRequest{Query: "scraped original", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != "m-title" || page.Items[0].Title != "My Display Title" {
		t.Fatalf("page = %+v", page)
	}
}

func TestListMovies_EmptyRelationsEncodeAsArrays(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store, err := NewSQLiteStore(filepath.Join(root, "test.db"))
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer func() {
		_ = store.Close()
	}()

	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("failed to migrate store: %v", err)
	}

	if _, err := store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{
		TaskID:   "task-empty-relations",
		Path:     "D:/Media/JAV/Main/NOACT-001.mp4",
		FileName: "NOACT-001.mp4",
		Number:   "NOACT-001",
	}); err != nil {
		t.Fatalf("failed to persist scan movie: %v", err)
	}

	page, err := store.ListMovies(ctx, contracts.ListMoviesRequest{Limit: 10})
	if err != nil {
		t.Fatalf("failed to list movies: %v", err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(page.Items))
	}
	if page.Items[0].Actors == nil {
		t.Fatal("Actors is nil, want empty slice")
	}
	if page.Items[0].Tags == nil {
		t.Fatal("Tags is nil, want empty slice")
	}

	b, err := json.Marshal(page)
	if err != nil {
		t.Fatalf("marshal page: %v", err)
	}
	body := string(b)
	if strings.Contains(body, `"actors":null`) || strings.Contains(body, `"tags":null`) {
		t.Fatalf("empty relation arrays encoded as null: %s", body)
	}
	if !strings.Contains(body, `"actors":[]`) || !strings.Contains(body, `"tags":[]`) {
		t.Fatalf("empty relation arrays not encoded as arrays: %s", body)
	}
}

func TestListMovies_LargePageDoesNotHitSQLiteVariableLimit(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store, err := NewSQLiteStore(filepath.Join(root, "large-page.db"))
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer func() {
		_ = store.Close()
	}()

	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("failed to migrate store: %v", err)
	}

	const movieCount = 33_000
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin seed tx: %v", err)
	}
	for i := 0; i < movieCount; i++ {
		code := fmt.Sprintf("BULK-%05d", i)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO movies (
				id, title, code, studio, summary, runtime_minutes, rating, is_favorite,
				added_at, location, resolution, year, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			strings.ToLower(code),
			code,
			code,
			"Studio",
			"Summary",
			0,
			0,
			0,
			"2026-01-01",
			filepath.Join(root, code+".mp4"),
			"mp4",
			0,
			"2026-01-01T00:00:00Z",
			"2026-01-01T00:00:00Z",
		); err != nil {
			_ = tx.Rollback()
			t.Fatalf("seed movie %d: %v", i, err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit seed tx: %v", err)
	}

	page, err := store.ListMovies(ctx, contracts.ListMoviesRequest{Limit: movieCount})
	if err != nil {
		t.Fatalf("large list movies: %v", err)
	}
	if page.Total != movieCount || len(page.Items) != movieCount {
		t.Fatalf("page total=%d items=%d, want %d", page.Total, len(page.Items), movieCount)
	}
}

func TestListMoviesAndGetMovieDetail(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store, err := NewSQLiteStore(filepath.Join(root, "test.db"))
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer func() {
		_ = store.Close()
	}()

	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("failed to migrate store: %v", err)
	}

	outcome, err := store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{
		TaskID:   "task-1",
		Path:     "D:/Media/JAV/Main/ABC-123.mp4",
		FileName: "ABC-123.mp4",
		Number:   "ABC-123",
	})
	if err != nil {
		t.Fatalf("failed to persist scan movie: %v", err)
	}

	if err := store.SaveMovieMetadata(ctx, scraper.Metadata{
		MovieID:        outcome.MovieID,
		Number:         "ABC-123",
		Title:          "Example Title",
		Summary:        "Example Summary",
		Studio:         "Sample Studio",
		Provider:       "javbus",
		Homepage:       "https://www.javbus.com/ABC-123",
		Actors:         []string{"Actor B", "Actor A"},
		Tags:           []string{"Tag B", "Tag A"},
		RuntimeMinutes: 120,
		Rating:         4.5,
	}); err != nil {
		t.Fatalf("failed to save movie metadata: %v", err)
	}

	page, err := store.ListMovies(ctx, contracts.ListMoviesRequest{Limit: 10})
	if err != nil {
		t.Fatalf("failed to list movies: %v", err)
	}
	if page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("unexpected page result: total=%d items=%d", page.Total, len(page.Items))
	}
	if page.Items[0].Title != "Example Title" || len(page.Items[0].Actors) != 2 || len(page.Items[0].Tags) != 2 {
		t.Fatalf("unexpected list item contents: %+v", page.Items[0])
	}

	movie, err := store.GetMovieDetail(ctx, outcome.MovieID)
	if err != nil {
		t.Fatalf("failed to get movie detail: %v", err)
	}
	if movie.Summary != "Example Summary" || movie.Code != "ABC-123" {
		t.Fatalf("unexpected movie detail: %+v", movie)
	}
	if movie.MetadataProvider != "javbus" {
		t.Fatalf("expected metadata provider javbus, got %q", movie.MetadataProvider)
	}
	if movie.Homepage != "https://www.javbus.com/ABC-123" {
		t.Fatalf("expected homepage, got %q", movie.Homepage)
	}
	if movie.MetadataRating != 4.5 || movie.Rating != 4.5 || movie.UserRating != nil {
		t.Fatalf("expected metadata rating 4.5 and no user override, got %+v", movie)
	}

	if err := store.PatchMovieUserPrefs(ctx, outcome.MovieID, contracts.PatchMovieInput{
		UserRatingSet: true,
		UserRating:    2.0,
	}); err != nil {
		t.Fatalf("patch user rating: %v", err)
	}
	movie, err = store.GetMovieDetail(ctx, outcome.MovieID)
	if err != nil {
		t.Fatalf("get after patch: %v", err)
	}
	if movie.Rating != 2.0 || movie.UserRating == nil || *movie.UserRating != 2.0 || movie.MetadataRating != 4.5 {
		t.Fatalf("expected user override 2.0 and metadata 4.5, got %+v", movie)
	}
	page, err = store.ListMovies(ctx, contracts.ListMoviesRequest{Limit: 10})
	if err != nil {
		t.Fatalf("list after patch: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].Rating != 2.0 {
		t.Fatalf("list effective rating want 2.0, got %+v", page.Items[0])
	}
}

func TestListActiveMovieCodeIndexSkipsTrash(t *testing.T) {
	t.Parallel()

	store, err := NewSQLiteStore(filepath.Join(t.TempDir(), "code-index.db"))
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer func() { _ = store.Close() }()
	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("failed to migrate store: %v", err)
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO movies (
			id, title, code, studio, summary, runtime_minutes, rating, is_favorite,
			added_at, location, resolution, year, created_at, updated_at
		) VALUES (?, ?, ?, '', '', 0, 0, 0, ?, ?, '1080p', 0, ?, ?)`,
		"ssis-001", "Active", "SSIS-001", now, filepath.Join(t.TempDir(), "a.mp4"), now, now,
	); err != nil {
		t.Fatalf("insert active: %v", err)
	}
	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO movies (
			id, title, code, studio, summary, runtime_minutes, rating, is_favorite,
			added_at, location, resolution, year, trashed_at, created_at, updated_at
		) VALUES (?, ?, ?, '', '', 0, 0, 0, ?, ?, '1080p', 0, ?, ?, ?)`,
		"ssis-002", "Trashed", "SSIS-002", now, filepath.Join(t.TempDir(), "b.mp4"), now, now, now,
	); err != nil {
		t.Fatalf("insert trash: %v", err)
	}

	index, err := store.ListActiveMovieCodeIndex(ctx)
	if err != nil {
		t.Fatalf("ListActiveMovieCodeIndex: %v", err)
	}
	if len(index) != 1 || index[0].ID != "ssis-001" || index[0].Code != "SSIS-001" {
		t.Fatalf("index = %+v", index)
	}
}

// TestListMovies_AddedSortUsesIngestionTimeNotCode 确认同日入库按 created_at 新到旧，而不是按番号 id。
func TestListMovies_AddedSortUsesIngestionTimeNotCode(t *testing.T) {
	t.Parallel()

	store, err := NewSQLiteStore(filepath.Join(t.TempDir(), "added-sort.db"))
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer func() { _ = store.Close() }()
	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("failed to migrate store: %v", err)
	}

	insert := func(id, addedAt, createdAt string) {
		t.Helper()
		// 插入同日、不同入库时刻的影片，番号顺序与时刻相反。
		if _, err := store.db.ExecContext(ctx, `
			INSERT INTO movies (
				id, title, code, studio, summary, runtime_minutes, rating, is_favorite,
				added_at, location, resolution, year, created_at, updated_at
			) VALUES (?, ?, ?, '', '', 0, 0, 0, ?, ?, '1080p', 0, ?, ?)`,
			id, id, strings.ToUpper(id), addedAt, filepath.Join(t.TempDir(), id+".mp4"), createdAt, createdAt,
		); err != nil {
			t.Fatalf("insert %s: %v", id, err)
		}
	}
	insert("zzz-999", "2026-09-15", "2026-09-15T18:00:00Z")
	insert("aaa-001", "2026-09-15", "2026-09-15T10:00:00Z")

	page, err := store.ListMovies(ctx, contracts.ListMoviesRequest{Limit: 10})
	if err != nil {
		t.Fatalf("list movies: %v", err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("len(items)=%d, want 2", len(page.Items))
	}
	if page.Items[0].ID != "zzz-999" || page.Items[1].ID != "aaa-001" {
		t.Fatalf("order = %s, %s; want later ingestion first, not catalog-code order", page.Items[0].ID, page.Items[1].ID)
	}
}

// TestMovieAddedAtTimestampMigrationPromotesDateOnlyValues 把日期-only added_at 提升为 created_at 时刻。
func TestMovieAddedAtTimestampMigrationPromotesDateOnlyValues(t *testing.T) {
	t.Parallel()

	store, err := NewSQLiteStore(filepath.Join(t.TempDir(), "added-at-migrate.db"))
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer func() { _ = store.Close() }()
	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("failed to migrate store: %v", err)
	}
	if _, err := store.db.ExecContext(ctx, `DELETE FROM schema_migrations WHERE name = '0051_movie_added_at_timestamp.sql'`); err != nil {
		t.Fatalf("rewind migration: %v", err)
	}
	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO movies (
			id, title, code, studio, summary, runtime_minutes, rating, is_favorite,
			added_at, location, resolution, year, created_at, updated_at
		) VALUES (
			'late-code', 'Late', 'AAA-001', '', '', 0, 0, 0,
			'2026-09-15', ?, '1080p', 0, '2026-09-15 18:00:00', '2026-09-15 18:00:00'
		)`, filepath.Join(t.TempDir(), "late.mp4")); err != nil {
		t.Fatalf("insert date-only movie: %v", err)
	}
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("re-apply migration: %v", err)
	}

	var addedAt string
	if err := store.db.QueryRowContext(ctx, `SELECT added_at FROM movies WHERE id = 'late-code'`).Scan(&addedAt); err != nil {
		t.Fatalf("read added_at: %v", err)
	}
	if addedAt != "2026-09-15T18:00:00Z" {
		t.Fatalf("added_at = %q, want RFC3339 created_at", addedAt)
	}
}

// TestMovieOrderRevision 覆盖同秒稳定顺序、等量重排及不影响分页的评分写入。
func TestMovieOrderRevision(t *testing.T) {
	s := newTopicTestStore(t)
	// load 按相同分页参数重新读取。
	load := func() contracts.MoviesPageDTO {
		page, err := s.ListMovies(t.Context(), contracts.ListMoviesRequest{Limit: 1})
		if err != nil {
			t.Fatal(err)
		}
		return page
	}
	if _, err := s.db.Exec(`UPDATE movies SET created_at='2026-01-01'`); err != nil {
		t.Fatal(err)
	}
	first := load()
	if first.Items[0].ID != "a" {
		t.Fatal(first)
	}
	if _, err := s.db.Exec(`UPDATE movies SET user_rating=4`); err != nil {
		t.Fatal(err)
	}
	if load().OrderRevision != first.OrderRevision {
		t.Fatal("rating changed list order revision")
	}
	if _, err := s.db.Exec(`UPDATE movies SET added_at='2026-12-13' WHERE id='b'`); err != nil {
		t.Fatal(err)
	}
	next := load()
	if next.OrderRevision <= first.OrderRevision || next.Items[0].ID != "b" {
		t.Fatal(next)
	}
	if _, err := s.db.Exec(`UPDATE movies SET trashed_at='2026-12-13' WHERE id='b'`); err != nil {
		t.Fatal(err)
	}
	if load().OrderRevision <= next.OrderRevision {
		t.Fatal("trash did not invalidate pagination")
	}
}
