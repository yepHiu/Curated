package storage

import (
	"context"
	"curated-backend/internal/contracts"
	"errors"
	"fmt"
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
