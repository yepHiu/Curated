package run

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/agent/prompts"
	"curated-backend/internal/agent/tools"
	"curated-backend/internal/contracts"
	"curated-backend/internal/llm"
)

func TestLoopUnlimitedContinuesBeyondLegacyLimit(t *testing.T) {
	reg := core.NewRegistry()
	hits := 0
	if err := reg.Register(core.ToolDefinition{
		Name: "get_ping", Description: "ping", ParamsSchema: objectSchema(nil),
		Permission: core.PermissionRead, Domain: core.DomainQuery,
		Handler: func(context.Context, core.Call) (core.Result, error) {
			hits++
			return core.Result{OK: true, Data: hits}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	turns := make([]llm.AssistantTurn, 0, 21)
	for i := 0; i < 20; i++ {
		turns = append(turns, llm.AssistantTurn{ToolCalls: []llm.ToolCall{{
			ID: fmt.Sprintf("call_%d", i), Function: llm.ToolCallFunction{Name: "get_ping", Arguments: `{}`},
		}}})
	}
	turns = append(turns, llm.AssistantTurn{Content: "Finished all twenty checks."})
	loop := NewLoop(core.NewGateway(reg, nil, nil, nil), &llm.ScriptedStreamer{Turns: turns}, core.SanitizeFull, "en")
	events := collectEvents(t, loop, []llm.ChatMessage{{Role: "user", Content: "Run twenty checks"}})
	if hits != 20 {
		t.Fatalf("executed %d tools, want 20", hits)
	}
	if outcome := events[len(events)-1].Outcome; outcome == nil || outcome.Status != "completed" {
		t.Fatalf("outcome = %+v", outcome)
	}
}

func TestFinalBudgetedCallCanPreviewAfterPresenting(t *testing.T) {
	reg := core.NewRegistry()
	gw := core.NewGateway(reg, nil, nil, func() core.Settings { return core.Settings{StepLimit: 3} })
	query := stubQueryForLoop{movie: contracts.MovieListItemDTO{ID: "m1", Code: "TEST-101", Title: "Recorded title"}}
	if err := tools.RegisterQueryTools(reg, query); err != nil {
		t.Fatal(err)
	}
	if err := tools.RegisterPresentTools(reg, gw.MovieRefs()); err != nil {
		t.Fatal(err)
	}
	write := &commentWriteStub{exists: true, body: "old"}
	if err := tools.RegisterWriteTools(reg, write); err != nil {
		t.Fatal(err)
	}
	round := 0
	s := answerStreamer(func(_ context.Context, req llm.TurnRequest, _ func(string)) (llm.AssistantTurn, error) {
		round++
		switch round {
		case 1:
			return readTurn("search_movies", "{}"), nil
		case 2:
			return readTurn(core.PresentMoviesName, `{"items":[{"movieId":"m1"}]}`), nil
		case 3:
			if !slices.ContainsFunc(req.Tools, func(tool llm.ToolSpec) bool { return tool.Name == core.SaveMovieCommentName }) ||
				req.Messages[len(req.Messages)-1].Content != prompts.LastToolStepPrompt() {
				t.Fatal("the remaining step must allow and account for the requested preview")
			}
			return readTurn(core.SaveMovieCommentName, `{"movieId":"m1","body":"weekend"}`), nil
		default:
			t.Fatal("model continued beyond confirmation")
			return llm.AssistantTurn{}, nil
		}
	})
	events := collectEvents(t, NewLoop(gw, s, core.SanitizeFull, "en"), []llm.ChatMessage{{Role: "user", Content: "Show the movie and add a note saying weekend."}})
	cards, preview := false, false
	for _, e := range events {
		if e.Type == "movie_cards" && len(e.Movies) == 1 && e.Movies[0].MovieID == "m1" {
			cards = true
		}
		if e.Type == "confirm_required" && cards && e.ConfirmToken != "" {
			preview = true
		}
	}
	if !preview || write.writes != 0 || events[len(events)-1].Outcome.Status != "needs_confirmation" {
		t.Fatal(events)
	}
}

type limitStreamer struct {
	t     *testing.T
	calls int
}

func (s *limitStreamer) StreamTurn(_ context.Context, _ llm.TurnRequest, _ func(string)) (llm.AssistantTurn, error) {
	s.calls++
	if s.calls > 1 {
		s.t.Fatal("limit must stop before sending a batch with unanswered tool calls to the model")
	}
	return llm.AssistantTurn{ToolCalls: []llm.ToolCall{
		{ID: "one", Function: llm.ToolCallFunction{Name: "get_ping", Arguments: `{}`}},
		{ID: "two", Function: llm.ToolCallFunction{Name: "get_ping", Arguments: `{}`}},
	}}, nil
}

func TestLoopLimitStopsMidBatchWithExplicitPartialOutcome(t *testing.T) {
	reg := core.NewRegistry()
	hits := 0
	if err := reg.Register(core.ToolDefinition{
		Name: "get_ping", Description: "ping", ParamsSchema: objectSchema(nil),
		Permission: core.PermissionRead, Domain: core.DomainQuery,
		Handler: func(context.Context, core.Call) (core.Result, error) {
			hits++
			return core.Result{OK: true}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	streamer := &limitStreamer{t: t}
	loop := NewLoop(core.NewGateway(reg, nil, nil, func() core.Settings { return core.Settings{StepLimit: 1} }), streamer, core.SanitizeFull, "en")
	events := collectEvents(t, loop, []llm.ChatMessage{{Role: "user", Content: "Run two checks"}})
	if hits != 1 || streamer.calls != 1 {
		t.Fatalf("tool calls %d; model calls %d", hits, streamer.calls)
	}
	if outcome := events[len(events)-1].Outcome; outcome == nil || outcome.Status != "partial" || outcome.ReasonCode != "tool_step_limit" {
		t.Fatalf("outcome = %+v", outcome)
	}
}
