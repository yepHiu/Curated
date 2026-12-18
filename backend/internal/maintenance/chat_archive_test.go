package maintenance

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"curated-backend/internal/backup"
	"curated-backend/internal/processlock"
	"curated-backend/internal/storage"
)

func TestOfflineChatArchive(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	opts := Options{Action: ActionChatExport, DatabasePath: filepath.Join(root, "library.db"), ChatPath: filepath.Join(root, "chat.jsonl"), BackupPath: filepath.Join(root, "prior.curated-backup"), AppVersion: "test", AppChannel: "dev"}
	store, err := storage.NewSQLiteStore(opts.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	session, err := store.CreateAIChatSession(ctx, "旧对话")
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"user", "tool", "assistant"} {
		if _, err = store.AppendAIChatMessage(ctx, session.ID, role, role+"\n测试", "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	lock, err := processlock.Acquire(opts.DatabasePath + ".runtime.lock")
	if err != nil {
		t.Fatal(err)
	}
	if err = Run(ctx, opts, &out); err == nil {
		t.Fatal("export ignored runtime lock")
	}
	if err = lock.Release(); err != nil {
		t.Fatal(err)
	}
	if err = Run(ctx, opts, &out); err != nil {
		t.Fatal(err)
	}
	if err = Run(ctx, opts, &out); err == nil {
		t.Fatal("overwrote transcript")
	}
	data, err := os.ReadFile(opts.ChatPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	if len(lines) != 2 || bytes.Contains(out.Bytes(), []byte("旧对话")) {
		t.Fatal("unexpected transcript or printed content")
	}
	for i, role := range []string{"user", "assistant"} {
		var item struct{ Role, Content, Title string }
		if err := json.Unmarshal(lines[i], &item); err != nil || item.Role != role || item.Title != "旧对话" || item.Content != role+"\n测试" {
			t.Fatalf("bad record %+v %v", item, err)
		}
	}
	opts.Action = ActionChatClear
	if err = Run(ctx, opts, &out); err == nil {
		t.Fatal("missing confirmation accepted")
	}
	opts.ConfirmChatClear = true
	blocked := opts
	blocked.BackupPath = opts.ChatPath
	if err = Run(ctx, blocked, &out); err == nil {
		t.Fatal("backup collision accepted")
	}
	out.Reset()
	if err = Run(ctx, opts, &out); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out.Bytes(), []byte(`"clearedSessions": 1`)) {
		t.Fatalf("wrong clear count: %s", out.String())
	}
	if verification, err := backup.Verify(ctx, opts.BackupPath); err != nil || !verification.Valid {
		t.Fatalf("backup invalid %v", err)
	}
	store, err = storage.NewSQLiteStore(opts.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if list, err := store.ListAIChatSessions(ctx, 20); err != nil || len(list) != 0 {
		t.Fatal("sessions remained", err)
	}
}
