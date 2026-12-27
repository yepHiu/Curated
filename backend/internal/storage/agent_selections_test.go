package storage

import (
	"context"
	"curated-backend/internal/contracts"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSelectionLifecycle(t *testing.T) {
	ctx := context.Background()
	s := newMigratedTestStore(t)
	now := time.Unix(1800000000, 0)
	for i := 1; i <= 100; i++ {
		if _, err := s.db.Exec("INSERT INTO actors(id,name) VALUES(?,?)", i, fmt.Sprint("A", i)); err != nil {
			t.Fatal(err)
		}
	}
	req := contracts.SelectionRequest{Kind: "actor", RequestID: strings.Repeat("r", 32), RevokeKey: strings.Repeat("s", 32)}
	create := func() (contracts.SelectionHeader, error) { return s.CreateSelection(ctx, req, now) }
	for _, ids := range [][]string{nil, {"1", "1"}, {"2", "0"}, {"01"}, {" 1"}, make([]string, 101)} {
		req.IDs = ids
		if _, e := create(); !errors.Is(e, contracts.ErrSelectionInput) {
			t.Fatalf("bad input: %v", e)
		}
	}
	req.IDs = nil
	for i := 100; i >= 1; i-- {
		req.IDs = append(req.IDs, fmt.Sprint(i))
	}
	h, e := create()
	if e != nil {
		t.Fatal(e)
	}
	if retry, e := create(); e != nil || h != retry {
		t.Fatal("retry", retry, e)
	}
	req.IDs = req.IDs[:2]
	if _, e := create(); !errors.Is(e, contracts.ErrSelectionInput) {
		t.Fatal("changed payload", e)
	}
	allow := func(k string) bool { return k == "actor" }
	if _, e = s.ResolveSelection(ctx, h.Code, 0, 20, now, func(string) bool { return false }); e != contracts.ErrSelectionDisabled {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("DELETE FROM actors WHERE id=80; INSERT INTO actors(id,name) VALUES(80,'other')"); e != nil {
		t.Fatal(e)
	}
	page, e := s.ResolveSelection(ctx, h.Code, 20, 20, now.Add(24*time.Hour-time.Second), allow)
	if e != nil || len(page.Items) != 20 || page.Items[0].Index != 21 || page.Items[0].Status != "missing" || page.Items[1].Target["actorId"] != "79" || *page.NextOffset != 40 {
		t.Fatal(page, e)
	}
	expired := now.Add(24 * time.Hour)
	if _, e = s.ResolveSelection(ctx, h.Code, 0, 20, expired, allow); e != contracts.ErrSelectionUnavailable {
		t.Fatal(e)
	}
	if e = s.CleanSelections(ctx, expired); e != nil {
		t.Fatal(e)
	}
	var n int
	if e = s.db.QueryRow("SELECT COUNT(*) FROM agent_selection_items").Scan(&n); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	req.RequestID += "2"
	tries := 0
	second, e := s.createSelection(ctx, req, expired, func(prefix string) string {
		tries++
		if tries == 1 {
			return h.Code
		}
		return selectionCode(prefix)
	})
	if e != nil || tries != 2 || second.Code == h.Code {
		t.Fatal(second, e)
	}
	if e = s.RevokeSelection(ctx, second.Code, "wrong"); e != contracts.ErrSelectionUnavailable {
		t.Fatal(e)
	}
	for range 2 {
		if e = s.RevokeSelection(ctx, second.Code, req.RevokeKey); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = s.ResolveSelection(ctx, second.Code, 0, 20, expired, allow); e != contracts.ErrSelectionUnavailable {
		t.Fatal(e)
	}
}

func TestSelectionRestartTrashAndMerge(t *testing.T) {
	ctx := context.Background()
	db := filepath.Join(t.TempDir(), "selection.db")
	open := func() *SQLiteStore {
		s, err := NewSQLiteStore(db)
		if err != nil {
			t.Fatal(err)
		}
		if err = s.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	src := seedActorMergeActor(t, s, "Source", actorMergeFields(nil))
	dst := seedActorMergeActor(t, s, "Target", actorMergeFields(nil))
	seedActorMergeMovie(t, s, "film", src, dst)
	now := time.Now()
	create := func(kind string, ids ...string) string {
		h, e := s.CreateSelection(ctx, contracts.SelectionRequest{Kind: kind, IDs: ids, RequestID: strings.Repeat(kind, 6), RevokeKey: strings.Repeat("k", 32)}, now)
		if e != nil {
			t.Fatal(e)
		}
		return h.Code
	}
	actors := create("actor", fmt.Sprint(src), fmt.Sprint(dst))
	movies := create("movie", "film")
	scope, e := s.SelectionScope(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	s = open()
	defer s.Close()
	if got, e := s.SelectionScope(ctx); e != nil || got != scope {
		t.Fatal(got, e)
	}
	resolve := func(code string) []contracts.SelectionItem {
		page, e := s.ResolveSelection(ctx, code, 0, 20, now, func(string) bool { return true })
		if e != nil {
			t.Fatal(e)
		}
		return page.Items
	}
	if e = s.TrashMovie(ctx, "film"); e != nil {
		t.Fatal(e)
	}
	if item := resolve(movies)[0]; item.Status != "trashed" || item.Target != nil {
		t.Fatal(item)
	}
	if e = s.RestoreMovie(ctx, "film"); e != nil {
		t.Fatal(e)
	}
	if item := resolve(movies)[0]; item.Target["movieId"] != "film" {
		t.Fatal(item)
	}
	preview, e := s.PreviewActorMerge(ctx, contracts.ActorMergePreviewRequest{SourceName: "Source", TargetName: "Target"})
	if e != nil {
		t.Fatal(e)
	}
	_, e = s.ApplyActorMerge(ctx, contracts.ApplyActorMergeRequest{SourceName: "Source", TargetName: "Target", PreviewToken: preview.PreviewToken, Confirm: true}, now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("UPDATE actors SET name='Renamed' WHERE id=?", dst); e != nil {
		t.Fatal(e)
	}
	items := resolve(actors)
	if items[0].Status != "merged" || items[0].Target != nil || items[1].Index != 2 || items[1].Target["actorId"] != fmt.Sprint(dst) || items[1].Label != "Renamed" {
		t.Fatal(items)
	}
}

func TestPortableSnapshotDropsSelectionAccess(t *testing.T) {
	ctx := context.Background()
	s := newMigratedTestStore(t)
	scope, err := s.SelectionScope(ctx)
	if err != nil {
		t.Fatal(err)
	}
	id := seedActorMergeActor(t, s, "Demo", actorMergeFields(nil))
	h, err := s.CreateSelection(ctx, contracts.SelectionRequest{Kind: "actor", IDs: []string{fmt.Sprint(id)}, RequestID: strings.Repeat("r", 32), RevokeKey: strings.Repeat("k", 32)}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err = s.PreparePortableSnapshot(ctx); err != nil {
		t.Fatal(err)
	}
	if other, err := s.SelectionScope(ctx); err != nil || other == scope {
		t.Fatal(other, err)
	}
	if _, err = s.ResolveSelection(ctx, h.Code, 0, 20, time.Now(), func(string) bool { return true }); err != contracts.ErrSelectionUnavailable {
		t.Fatal(err)
	}
	if _, err = s.GetActorProfileByID(ctx, fmt.Sprint(id)); err != nil {
		t.Fatal(err)
	}
}

func TestSelectionWishlistKeepsIdentityAfterImport(t *testing.T) {
	s := newMigratedTestStore(t)
	ctx := context.Background()
	now := time.Now()
	id, _, err := s.AddWishlist(ctx, "TEST-123", "")
	if err != nil {
		t.Fatal(err)
	}
	h, err := s.CreateSelection(ctx, contracts.SelectionRequest{Kind: "wishlist", IDs: []string{id}, RequestID: strings.Repeat("r", 32), RevokeKey: strings.Repeat("k", 32)}, now)
	if err != nil {
		t.Fatal(err)
	}
	movie, err := s.PersistScanMovie(ctx, contracts.ScanFileResultDTO{Number: "TEST-123", Path: filepath.Join(t.TempDir(), "TEST-123.mp4")})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ReconcileWishlist(ctx); err != nil {
		t.Fatal(err)
	}
	read := func() contracts.SelectionItem {
		p, e := s.ResolveSelection(ctx, h.Code, 0, 20, now, func(string) bool { return true })
		if e != nil || len(p.Items) != 1 {
			t.Fatal(p, e)
		}
		return p.Items[0]
	}
	if item := read(); item.Caption != "in_library" || item.Target["itemId"] != id || item.Target["movieId"] != "" {
		t.Fatal(movie.MovieID, item)
	}
	if err = s.DeleteWishlist(ctx, id); err != nil {
		t.Fatal(err)
	}
	if item := read(); item.Status != "missing" || item.Target != nil {
		t.Fatal(item)
	}
}
