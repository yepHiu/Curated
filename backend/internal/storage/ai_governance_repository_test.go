package storage

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"curated-backend/internal/contracts"
)

func TestAIReportPaginationUnknownUsageAndRetention(t *testing.T) {
	s, err := NewSQLiteStore(filepath.Join(t.TempDir(), "ai.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	if err = s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	old := now.AddDate(0, 0, -40).Format(time.RFC3339Nano)
	for _, r := range []contracts.AIRunDTO{
		{ID: "a", StartedAt: now.Format(time.RFC3339Nano), Channel: "chat", Status: "completed", ModelCalls: 2, UsageCalls: 1, TotalTokens: 20, DurationMs: 200},
		{ID: "b", StartedAt: now.Format(time.RFC3339Nano), Channel: "test", Status: "failed", ModelCalls: 1, DurationMs: 100},
		{ID: "old", StartedAt: old, Channel: "action", Status: "completed"},
	} {
		if err = s.InsertAIRun(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	q := contracts.AIReportQuery{Days: 30, Limit: 1}
	report, err := s.GetAIReport(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	if report.Total != 2 || len(report.Items) != 1 || report.Items[0].ID != "b" || report.Summary.UsageCalls != 1 || report.Summary.AvgFirstTextMs != nil {
		t.Fatalf("report %+v", report)
	}
	q.Offset = 1
	second, err := s.GetAIReport(ctx, q)
	if err != nil || second.Items[0].ID != "a" {
		t.Fatalf("pagination %+v %v", second, err)
	}
	q.Offset = 0
	q.Status = "failed"
	filtered, err := s.GetAIReport(ctx, q)
	if err != nil || filtered.Total != 1 || filtered.Items[0].ID != "b" {
		t.Fatal("filter failed")
	}
	session, err := s.CreateAIChatSession(ctx, "retain")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{session.ID, "act_expired"} {
		_, err = s.db.ExecContext(ctx, `INSERT INTO ai_apply_receipts VALUES (?,?,?,?,?,?)`, id, id, "tool", "hash", "{}", old)
		if err != nil {
			t.Fatal(err)
		}
	}
	cleaned, err := s.CleanupAIRecords(ctx, now.AddDate(0, 0, -30))
	if err != nil || cleaned.Runs != 1 || cleaned.Receipts != 1 {
		t.Fatalf("cleanup %+v %v", cleaned, err)
	}
	var retained int
	if err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ai_apply_receipts WHERE session_id=?`, session.ID).Scan(&retained); err != nil || retained != 1 {
		t.Fatal("chat receipt removed")
	}
}

// TestAIReportWhereUsesExplicitSince 验证整秒起点同时覆盖同秒的小数时间。
func TestAIReportWhereUsesExplicitSince(t *testing.T) {
	for _, audit := range []bool{false, true} {
		since := "2026-10-15T16:00:00Z"
		_, args := aiReportWhere(contracts.AIReportQuery{Days: 30, Since: since}, audit)
		if args[0] != "2026-10-15T16:00:00" {
			t.Fatalf("since = %v", args[0])
		}
	}
}

// TestAIUsageBreakdown 检查跨日归组、未知用量、范围边界、分页和记录过滤。
func TestAIUsageBreakdown(t *testing.T) {
	s, err := NewSQLiteStore(filepath.Join(t.TempDir(), "usage.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	for _, row := range []contracts.AIRunDTO{
		{ID: "old", StartedAt: "2026-10-14T15:59:59.999Z", TotalTokens: 999},
		{ID: "a", StartedAt: "2026-10-14T16:00:00.123Z", Model: "A", Channel: "test", ModelCalls: 1, UsageCalls: 1, PromptTokens: 10, CompletionTokens: 2, TotalTokens: 12},
		{ID: "b", StartedAt: "2026-10-15T15:59:59Z", Model: "B", Channel: "test", ModelCalls: 1},
		{ID: "c", StartedAt: "2026-10-15T16:00:00Z", Model: "A", Channel: "subtitle", ModelCalls: 2, UsageCalls: 1, TotalTokens: 36},
	} {
		if err := s.InsertAIRun(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	q := contracts.AIReportQuery{Since: "2026-10-14T16:00:00Z", Limit: 1, Offset: 1, Breakdown: "day", Location: time.FixedZone("east", 8*3600)}
	report, err := s.GetAIReport(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	b := report.Breakdown
	if len(report.Items) != 1 || report.Summary.TotalTokens != 48 || b == nil || len(b.Trend) != 2 || b.Trend[0].Key != "2026-10-15" || b.Trend[0].Runs != 2 || b.Trend[0].PromptTokens != 10 || b.Trend[0].CompletionTokens != 2 || b.Trend[1].TotalTokens != 36 {
		t.Fatalf("incorrect period: %+v", b)
	}
	if len(b.Models) != 2 || b.Models[0].Key != "A" || b.Models[0].TotalTokens != 48 || b.Models[1].UsageCalls != 0 || b.Models[1].ModelCalls != 1 || len(b.Channels) != 2 || b.Channels[0].Key != "subtitle" {
		t.Fatalf("incorrect groups: %+v", b)
	}
	q.Breakdown, q.Channel = "hour", "test"
	report, err = s.GetAIReport(ctx, q)
	if err != nil || len(report.Breakdown.Trend) != 2 || report.Breakdown.Trend[1].Key != "2026-10-15T23" || len(report.Breakdown.Channels) != 1 {
		t.Fatalf("hourly filter: %+v %v", report.Breakdown, err)
	}
	q.Breakdown = ""
	if report, err = s.GetAIReport(ctx, q); err != nil || report.Breakdown != nil {
		t.Fatalf("unexpected groups: %+v %v", report.Breakdown, err)
	}
}
