package portable

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

// TestPortableRoundTrip transfers two parts on separate volumes, an external poster and playback progress.
func TestPortableRoundTrip(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db := filepath.Join(root, "source.db")
	base := filepath.Join(root, "target.db")
	cache := t.TempDir()
	a := t.TempDir()
	b := t.TempDir()
	dest := t.TempDir()
	mount := t.TempDir()
	cfg := config.Default()
	cfg.CacheDir = cache
	open := func(path string) *storage.SQLiteStore {
		s, e := storage.NewSQLiteStore(path)
		if e != nil {
			t.Fatal(e)
		}
		if e = s.Migrate(ctx); e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { s.Close() })
		return s
	}
	source := open(db)
	host := open(base)
	if err := host.SetAppPIN(ctx, "123456"); err != nil {
		t.Fatal(err)
	}
	raw := func(path string) *sql.DB {
		s, e := sql.Open("sqlite", path)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { s.Close() })
		return s
	}
	src := raw(db)
	exec := func(query string, args ...any) {
		if _, e := src.Exec(query, args...); e != nil {
			t.Fatal(e)
		}
	}
	write := func(path, value string) {
		if e := os.WriteFile(path, []byte(value), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write(filepath.Join(a, "part1.mp4"), "first part")
	write(filepath.Join(b, "part2.mp4"), "second part")
	write(filepath.Join(cache, "cover.jpg"), "portable cover")
	write(filepath.Join(mount, "part1.mp4"), "wrong part")
	exec("INSERT INTO library_paths (id,path,title) VALUES ('a',?,'A'),('b',?,'B')", a, b)
	exec("INSERT INTO movies (id,title,code,studio,summary,is_favorite,added_at,location,resolution,year) VALUES ('m','Portable','T-1','','',1,'2026',?,'HD',2026)", filepath.Join(a, "part1.mp4"))
	exec("INSERT INTO movie_files (id,movie_id,location,part_index) VALUES ('part2','m',?,2)", filepath.Join(b, "part2.mp4"))
	exec("INSERT INTO movie_file_progress VALUES ('part2',135,300,'today')")
	exec("INSERT INTO media_assets (id,movie_id,type,local_path) VALUES ('poster','m','cover',?)", filepath.Join(cache, "cover.jpg"))
	exec("INSERT INTO wishlist_tokens(id,name,hash,created_at) VALUES ('private','private','private','today')")
	subBody := "1\n00:00:00,000 --> 00:00:01,000\nExample\n"
	for _, path := range []string{a, mount} {
		if e := os.Mkdir(filepath.Join(path, "sub"), 0700); e != nil {
			t.Fatal(e)
		}
		write(filepath.Join(path, "sub", "example.srt"), subBody)
	}
	rev, e := fileRevision(a, "part1.mp4")
	if e != nil {
		t.Fatal(e)
	}
	sub := storage.SubtitleRecord{RequestID: "example-request", SourcePath: filepath.Join(a, "part1.mp4"), Revision: rev, Job: contracts.SubtitleJob{ID: "example-job", MovieID: "m", FileID: "m:primary", State: "completed", Assets: []contracts.SubtitleAsset{{Name: "example.srt", Size: int64(len(subBody)), Hash: fmt.Sprintf("%x", sha256.Sum256([]byte(subBody)))}}}}
	if e = source.SaveSubtitleRecord(ctx, sub); e != nil {
		t.Fatal(e)
	}
	s, e := Export(ctx, source, cfg, dest)
	if e != nil {
		t.Fatal(e)
	}
	m, e := Inspect(dest)
	if e != nil || m.ID != s.ID || s.Movies != 1 || s.Parts != 2 {
		t.Fatalf("inspect: %+v %v", s, e)
	}
	bind := Bindings{"library_paths/a": mount, "library_paths/b": ""}
	if _, e = Prepare(ctx, base, m, bind); e == nil {
		t.Fatal("accepted wrong media")
	}
	write(filepath.Join(mount, "part1.mp4"), "first part")
	stamp := time.Unix(1670000000, 0)
	if e = os.Chtimes(filepath.Join(mount, "part1.mp4"), stamp, stamp); e != nil {
		t.Fatal(e)
	}
	write(filepath.Join(mount, "sub", "example.srt"), "wrong")
	report, e := Check(ctx, m, bind)
	if e != nil || report.Conflicts != 1 {
		t.Fatal("subtitle conflict", report, e)
	}
	write(filepath.Join(mount, "sub", "example.srt"), subBody)
	blob := filepath.Join(m.Package, "assets", m.Assets[len(m.Assets)-1].Hash)
	write(blob, "damaged poster")
	if _, e = Prepare(ctx, base, m, bind); e == nil {
		t.Fatal("accepted corrupt poster")
	}
	write(blob, "portable cover")
	id, e := Prepare(ctx, base, m, bind)
	if e != nil {
		t.Fatal(e)
	}
	again, e := Prepare(ctx, base, m, bind)
	if e != nil || again != id {
		t.Fatal("preparation retry", again, id, e)
	}
	st, e := Schedule(base, "activate", id)
	if e != nil {
		t.Fatal(e)
	}
	hostSettings := filepath.Join(root, "settings.cfg")
	write(hostSettings, `{"autoLibraryWatch":true,"backupDirectory":"target-backups"}`)
	write(filepath.Join(mount, "part1.mp4"), "wrong again")
	switchErr := PrepareSwitch(ctx, base, hostSettings, st)
	if switchErr == nil {
		t.Fatal("accepted disk swapped after preparation")
	}
	if e = Finish(base, st, switchErr); e != nil {
		t.Fatal(e)
	}
	st, e = Status(base)
	if e != nil || st.Active != Original || st.Pending != "" || st.Failure == "" {
		t.Fatal(st, e)
	}
	write(filepath.Join(mount, "part1.mp4"), "first part")
	if e = os.Chtimes(filepath.Join(mount, "part1.mp4"), stamp, stamp); e != nil {
		t.Fatal(e)
	}
	st, e = Schedule(base, "activate", id)
	if e != nil {
		t.Fatal(e)
	}
	if e = PrepareSwitch(ctx, base, hostSettings, st); e != nil {
		t.Fatal(e)
	}
	if e = Finish(base, st, nil); e != nil {
		t.Fatal(e)
	}
	actual, e := Status(base)
	if e != nil || actual.Active != id || actual.Previous != Original {
		t.Fatal(actual, e)
	}
	path, _ := Paths(base, hostSettings, id)
	target := open(path)
	targetSQL := raw(path)
	if ok, err := target.VerifyAppPIN(ctx, "123456"); err != nil || !ok {
		t.Fatal("target access policy was lost", err)
	}
	imported, e := target.SubtitleRecord(ctx, "example-job")
	newRev, revErr := fileRevision(mount, "part1.mp4")
	if e != nil || revErr != nil || imported.Revision != newRev || imported.Revision == sub.Revision {
		t.Fatal("subtitle revision", imported.Revision, newRev, e, revErr)
	}
	var seconds, favs, tokens int
	var poster, part string
	if e = targetSQL.QueryRow("SELECT position_sec,is_favorite,local_path,(SELECT count(*) FROM wishlist_tokens) FROM movie_file_progress,movies,media_assets").Scan(&seconds, &favs, &poster, &tokens); e != nil || seconds != 135 || favs != 1 || tokens != 0 {
		t.Fatal(e, seconds, favs, tokens)
	}
	data, e := os.ReadFile(poster)
	if e != nil || string(data) != "portable cover" {
		t.Fatal(e, poster)
	}
	if _, e = targetSQL.Exec("UPDATE movie_file_progress SET position_sec=150"); e != nil {
		t.Fatal(e)
	}
	if e = Reconnect(ctx, base, id, target, Bindings{"library_paths/b": b}); e != nil {
		t.Fatal(e)
	}
	realB, _ := filepath.EvalSymlinks(b)
	if e = targetSQL.QueryRow("SELECT location,position_sec FROM movie_files JOIN movie_file_progress ON file_id=id WHERE id='part2'").Scan(&part, &seconds); e != nil || part != filepath.Join(realB, "part2.mp4") || seconds != 150 {
		t.Fatal(e, part, seconds)
	}
	st, e = Schedule(base, "rollback", "")
	if e != nil {
		t.Fatal(e)
	}
	if e = PrepareSwitch(ctx, base, hostSettings, st); e != nil {
		t.Fatal(e)
	}
	if e = Finish(base, st, nil); e != nil {
		t.Fatal(e)
	}
	st, e = Status(base)
	if e != nil || st.Active != Original || st.Previous != id {
		t.Fatal(e, st)
	}
	if e = src.QueryRow("SELECT count(*) FROM wishlist_tokens").Scan(&tokens); e != nil || tokens != 1 {
		t.Fatal("source changed", e, tokens)
	}
}

// Windows drive letters and UNC paths are parsed independently of the importing host.
func TestBindWindowsPaths(t *testing.T) {
	for _, source := range []string{"D:\\Media", "\\\\archive\\collection"} {
		root := storage.PortablePath{Table: "library_paths", Row: 1, Path: source, ID: "r"}
		file := storage.PortablePath{Table: "movie_files", Row: 2, Path: source + "\\Films\\Part 2.mp4", ID: "f"}
		refs := []storage.PortablePath{root, file}
		roots := collectRoots(refs)
		dir := t.TempDir()
		b := Bindings{roots[0].Key: dir}
		m := Manifest{Summary: Summary{Roots: roots}, Assets: []Asset{{Ref: file, Root: roots[0].Key, Relative: "Films/Part 2.mp4"}}}
		paths, e := targetPaths(refs, m, b, t.TempDir())
		if e != nil || paths[1] != filepath.Join(dir, "Films", "Part 2.mp4") {
			t.Fatal(paths, e)
		}
		m.Assets[0].Relative = "Films/other.mp4"
		if _, e = targetPaths(refs, m, b, dir); e == nil {
			t.Fatal("accepted path unrelated to stored file")
		}
	}
}
