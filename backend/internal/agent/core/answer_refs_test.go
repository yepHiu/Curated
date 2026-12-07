package core

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// answerResult 构造查询工具的合成记录封装，用于引用测试。
func answerResult(row map[string]any) Result {
	return Result{OK: true, Data: map[string]any{"source": map[string]any{"items": []any{row}}}}
}

// TestAnswerRefsIsolationAndImmutableSources 验证 Answer Refs Isolation And Immutable Sources 的行为与失败边界，使用隔离测试数据。
func TestAnswerRefsIsolationAndImmutableSources(t *testing.T) {
	a, b := NewAnswerRefStore(), NewAnswerRefStore()
	row := map[string]any{"id": "m1", "code": "TEST-101", "title": "Local", "actors": []string{"Actor"}, "runtimeMinutes": 0}
	hints := a.Capture("search_movies", answerResult(row))
	if len(hints) != 1 {
		t.Fatal(hints)
	}
	if _, ok := b.Lookup(hints[0].RefID); ok {
		t.Fatal("cross-request reference accepted")
	}
	row["title"] = "mutated"
	ref, _ := a.Lookup(hints[0].RefID)
	if ref.Fields["title"] != "Local" || ref.Fields["runtimeMinutes"] != nil {
		t.Fatal(ref)
	}
	ref.Fields["title"] = "tampered"
	ref, _ = a.Lookup(hints[0].RefID)
	if ref.Fields["title"] != "Local" {
		t.Fatal("mutable snapshot")
	}
	provider := a.Capture(SearchProviderTitlesName, answerResult(map[string]any{"code": "TEST-101", "title": "Provider", "movieId": "m1", "inLibrary": true}))
	pr, _ := a.Lookup(provider[0].RefID)
	if pr.Fields["actors"] != nil || pr.Fields["title"] != "Provider" {
		t.Fatal("sources merged", pr)
	}
	local, _ := a.LocalMovie("m1")
	if local.Source != "local" || local.Fields["title"] != "Local" {
		t.Fatal(local)
	}
}

// TestAnswerRefsRejectUntrustedEnvelopes 验证 Answer Refs Reject Untrusted Envelopes 的行为与失败边界，使用隔离测试数据。
func TestAnswerRefsRejectUntrustedEnvelopes(t *testing.T) {
	s := NewAnswerRefStore()
	r := answerResult(map[string]any{"id": "m1", "code": "TEST-101"})
	for _, name := range []string{PresentMoviesName, SubmitAnswerName, SaveMovieCommentName, GetSourcePageName, "invented"} {
		if len(s.Capture(name, r)) != 0 {
			t.Fatal(name)
		}
	}
	for _, status := range []string{"ambiguous", "unmatched"} {
		r.Data = map[string]any{"source": map[string]any{"kind": "movie", "status": status, "candidates": []any{map[string]any{"movieId": "m1", "code": "TEST-101"}}}}
		if len(s.Capture("resolve_entities", r)) != 0 {
			t.Fatal(status)
		}
	}
	r = answerResult(map[string]any{"code": "TEST-101", "movieId": "forged", "inLibrary": false})
	h := s.Capture(SearchProviderTitlesName, r)
	ref, _ := s.Lookup(h[0].RefID)
	if ref.MovieID != "" {
		t.Fatal("off-library movie ID trusted")
	}
}

// TestGatewayCapturesBeforeMinimalProjection 验证 Gateway Captures Before Minimal Projection 的行为与失败边界，使用隔离测试数据。
func TestGatewayCapturesBeforeMinimalProjection(t *testing.T) {
	reg := NewRegistry()
	// 消费当前请求的可信记录，拒绝模型自行填入的事实。
	_ = reg.Register(ToolDefinition{Name: "search_movies", Permission: PermissionRead, ParamsSchema: Schema{Type: "object"}, Handler: func(context.Context, Call) (Result, error) {
		return answerResult(map[string]any{"id": "m1", "code": "TEST-101", "title": "PRIVATE_TITLE"}), nil
	}})
	s := NewAnswerRefStore()
	r := NewGateway(reg, nil, nil, nil).Invoke(WithAnswerRefs(context.Background(), s), Call{Name: "search_movies", Args: json.RawMessage(`{}`), Sanitize: SanitizeMinimal})
	raw, _ := json.Marshal(r)
	if strings.Contains(string(raw), "PRIVATE_TITLE") || len(r.AnswerRefs) != 1 {
		t.Fatalf("projection: %s", raw)
	}
	ref, _ := s.Lookup(r.AnswerRefs[0].RefID)
	if ref.Fields["title"] != "PRIVATE_TITLE" {
		t.Fatal("full snapshot lost")
	}
}

// TestDetailNoteEvidenceRespectsPrivacy guards the model-visible field list and server renderer.
func TestDetailNoteEvidenceRespectsPrivacy(t *testing.T) {
	result := Result{OK: true, Data: map[string]any{"source": map[string]any{"id": "demo", "code": "SYN-001", "comment": "private note"}}}
	for _, permitted := range []bool{true, false} {
		refs := NewAnswerRefStore()
		refs.capture("get_movie_detail", result, permitted)
		note, ok := refs.All()[0].Fields["comment"]
		if ok != permitted || permitted && note != "private note" {
			t.Fatal("note privacy mismatch")
		}
	}
}

func TestMovieFieldRenditionsRequireVisibleSource(t *testing.T) {
	refs := NewAnswerRefStore()
	ctx := WithAnswerRefs(context.Background(), refs)
	hints := refs.capture("get_movie_detail", Result{OK: true, Data: map[string]any{"source": map[string]any{"id": "m1", "title": "Night train", "summary": "A trip on SYN-123."}}}, true)
	search := refs.Capture("search_movies", answerResult(map[string]any{"id": "m1", "title": "Night train"}))
	tool := SubmitAnswerTool()
	for _, tc := range []struct {
		name, id, field, kind, text, privacy string
		ok                                   bool
	}{
		{"explanation", hints[0].RefID, "title", "explanation", "指夜间运行的火车。", SanitizeFull, true},
		{"summary", hints[0].RefID, "summary", "summary", "乘坐 SYN-123 出行。", SanitizeFull, true},
		{"missing field", hints[0].RefID, "tags", "translation", "旅行", SanitizeFull, false},
		{"private title", hints[0].RefID, "title", "translation", "夜车", SanitizeMinimal, false},
		{"search only", search[0].RefID, "title", "translation", "夜车", SanitizeFull, false},
		{"wrong ref", "expired", "title", "translation", "夜车", SanitizeFull, false},
		{"foreign code", hints[0].RefID, "summary", "summary", "SYN-999", SanitizeFull, false},
		{"markup", hints[0].RefID, "summary", "summary", "<b>story</b>", SanitizeFull, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args, _ := json.Marshal(map[string]any{"items": []any{map[string]any{"refId": tc.id, "renditions": []FieldRendition{{Field: tc.field, Kind: tc.kind, Text: tc.text}}}}})
			r, err := tool.Handler(ctx, Call{Args: args, Sanitize: tc.privacy})
			if err != nil || r.OK != tc.ok {
				t.Fatal(r, err)
			}
		})
	}
}
