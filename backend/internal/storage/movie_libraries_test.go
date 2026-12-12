package storage

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"curated-backend/internal/contracts"
)

// Each distinct final schema in the locally tagged history, plus the development
// baseline immediately before logical libraries. These fixtures are synthetic.
func TestMovieLibraryHistoricalUpgrades(t *testing.T) {
	for _, version := range []string{"0015", "0016", "0017", "0018", "0019", "0020", "0021", "0022", "0023", "0025", "0036", "0037", "0038", "0045", "0051", "0055", "0056", "0061", "0064", "0065", "0070", "0071", "0072", "0073"} {
		t.Run(version, func(t *testing.T) {
			ctx := context.Background()
			store := legacyStore(t, version)
			execFixture(t, store, `INSERT INTO library_paths(id,path,title) VALUES ('one','/first','Disk A'),('two','/offline','Disk B');
   INSERT INTO movies(id,title,code,studio,summary,added_at,location,resolution,year,is_favorite,user_rating,user_title) VALUES
   ('original','Legacy','FC2-1234567','','','2026-01-01T00:00:00Z','/first/1.mp4','HD',2026,1,4.5,'Edited'),
   ('trashed','Other','TEST-456','','','2026-01-02T00:00:00Z','/offline/movie.mp4','HD',2026,0,NULL,NULL);
   UPDATE movies SET trashed_at='2026-01-03' WHERE id='trashed';
   INSERT INTO library_movie_comments(movie_id,body,updated_at) VALUES ('original','User note','2026');
   INSERT INTO playback_progress(movie_id,position_sec,duration_sec,updated_at) VALUES ('original',42.75,100,'2026');
   INSERT INTO curated_frames(id,movie_id,title,code,actors_json,position_sec,captured_at,tags_json,image_blob) VALUES('f','original','Still','FC2-1234567','[]',10,'2026','[]',X'00FF01');`)
			selected := "original:primary"
			if version >= "0064" {
				selected = "from-second-drive"
				execFixture(t, store, `INSERT INTO movie_files(id,movie_id,location,part_index) VALUES ('from-second-drive','original','/offline/CD2.mp4',2);
    UPDATE playback_progress SET file_id='from-second-drive'; UPDATE curated_frames SET file_id='from-second-drive';
    INSERT INTO movie_file_progress(file_id,position_sec,duration_sec,updated_at) VALUES ('from-second-drive',42.75,100,'2026')`)
			}
			if version >= "0072" {
				execFixture(t, store, `INSERT INTO movie_user_covers(movie_id,source_kind,frame_ids_json,crop_json,full_mime,full_blob,wall_mime,wall_blob,created_at,updated_at) VALUES ('original','single_frame','["f"]','{}','image/png',X'00FF01','image/png',X'FA','2026','2026')`)
			}
			if err := store.MigrateForStartup(ctx); err != nil {
				t.Fatal(err)
			}
			if err := store.MigrateForStartup(ctx); err != nil {
				t.Fatal(err)
			}
			assertMembership(t, store, 2, 2)
			var preserved bool
			if err := store.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM library_movie_comments c JOIN curated_frames f ON f.movie_id=c.movie_id WHERE f.id='f' AND f.file_id=? AND f.image_blob=X'00FF01' AND c.body='User note') AND EXISTS(SELECT 1 FROM movies WHERE id='trashed' AND trashed_at='2026-01-03')`, selected).Scan(&preserved); err != nil || !preserved {
				t.Fatalf("lost history: %v", err)
			}
			if version >= "0072" {
				var count int
				if err := store.db.QueryRow(`SELECT count(*) FROM movie_user_covers WHERE movie_id='original' AND full_blob=X'00FF01' AND wall_blob=X'FA'`).Scan(&count); err != nil || count != 1 {
					t.Fatalf("cover missing: %v", err)
				}
			}
			d, err := store.GetMovieDetail(ctx, "original")
			if err != nil || d.LibraryID != contracts.LegacyMovieLibraryID || !d.IsFavorite || d.UserRating == nil || *d.UserRating != 4.5 || d.Title != "Edited" {
				t.Fatalf("lost preferences: %#v %v", d, err)
			}
			progress, err := store.GetPlaybackProgress(contracts.WithMovieFileSelection(ctx, selected), "original")
			if err != nil || progress == nil || progress.PositionSec != 42.75 {
				t.Fatalf("resume: %#v %v", progress, err)
			}
		})
	}
}

func assertMembership(t *testing.T, store *SQLiteStore, roots, movies int) {
	t.Helper()
	for table, want := range map[string]int{"movie_library_items": movies, "movie_library_roots": roots} {
		var count int
		if err := store.db.QueryRow(`SELECT count(*) FROM ` + table + ` WHERE library_id='legacy-movies'`).Scan(&count); err != nil || count != want {
			t.Fatalf("%s = %d, want %d (%v)", table, count, want, err)
		}
	}
}

func TestMovieLibraryLegacyWriters(t *testing.T) {
	store, root := multipartStore(t)
	ctx := context.Background()
	assertMembership(t, store, 0, 0)
	for i := 1; i <= 2; i++ {
		dir := filepath.Join(root, fmt.Sprint(i))
		if _, err := store.AddLibraryPath(ctx, dir, "Media"); err != nil {
			t.Fatal(err)
		}
		name := fmt.Sprintf("ABC-123-CD%d.mp4", i)
		addMultipartFile(t, store, dir, name, "ABC-123")
		if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != name {
			t.Fatal("media changed", err)
		}
	}
	assertMembership(t, store, 2, 1)
	roots, err := store.ListLibraryPaths(ctx)
	if err != nil || len(roots) != 2 || roots[0].LibraryID != contracts.LegacyMovieLibraryID || roots[1].LibraryID != roots[0].LibraryID {
		t.Fatalf("root owners: %+v %v", roots, err)
	}
	page, err := store.ListMovies(ctx, contracts.ListMoviesRequest{})
	if err != nil || len(page.Items) != 1 || page.Items[0].LibraryID != roots[0].LibraryID {
		t.Fatalf("movie owners: %+v %v", page, err)
	}
	if _, err := store.db.Exec(`DELETE FROM movie_libraries`); err == nil {
		t.Fatal("allowed deleting a non-empty library")
	}
	execFixture(t, store, `DELETE FROM movies; DELETE FROM library_paths`)
	assertMembership(t, store, 0, 0)
}

func TestOwnershipRejectsChangesToExistingRows(t *testing.T) {
	ctx := context.Background()
	store := legacyStore(t, "0073")
	execFixture(t, store, `INSERT INTO library_paths(id,path,title) VALUES('p','/offline','Keep')`)
	sqlBytes, err := migrationFiles.ReadFile("migrations/" + ownershipMigration)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrateMovieOwnership(ctx, tx, string(sqlBytes)+`UPDATE library_paths SET title='Changed'`); err == nil {
		t.Fatal("silent legacy mutation accepted")
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	var title string
	if err := store.db.QueryRow(`SELECT title FROM library_paths`).Scan(&title); err != nil || title != "Keep" {
		t.Fatalf("title=%s err=%v", title, err)
	}
}
