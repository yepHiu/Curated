package storage

import (
	"context"
	"testing"
)

func TestChatArchiveClearPreservesActionReceiptsAndMCPSnapshots(t *testing.T) {
	s := newMigratedTestStore(t)
	ctx := context.Background()
	session, err := s.CreateAIChatSession(ctx, "archived")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.AppendAIChatMessage(ctx, session.ID, "user", "note", "", ""); err != nil {
		t.Fatal(err)
	}
	if err = s.SaveAIContextCheckpoint(ctx, session.ID, 1, "summary"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{session.ID, "act_1"} {
		if _, err := s.db.ExecContext(ctx, `INSERT INTO ai_apply_receipts VALUES (?,?,?,?,?,?)`, id, id, "tool", "hash", "{}", "2026-12-18"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO mcp_snapshot_batches (id,created_at,updated_at) VALUES ('batch','now','now')`); err != nil {
		t.Fatal(err)
	}
	if n, err := s.ClearChatArchive(ctx); err != nil || n != 1 {
		t.Fatalf("cleared=%d err=%v", n, err)
	}
	for query, want := range map[string]int{
		`SELECT count(*) FROM ai_chat_messages`:                           0,
		`SELECT count(*) FROM ai_context_checkpoints`:                     0,
		`SELECT count(*) FROM ai_apply_receipts`:                          1,
		`SELECT count(*) FROM ai_apply_receipts WHERE session_id='act_1'`: 1,
		`SELECT count(*) FROM mcp_snapshot_batches WHERE id='batch'`:      1,
	} {
		var got int
		if err := s.db.QueryRowContext(ctx, query).Scan(&got); err != nil || got != want {
			t.Errorf("%s: got %d want %d: %v", query, got, want, err)
		}
	}
}
