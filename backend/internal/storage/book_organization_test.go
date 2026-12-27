package storage

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"curated-backend/internal/contracts"
)

func TestBookReviewTransactionRollsBackMetadataOnStaleRevision(t *testing.T) {
	s := newTopicTestStore(t)
	ctx := context.Background()
	book, err := s.UpsertComicBook(ctx, ComicBookUpsert{Title: "夏の記録", SourceFileName: "夏の記録.zip", Location: "review.zip", PageCount: 1})
	if err != nil {
		t.Fatal(err)
	}
	state := contracts.BookMetadataState{Title: book.Title, OriginalTitle: book.Title, SourceFileName: "夏の記録.zip"}
	snapshot, _ := json.Marshal(state)
	metadata := contracts.BookMetadata{CleanTitle: "夏の記録", TranslatedTitle: "夏日记录"}
	_, err = s.CreateBookOrganization(ctx, "job", contracts.BookOrganizationRequest{Kind: "comic", BookIDs: []string{book.ID}, Locale: "zh-CN", RequestID: "r"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.SaveBookOrganizationProposal(ctx, "job", book.ID, "ready", string(snapshot), metadata, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ApplyBookMetadata(WithBookOrganizationReview(ctx, "job", book.ID, 0), "comic", book.ID, metadata, string(snapshot)); !errors.Is(err, ErrAIWriteConflict) {
		t.Fatalf("stale review %v", err)
	}
	var title, raw string
	if err = s.db.QueryRow(`SELECT user_title,metadata_json FROM comic_books WHERE id=?`, book.ID).Scan(&title, &raw); err != nil {
		t.Fatal(err)
	}
	if title != "" || raw != "{}" {
		t.Fatalf("partial transaction escaped: %q %q", title, raw)
	}
	item, _ := s.BookOrganizationItem(ctx, "job", book.ID)
	if item.Status != "ready" {
		t.Fatal("stale review consumed proposal")
	}
	if _, err = s.ApplyBookMetadata(WithBookOrganizationReview(ctx, "job", book.ID, 1), "comic", book.ID, metadata, string(snapshot)); err != nil {
		t.Fatal(err)
	}
	item, _ = s.BookOrganizationItem(ctx, "job", book.ID)
	job, _ := s.GetBookOrganization(ctx, "job")
	if item.Status != "applied" || job.Status != "completed" {
		t.Fatalf("state not committed with metadata: %+v %+v", item, job)
	}
}

func TestBookOrganizationCoverageAndScopes(t *testing.T) {
	s := newTopicTestStore(t)
	ctx := context.Background()
	unorg, err := s.UpsertComicBook(ctx, ComicBookUpsert{Title: "未整理", SourceFileName: "u.zip", Location: "u.zip", PageCount: 1})
	if err != nil {
		t.Fatal(err)
	}
	manual, err := s.UpsertComicBook(ctx, ComicBookUpsert{Title: "人工元数据", SourceFileName: "m.zip", Location: "m.zip", PageCount: 1})
	if err != nil {
		t.Fatal(err)
	}
	failed, err := s.UpsertComicBook(ctx, ComicBookUpsert{Title: "失败项", SourceFileName: "f.zip", Location: "f.zip", PageCount: 1})
	if err != nil {
		t.Fatal(err)
	}
	detached, err := s.UpsertComicBook(ctx, ComicBookUpsert{Title: "已分离", SourceFileName: "d.zip", Location: "d.zip", PageCount: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.ExecContext(ctx, `UPDATE comic_books SET metadata_json=? WHERE id=?`, `{"cleanTitle":"人工","translatedTitle":"人工"}`, manual.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.ExecContext(ctx, `UPDATE comic_books SET detached=1 WHERE id=?`, detached.ID); err != nil {
		t.Fatal(err)
	}
	// Mark failed book's latest job item as failed.
	if _, err = s.CreateBookOrganization(ctx, "fail-job", contracts.BookOrganizationRequest{Kind: "comic", BookIDs: []string{failed.ID}, Locale: "zh-CN", RequestID: "req-fail"}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SaveBookOrganizationProposal(ctx, "fail-job", failed.ID, "failed", "", contracts.BookMetadata{}, "BOOK_METADATA_PROVIDER_FAILED"); err != nil {
		t.Fatal(err)
	}

	stats, err := s.BookOrganizationStats(ctx, "comic")
	if err != nil {
		t.Fatal(err)
	}
	if stats.Total != 3 || stats.Organized != 1 || stats.Unorganized != 1 || stats.NeedsAttention != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	issues, err := s.BookOrganizationIssues(ctx, "comic", 25, 0)
	if err != nil || len(issues) != 1 || issues[0].BookID != failed.ID || issues[0].Reason != "BOOK_METADATA_PROVIDER_FAILED" {
		t.Fatalf("unexpected issues: %+v %v", issues, err)
	}

	// Scope "unorganized" captures only unorg and excludes manual, failed, and detached.
	if _, err = s.CreateBookOrganization(ctx, "scope-unorg", contracts.BookOrganizationRequest{Kind: "comic", Scope: "unorganized", Locale: "zh-CN", RequestID: "req-unorg"}); err != nil {
		t.Fatal(err)
	}
	items, err := s.BookOrganizationItems(ctx, "scope-unorg", 25, 0)
	if err != nil || len(items) != 1 || items[0].BookID != unorg.ID {
		t.Fatalf("unexpected unorganized scope items: %+v %v", items, err)
	}
	// Active job blocks another scoped job for the same kind.
	if _, err = s.CreateBookOrganization(ctx, "scope-blocked", contracts.BookOrganizationRequest{Kind: "comic", Scope: "all", Locale: "zh-CN", RequestID: "req-blocked"}); !errors.Is(err, ErrBookOrganizationActive) {
		t.Fatalf("expected active error, got %v", err)
	}
	// Finish active job and verify manual metadata clears failed status from issues.
	if err = s.ControlBookOrganization(ctx, "scope-unorg", "cancel"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.ExecContext(ctx, `UPDATE comic_books SET metadata_json=? WHERE id=?`, `{"cleanTitle":"修好","translatedTitle":"修好"}`, failed.ID); err != nil {
		t.Fatal(err)
	}
	stats, err = s.BookOrganizationStats(ctx, "comic")
	if err != nil {
		t.Fatal(err)
	}
	if stats.Organized != 2 || stats.NeedsAttention != 0 || stats.Unorganized != 1 {
		t.Fatalf("stats after manual edit: %+v", stats)
	}
	if _, err = s.CreateBookOrganization(ctx, "scope-empty-issues", contracts.BookOrganizationRequest{Kind: "comic", Scope: "issues", Locale: "zh-CN", RequestID: "req-empty-issues"}); !errors.Is(err, ErrBookOrganizationNoBooks) {
		t.Fatalf("expected empty scope error, got %v", err)
	}
	jobs, err := s.ListBookOrganizations(ctx, "comic", 10)
	if err != nil || len(jobs) != 2 {
		t.Fatalf("unexpected jobs list: %+v %v", jobs, err)
	}
}
