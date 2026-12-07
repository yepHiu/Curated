package run

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/agent/prompts"
	"curated-backend/internal/llm"
)

func readTurn(name, args string) llm.AssistantTurn {
	return llm.AssistantTurn{ToolCalls: []llm.ToolCall{{Function: llm.ToolCallFunction{Name: name, Arguments: args}}}}
}

func TestLoopReplansRepeatedLookupBeforeFinishing(t *testing.T) {
	for _, behavior := range []string{"new lookup", "publish", "ignore restriction"} {
		t.Run(behavior, func(t *testing.T) {
			round := 0
			s := answerStreamer(func(_ context.Context, req llm.TurnRequest, _ func(string)) (llm.AssistantTurn, error) {
				round++
				last := req.Messages[len(req.Messages)-1]
				switch round {
				case 1, 2:
					return readTurn("search_movies", "{}"), nil
				case 3:
					if last.Role != "system" || last.Content != prompts.RepeatedReadsPrompt() {
						t.Fatal("identical evidence with fresh ref IDs did not prompt a change of approach")
					}
					if behavior == "new lookup" {
						return readTurn("get_movie_detail", `{"movieId":"m1"}`), nil
					}
					return readTurn("search_movies", "{}"), nil
				case 4:
					if behavior != "new lookup" {
						if len(req.Tools) != 1 || req.Tools[0].Name != core.SubmitAnswerName || last.Content != prompts.StalledAnswerPrompt() {
							t.Fatal("stalled batch still allows retrieval or lacks a final-answer instruction")
						}
					}
					if behavior == "ignore restriction" {
						return readTurn("search_movies", "{}"), nil
					}
					return readTurn(core.SubmitAnswerName, fmt.Sprintf(`{"items":[{"refId":%q}]}`, firstAnswerRef(t, req))), nil
				default:
					t.Fatal("unexpected extra model call")
					return llm.AssistantTurn{}, nil
				}
			})
			events := collectEvents(t, NewLoop(answerGateway(t), s, core.SanitizeFull, "en"), nil)
			done := events[len(events)-1]
			if behavior == "new lookup" {
				if done.Outcome.Status != "completed" || done.AnswerEvidence == nil {
					t.Fatal(done)
				}
			} else if done.Outcome.ReasonCode != "repeated_reads" || done.Outcome.Status != "partial" {
				t.Fatal(done)
			}
			if behavior == "publish" && done.AnswerEvidence == nil {
				t.Fatal("lost confirmed answer")
			}
			if behavior == "ignore restriction" {
				started := 0
				for _, e := range events {
					if e.Type == "tool_call_started" {
						started++
					}
				}
				if started != 3 {
					t.Fatalf("ran %d tools", started)
				}
			}
		})
	}
}

func TestLoopClearsOnlyRecoveredFailuresAndPages(t *testing.T) {
	for _, choice := range []string{"same query", "different filter", "missing page"} {
		t.Run(choice, func(t *testing.T) {
			reg := core.NewRegistry()
			calls := 0
			err := reg.Register(core.ToolDefinition{
				Name: "list_items", Domain: core.DomainQuery, Permission: core.PermissionRead,
				ParamsSchema: objectSchema(map[string]core.Schema{"q": {Type: "string"}, "cursor": {Type: "string"}}),
				Handler: func(_ context.Context, call core.Call) (core.Result, error) {
					calls++
					if calls == 1 {
						return core.Result{}, fmt.Errorf("temporarily unavailable")
					}
					if !strings.Contains(string(call.Args), "cursor") {
						return core.Result{OK: true, Data: "first", Truncated: true, NextCursor: "opaque-next"}, nil
					}
					return core.Result{OK: true, Data: "last"}, nil
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			turns := []llm.AssistantTurn{readTurn("list_items", `{"q":"a"}`), readTurn("list_items", `{"q":"a"}`)}
			switch choice {
			case "same query":
				turns = append(turns, readTurn("list_items", `{"q":"a","cursor":"opaque-next"}`))
			case "different filter":
				turns = append(turns, readTurn("list_items", `{"cursor":"opaque-next","q":"b"}`))
			}
			turns = append(turns, llm.AssistantTurn{Content: "Here are the confirmed results."})
			events := collectEvents(t, NewLoop(core.NewGateway(reg, nil, nil, nil), &llm.ScriptedStreamer{Turns: turns}, core.SanitizeFull, "en"), nil)
			outcome := events[len(events)-1].Outcome
			if (outcome.Status == "completed") != (choice == "same query") || outcome.Retryable {
				t.Fatal(outcome)
			}
			if events[3].Evidence == nil || !events[3].Evidence.Failed {
				t.Fatal("lost original retrieval failure")
			}
		})
	}
}

func TestSingleRecommendationStillRequiresSuccessfulReads(t *testing.T) {
	search := core.ToolDefinition{ParamsSchema: objectSchema(map[string]core.Schema{"offset": {Type: "integer"}})}
	for _, tc := range []struct {
		name, tool string
		result     core.Result
	}{
		{"failed search", "search_movies", core.Result{OK: false}},
		{"incomplete record", "get_movie_detail", core.Result{OK: true, Truncated: true}},
		{"unrelated page", "list_actors", core.Result{OK: true, Truncated: true, NextCursor: "2"}},
		{"unknown continuation", "search_movies", core.Result{OK: true, Truncated: true, NextCursor: "?"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newRetrievalProgress()
			p.observe("search_movies", []byte(`{}`), search, core.Result{OK: true, Truncated: true, NextCursor: "2"})
			p.observe(tc.tool, []byte(`{"offset":4}`), search, tc.result)
			if !p.incomplete(true) {
				t.Fatal("incomplete read was ignored")
			}
		})
	}
}
