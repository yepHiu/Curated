package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/llm"
	"curated-backend/internal/storage"
)

func TestBookOrganizationDurableReview(t *testing.T) {
	for _, kind := range []string{"comic", "photo"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			path := filepath.Join(t.TempDir(), "tasks.db")
			store, err := storage.NewSQLiteStore(path)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = store.Close() }()
			if err = store.Migrate(ctx); err != nil {
				t.Fatal(err)
			}
			a := &App{store: store, cfg: enabledAITestConfig(), comicLibraryEnabled: true, photoLibraryEnabled: true}
			ids := []string{}
			for _, name := range []string{"夏の記録", "冬の記録"} {
				var id string
				if kind == "comic" {
					book, e := store.UpsertComicBook(ctx, storage.ComicBookUpsert{Title: name, SourceFileName: name + ".zip", Location: filepath.Join(t.TempDir(), name+".zip"), PageCount: 1})
					id, err = book.ID, e
				} else {
					book, e := store.UpsertPhotoBook(ctx, storage.PhotoBookUpsert{Title: name, SourceFileName: name + ".zip", Location: filepath.Join(t.TempDir(), name+".zip"), PageCount: 1})
					id, err = book.ID, e
				}
				if err != nil {
					t.Fatal(err)
				}
				ids = append(ids, id)
			}
			request := contracts.BookOrganizationRequest{Kind: kind, BookIDs: ids, Locale: "zh-CN", RequestID: "request"}
			if _, err = store.CreateBookOrganization(ctx, "job", request); err != nil {
				t.Fatal(err)
			}
			if id, e := store.CreateBookOrganization(ctx, "duplicate", request); e != nil || id != "job" {
				t.Fatalf("idempotency %s %v", id, e)
			}
			var calls atomic.Int32
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					Messages []llm.ChatMessage
					Tools    []json.RawMessage
				}
				calls.Add(1)
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Messages) < 2 || len(req.Tools) != 0 || req.Messages[0].Role != "system" || req.Messages[0].Content == "" || strings.Contains(req.Messages[0].Content, "curated-opencode-") {
					t.Error("missing model instructions or unexpected tools/environment")
					http.Error(w, "invalid input", 400)
					return
				}
				raw := `{"cleanTitle":"記録","translatedTitle":"记录"}`
				summer := strings.Contains(req.Messages[1].Content, "夏の記録")
				winter := strings.Contains(req.Messages[1].Content, "冬の記録")
				if summer == winter {
					t.Error("incorrect book input")
				}
				if summer && len(req.Messages) == 2 {
					raw = "invalid fixture"
				}
				if summer && len(req.Messages) > 2 {
					if len(req.Messages) != 4 || req.Messages[2].Content != "invalid fixture" || !strings.Contains(req.Messages[3].Content, "failed validation") {
						t.Error("missing correction history")
					}
				} else if len(req.Messages) != 2 {
					t.Error("book inherited earlier history")
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": raw}}}})
			}))
			defer provider.Close()
			fixtureConfig := config.AIProviderConfig{BaseURL: provider.URL, Model: "book-fixture"}
			a.cfg.AIProvider = fixtureConfig
			a.runBookOrganization(ctx, "job")
			job, err := store.GetBookOrganization(ctx, "job")
			if err != nil || job.Status != "completed" || job.Applied != 2 || job.PendingReview != 0 || job.Failed != 0 {
				t.Fatalf("job %+v %v", job, err)
			}
			for _, id := range ids {
				state, _ := a.GetBookMetadataState(ctx, kind, id)
				if state.Title != "记录" {
					t.Fatalf("auto-apply did not write metadata: %+v", state)
				}
			}
			summary, err := store.TaskCenterSummary(ctx)
			if err != nil || summary.Attention != 0 || summary.History != 1 {
				t.Fatalf("summary %+v %v", summary, err)
			}
			keys, _, err := store.TaskCenterKeys(ctx, storage.TaskCenterFilter{Kind: "organize", State: "history"})
			if err != nil || len(keys) != 1 || keys[0] != "book-organize:job" {
				t.Fatalf("keys %v %v", keys, err)
			}
			// Legacy ready proposals remain reviewable across server restart.
			legacyID := "legacy-job"
			if _, err = store.CreateBookOrganization(ctx, legacyID, contracts.BookOrganizationRequest{Kind: kind, BookIDs: ids, Locale: "zh-CN", RequestID: "legacy-req"}); err != nil {
				t.Fatal(err)
			}
			for _, id := range ids {
				state, _ := a.GetBookMetadataState(ctx, kind, id)
				snapshot, _ := json.Marshal(state)
				if _, err = store.SaveBookOrganizationProposal(ctx, legacyID, id, "ready", string(snapshot), contracts.BookMetadata{CleanTitle: "旧記録", TranslatedTitle: "旧记录"}, ""); err != nil {
					t.Fatal(err)
				}
			}
			// Restart with a fresh gateway: none of the original volatile tickets survive.
			if err = store.Close(); err != nil {
				t.Fatal(err)
			}
			store, err = storage.NewSQLiteStore(path)
			if err != nil {
				t.Fatal(err)
			}
			a = &App{store: store, cfg: enabledAITestConfig(), comicLibraryEnabled: true, photoLibraryEnabled: true}
			task, err := store.TaskCenterTask(ctx, "book-organize:"+legacyID)
			if err != nil || task.State != "needs_confirmation" || task.Unit != "books" || task.BookOrganization == nil {
				t.Fatalf("task %+v %v", task, err)
			}
			review := contracts.BookOrganizationReview{BookID: ids[0], Revision: 99, Decision: "apply"}
			if err = a.ReviewBookOrganization(ctx, legacyID, review); !errors.Is(err, storage.ErrAIWriteConflict) {
				t.Fatalf("stale revision: %v", err)
			}
			review.Revision = 1
			if err = a.ReviewBookOrganization(ctx, legacyID, review); err != nil {
				t.Fatal(err)
			}
			applied, _ := store.BookOrganizationItem(ctx, legacyID, ids[0])
			if applied.Status != "applied" {
				t.Fatalf("not atomic: %+v", applied)
			}
			manual := "手动标题"
			patch := func(id string) {
				if kind == "comic" {
					_, err = store.PatchComicBook(ctx, id, contracts.PatchComicBookRequest{Title: &manual})
				} else {
					_, err = store.PatchPhotoBook(ctx, id, contracts.PatchPhotoBookRequest{Title: &manual})
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			patch(ids[0])
			patch(ids[1])
			if err = a.ReviewBookOrganization(ctx, legacyID, review); err != nil {
				t.Fatal(err)
			}
			state, _ := a.GetBookMetadataState(ctx, kind, ids[0])
			if state.Title != manual {
				t.Fatal("replay overwrote later manual edit")
			}
			review.BookID = ids[1]
			if err = a.ReviewBookOrganization(ctx, legacyID, review); err == nil {
				t.Fatal("source conflict accepted")
			}
			conflict, _ := store.BookOrganizationItem(ctx, legacyID, ids[1])
			if conflict.Status != "conflict" {
				t.Fatalf("conflict %+v", conflict)
			}
			if err = store.ControlBookOrganization(ctx, legacyID, "retry"); err != nil {
				t.Fatal(err)
			}
			callsBeforeRetry := calls.Load()
			a.cfg.AIProvider = fixtureConfig
			a.runBookOrganization(ctx, legacyID)
			if calls.Load() <= callsBeforeRetry {
				t.Fatalf("retry did not run for conflict item: before=%d after=%d", callsBeforeRetry, calls.Load())
			}
			state, _ = a.GetBookMetadataState(ctx, kind, ids[0])
			if state.Title != manual {
				t.Fatal("retry overwrote already applied item")
			}
			retried, _ := store.BookOrganizationItem(ctx, legacyID, ids[1])
			if retried.Status != "applied" {
				t.Fatalf("retried conflict item not auto-applied: %+v", retried)
			}
			job, _ = store.GetBookOrganization(ctx, legacyID)
			if job.Status != "completed" || job.Applied != 2 || job.PendingReview != 0 {
				t.Fatalf("final %+v", job)
			}
		})
	}
}

func TestBookOrganizationScopedStartAndEmptyError(t *testing.T) {
	ctx := context.Background()
	store, err := storage.NewSQLiteStore(filepath.Join(t.TempDir(), "scope.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err = store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": `{"cleanTitle":"記録","translatedTitle":"记录"}`}}}})
	}))
	defer provider.Close()
	cfg := enabledAITestConfig()
	cfg.AIProvider = config.AIProviderConfig{BaseURL: provider.URL, Model: "book-fixture"}
	a := &App{store: store, cfg: cfg, comicLibraryEnabled: true}
	if _, err = a.StartBookOrganization(ctx, contracts.BookOrganizationRequest{Kind: "comic", Scope: "unorganized", Locale: "zh-CN", RequestID: "empty"}); err == nil || !strings.Contains(err.Error(), "no books") {
		t.Fatalf("expected BOOK_ORGANIZATION_NO_BOOKS, got %v", err)
	}
	if _, err = store.UpsertComicBook(ctx, storage.ComicBookUpsert{Title: "夏の記録", SourceFileName: "s.zip", Location: "s.zip", PageCount: 1}); err != nil {
		t.Fatal(err)
	}
	job, err := a.StartBookOrganization(ctx, contracts.BookOrganizationRequest{Kind: "comic", Scope: "unorganized", Locale: "zh-CN", RequestID: "run-1"})
	if err != nil || job.Total != 1 {
		t.Fatalf("start scoped: %+v %v", job, err)
	}
	if _, err = a.StartBookOrganization(ctx, contracts.BookOrganizationRequest{Kind: "comic", Scope: "all", Locale: "zh-CN", RequestID: "run-2"}); err == nil || !strings.Contains(err.Error(), "active") {
		t.Fatalf("expected active conflict, got %v", err)
	}
}

func TestBookOrganizationCancellationRejectsLateResultAndResumes(t *testing.T) {
	ctx := context.Background()
	store, err := storage.NewSQLiteStore(filepath.Join(t.TempDir(), "cancel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err = store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	book, err := store.UpsertComicBook(ctx, storage.ComicBookUpsert{Title: "夏", SourceFileName: "夏.zip", Location: "fixture.zip", PageCount: 1})
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.CreateBookOrganization(ctx, "cancel", contracts.BookOrganizationRequest{Kind: "comic", BookIDs: []string{book.ID}, RequestID: "cancel", Locale: "zh-CN"})
	if err != nil {
		t.Fatal(err)
	}
	a := &App{store: store}
	a.processBookOrganization(ctx, "cancel", func(context.Context, contracts.AIActionRequest) (contracts.AIActionPreviewDTO, error) {
		if err := store.ControlBookOrganization(ctx, "cancel", "cancel"); err != nil {
			t.Fatal(err)
		}
		return contracts.AIActionPreviewDTO{}, errors.New("late provider response")
	})
	item, _ := store.BookOrganizationItem(ctx, "cancel", book.ID)
	if item.Status != "pending" || item.Revision != 0 {
		t.Fatalf("late result saved %+v", item)
	}
	if err = store.ControlBookOrganization(ctx, "cancel", "retry"); err != nil {
		t.Fatal(err)
	}
	a.processBookOrganization(ctx, "cancel", func(context.Context, contracts.AIActionRequest) (contracts.AIActionPreviewDTO, error) {
		return contracts.AIActionPreviewDTO{}, errors.New("provider failure")
	})
	job, _ := store.GetBookOrganization(ctx, "cancel")
	if job.Status != "partial_failed" || job.Failed != 1 {
		t.Fatalf("resume %+v", job)
	}
}
