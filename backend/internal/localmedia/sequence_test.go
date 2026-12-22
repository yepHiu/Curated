package localmedia

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

func TestLocalSequence(t *testing.T) {
	ctx := context.Background()
	db, err := storage.NewSQLiteStore(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	s := New(nil, db)
	root, other := t.TempDir(), t.TempDir()
	id, err := s.Save(ctx, "", contracts.LocalLibraryInput{Name: "Films", Roots: []string{root, other}, Profile: "filename"})
	if err != nil {
		t.Fatal(err)
	}
	libs, err := db.LocalLibraries(ctx)
	if err != nil {
		t.Fatal(err)
	}
	put := func(dir, name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name+".mp4"), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"A_%.CD10", "A_% - Part 2", "A_%.S02E01", "A_%.S01E10 - Finale", "A_% - S00E03", "A_%.S01E2", "A_% 2020", "A_%.CD0", "ABC.CD3"} {
		put(root, name)
	}
	put(other, "A_%.CD4")
	child := filepath.Join(root, "A_%")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	put(child, "A_%.CD5")
	if err = s.scan(libs[0]); err != nil {
		t.Fatal(err)
	}
	get := func(q string) []contracts.LocalSequenceItem {
		t.Helper()
		items, n, err := db.LocalMovies(ctx, id, q, 10, 0)
		if err != nil || n != 1 {
			t.Fatal(items, err)
		}
		seq, err := s.Sequence(ctx, id, items[0].ID)
		if err != nil {
			t.Fatal(err)
		}
		return seq
	}
	if seq := get("CD10"); len(seq) != 2 || seq[0].PartIndex != 2 || seq[1].PartIndex != 10 {
		t.Fatal(seq)
	}
	if seq := get("Finale"); len(seq) != 4 || seq[0].Season != 0 || seq[1].Episode != 2 || seq[2].Episode != 10 || seq[3].Season != 2 {
		t.Fatal(seq)
	}
	for _, q := range []string{"2020", "CD0", "CD4", "CD5"} {
		if seq := get(q); len(seq) != 0 {
			t.Fatal(seq)
		}
	}
	put(root, "A_%.CD2")
	if err = s.scan(libs[0]); err != nil {
		t.Fatal(err)
	}
	if seq := get("CD10"); len(seq) != 0 {
		t.Fatal("ambiguous parts grouped", seq)
	}
}

func TestLocalSeriesFolders(t *testing.T) {
	ctx, s, lib := localFixture(t, t.TempDir(), t.TempDir())
	put := func(root int, name string) {
		t.Helper()
		p := filepath.Join(lib.Roots[root], name+".webm")
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{"A/Season 01/Trip.S01E02", "A/Season 01/Trip.S01E01", "A/Season 02/Trip.S02E01", "A/Season 02/Trip.S01E05", "B/Season 02/Trip.S02E01", "A/Season 02/Else.S02E03"} {
		put(0, file)
	}
	put(1, "A/Season 01/Trip.S01E01")
	if err := s.scan(lib); err != nil {
		t.Fatal(err)
	}
	rows, n, err := s.Series(ctx, lib.ID, "TRIP", "", 10, 0)
	if err != nil || n != 3 {
		t.Fatal(rows, n, err)
	}
	var id string
	for _, row := range rows {
		if row.Total == 3 && row.Seasons == 2 {
			id = row.ID
		}
	}
	seq, err := s.Sequence(ctx, lib.ID, id)
	if err != nil || len(seq) != 3 || seq[1].Episode != 2 || seq[2].Season != 2 {
		t.Fatal(seq, err)
	}
	for i, pos := range []float64{50, 12} {
		dur := float64(50)
		if _, err = s.store.EditLocalMovie(ctx, lib.ID, seq[i].ID, contracts.LocalMoviePatch{Duration: &dur, Position: &pos}); err != nil {
			t.Fatal(err)
		}
	}
	rows, n, err = s.Series(ctx, "", "", "", 10, 0)
	if err != nil || n != 4 {
		t.Fatal(rows, err)
	}
	for _, row := range rows {
		if row.ID == id && (row.Completed != 1 || row.ResumeID != seq[1].ID) {
			t.Fatal(row)
		}
	}
	put(0, "A/S01/Trip.S01E02")
	if err = s.scan(lib); err != nil {
		t.Fatal(err)
	}
	if seq, err = s.Sequence(ctx, lib.ID, id); err != nil || len(seq) != 0 {
		t.Fatal(seq, err)
	}
}
