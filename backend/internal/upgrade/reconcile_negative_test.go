package upgrade

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	_ "github.com/glebarez/go-sqlite"
)

func buildSyntheticDB(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(ON)")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	stmts := []string{
		`CREATE TABLE movies (id TEXT PRIMARY KEY, user_rating REAL)`,
		`CREATE TABLE movie_files (id TEXT PRIMARY KEY, movie_id TEXT NOT NULL REFERENCES movies(id), location TEXT NOT NULL)`,
		`CREATE TABLE movie_file_progress (file_id TEXT PRIMARY KEY REFERENCES movie_files(id), position_sec REAL NOT NULL)`,
		`CREATE TABLE movie_user_covers (movie_id TEXT PRIMARY KEY REFERENCES movies(id), image_blob BLOB NOT NULL)`,
		`INSERT INTO movies VALUES ('m1', 4.5), ('m2', 3.0)`,
		`INSERT INTO movie_files VALUES ('f1', 'm1', '/a/1.mp4'), ('f2', 'm1', '/a/2.mp4'), ('f3', 'm2', '/b/1.mp4')`,
		`INSERT INTO movie_file_progress VALUES ('f1', 100.0), ('f3', 250.0)`,
		`INSERT INTO movie_user_covers VALUES ('m1', X'89504E470D0A1A0A010203')`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}

func execSQL(t *testing.T, path string, disableFK bool, query string) {
	t.Helper()
	fk := "ON"
	if disableFK {
		fk = "OFF"
	}
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys("+fk+")")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(query); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func TestReconcile_CatchesAllFiveDeliberateCorruptions(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name      string
		disableFK bool
		mutate    string
		wantKind  string
	}{
		{
			name:     "swapped progress between two movies (same row count)",
			mutate:   `UPDATE movie_file_progress SET position_sec = CASE WHEN file_id='f1' THEN 250.0 ELSE 100.0 END`,
			wantKind: "value_mismatch",
		},
		{
			name:     "corrupted user cover BLOB byte",
			mutate:   `UPDATE movie_user_covers SET image_blob = X'89504E470D0A1A0A0102FF' WHERE movie_id='m1'`,
			wantKind: "value_mismatch",
		},
		{
			name:     "dropped user cover row",
			mutate:   `DELETE FROM movie_user_covers WHERE movie_id='m1'`,
			wantKind: "row_count",
		},
		{
			name:     "altered user_rating",
			mutate:   `UPDATE movies SET user_rating = 1.0 WHERE id='m1'`,
			wantKind: "value_mismatch",
		},
		{
			name:     "dropped movie_files part",
			mutate:   `DELETE FROM movie_files WHERE id='f2'`,
			wantKind: "row_count",
		},
		{
			name:      "orphan foreign key violation",
			disableFK: true,
			mutate:    `INSERT INTO movie_file_progress VALUES ('missing-file', 10.0)`,
			wantKind:  "foreign_key",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			beforePath := filepath.Join(dir, "before.db")
			afterPath := filepath.Join(dir, "after.db")
			buildSyntheticDB(t, beforePath)
			buildSyntheticDB(t, afterPath)
			execSQL(t, afterPath, tc.disableFK, tc.mutate)

			before, err := CaptureManifest(ctx, beforePath, nil)
			if err != nil {
				t.Fatal(err)
			}
			after, err := CaptureManifest(ctx, afterPath, nil)
			if err != nil {
				t.Fatal(err)
			}
			report := Reconcile(before, after, ReconcileRules{AllowAnyAddedTable: true, AllowAnyAddedColumn: true})
			if report.OK {
				t.Fatalf("expected reconciler to reject %s, but got OK=true", tc.name)
			}
			found := false
			for _, d := range report.Differences {
				if d.Kind == tc.wantKind {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("expected difference kind %q, got %+v", tc.wantKind, report.Differences)
			}
		})
	}
}
