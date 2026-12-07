package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
)

const pilotOverview = "curated_get_library_overview"

var pilotTools = []string{"get_library_overview", "search_movies", "get_movie_detail"}

type pilotResult struct {
	answer string
	tools  []string
	calls  int
}

// Opt-in compatibility check against the upstream release, using the real HTTP
// route, MCP bearer, tool gateway and a disposable SQLite library.
func TestOpenCodeReadOnlyPilot(t *testing.T) {
	binary := pilotBinary(t)
	_, endpoint, token := pilotLibrary(t)
	var modelCalls atomic.Int32
	model := httptest.NewServer(pilotModel(t, &modelCalls))
	defer model.Close()
	provider := config.AIProviderConfig{Model: "fixture", BaseURL: model.URL + "/v1", APIKey: "synthetic"}
	result := runPilot(t, binary, endpoint, token, provider, "How many movies are in my library?")
	if modelCalls.Load() != 2 || result.answer != "1 movie" || !slices.Equal(result.tools, []string{"get_library_overview"}) {
		t.Fatalf("expected two calls and one movie, got %d calls and %q", modelCalls.Load(), result.answer)
	}
}

// TestOpenCodeDeepSeek exercises the integrated chat path and the separate external MCP client.
func TestOpenCodeDeepSeek(t *testing.T) {
	key := os.Getenv("CURATED_OPENCODE_DEEPSEEK_KEY")
	if key == "" {
		t.Skip("set CURATED_OPENCODE_DEEPSEEK_KEY to opt into paid comparison")
	}
	binary := pilotBinary(t)
	cases := []struct {
		name, question, answer string
		exact                  bool
		tools                  []string
	}{
		{"overview", "我的本地资料库里一共有几部影片？只回复阿拉伯数字。", "1", true, []string{"get_library_overview"}},
		{"note", "在我的本地资料库里找出 SYN-001，把我给它写的笔记原文告诉我。", "灯塔编号 L-7049", false, []string{"search_movies", "get_movie_detail"}},
		{"miss", "我的本地资料库里有 SYN-999 这部影片吗？只回复有或没有。", "没有", true, []string{"search_movies"}},
	}
	for _, task := range cases {
		for _, engine := range []string{"server_chat", "external_mcp"} {
			t.Run(task.name+"/"+engine, func(t *testing.T) {
				// 每轮重建样本和预算，两个引擎都不能借用上一轮的查询或聊天记录。
				a, endpoint, token := pilotLibrary(t)
				provider, calls := pilotDeepSeekProvider(t, key)
				started := time.Now()
				var result pilotResult
				if engine == "server_chat" {
					result = runCuratedPilot(t, a, provider, task.question)
				} else {
					result = runPilot(t, binary, endpoint, token, provider, task.question)
				}
				t.Logf("elapsed=%s model_requests=%d steps=%d tools=%v answer=%q", time.Since(started).Round(time.Millisecond), calls.Load(), result.calls, result.tools, result.answer)
				matches := strings.Contains(result.answer, task.answer)
				if task.exact {
					matches = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(result.answer), "。.!！")) == task.answer
				}
				if !matches {
					t.Error("answer did not match the fixture")
				}
				remaining := task.tools
				for _, name := range result.tools {
					if len(remaining) > 0 && name == remaining[0] {
						remaining = remaining[1:]
					}
				}
				if len(remaining) > 0 {
					t.Errorf("missing successful lookup(s): %v", remaining)
				}
			})
		}
	}
}

// pilotDeepSeekProvider scopes a disposable local credential to six model requests.
// Only this HTTP relay receives the paid key. The CLI gets the temporary bearer.
func pilotDeepSeekProvider(t *testing.T, key string) (config.AIProviderConfig, *atomic.Int32) {
	t.Helper()
	token, _, _, err := config.GenerateMCPToken()
	if err != nil {
		t.Fatal(err)
	}
	upstream := &url.URL{Scheme: "https", Host: "api.deepseek.com"}
	proxy := &httputil.ReverseProxy{Rewrite: func(pr *httputil.ProxyRequest) {
		// 固定上游地址及认证，调用方无法选择凭据的接收方。
		pr.SetURL(upstream)
		pr.Out.Header.Set("Authorization", "Bearer "+key)
	}}
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 只转发此回合已授权的模型请求；拒绝请求不产生费用。
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer "+token {
			http.NotFound(w, r)
			return
		}
		if calls.Add(1) > 6 {
			http.Error(w, "pilot request budget exceeded", http.StatusForbidden)
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return config.AIProviderConfig{BaseURL: srv.URL + "/v1", Model: "deepseek-flash", APIKey: token}, &calls
}

// runCuratedPilot observes completed reads and the published answer on the normal chat path.
func runCuratedPilot(t *testing.T, a *App, provider config.AIProviderConfig, question string) pilotResult {
	t.Helper()
	a.cfg.AIProvider = provider
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	req := contracts.AIChatRequest{Locale: "zh-CN", Messages: []contracts.AIChatMessage{{Role: "user", Content: question}}}
	var body strings.Builder
	var result pilotResult
	var outcome string
	err := a.StreamAIChat(ctx, req, func(e contracts.AIChatSSEEvent) {
		// 仅统计已发布正文及成功工具回执，与 CLI 完成事件对照。
		if e.Type == "text_delta" {
			body.WriteString(e.Delta)
		}
		if e.Type == "tool_call_result" && e.OK != nil && *e.OK {
			result.tools = append(result.tools, e.Name)
		}
		if e.Outcome != nil {
			outcome = e.Outcome.Status
		}
	})
	if err != nil {
		t.Fatalf("chat failed: %v", err)
	}
	if outcome != "completed" {
		t.Errorf("outcome=%s", outcome)
	}
	report, err := a.GetAIReport(ctx, contracts.AIReportQuery{Days: 1, Limit: 1})
	if err != nil || len(report.Items) != 1 {
		t.Fatal("missing chat telemetry")
	}
	result.calls = report.Items[0].ModelCalls
	result.answer = body.String()
	t.Logf("total_tokens=%d", report.Items[0].TotalTokens)
	return result
}

// pilotBinary keeps the external CLI optional for the ordinary Go test suite.
func pilotBinary(t *testing.T) string {
	t.Helper()
	binary := os.Getenv("CURATED_OPENCODE_BIN")
	if binary == "" {
		t.Skip("set CURATED_OPENCODE_BIN to the v2.4.5 executable")
	}
	if !filepath.IsAbs(binary) {
		t.Fatal("CURATED_OPENCODE_BIN must be absolute")
	}
	return binary
}

// pilotLibrary exposes a synthetic SQLite library over the production MCP handler.
func pilotLibrary(t *testing.T) (*App, string, string) {
	t.Helper()
	a := governanceTestApp(t)
	ctx := context.Background()
	gateway := a.ensureAgentGateway()
	registry := core.NewRegistry()
	for _, name := range pilotTools {
		tool, ok := gateway.Registry().Get(name)
		if !ok {
			t.Fatalf("missing tool %s", name)
		}
		if err := registry.Register(tool); err != nil {
			t.Fatal(err)
		}
	}
	// Curated 用自己的最终回答工具发布经核实的正文；MCP 仍仅暴露查询。
	if err := registry.Register(core.SubmitAnswerTool()); err != nil {
		t.Fatal(err)
	}
	a.agentRT.gateway = gateway.WithRegistry(registry)
	row, err := a.store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{
		TaskID: "pilot", Path: filepath.Join(t.TempDir(), "SYN-001.mp4"),
		FileName: "SYN-001.mp4", Number: "SYN-001",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.store.UpsertMovieComment(ctx, row.MovieID, "灯塔编号 L-7049"); err != nil {
		t.Fatal(err)
	}
	enabled, writes := true, false
	settings, err := a.UpdateMCPSettings(contracts.PatchMCPSettingsRequest{Enabled: &enabled, WriteEnabled: &writes})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/mcp", a.HTTPHandler())
	library := httptest.NewServer(mux)
	t.Cleanup(library.Close)
	return a, library.URL + "/api/mcp", settings.IssuedToken
}

// runPilot launches the pinned executable with isolated configuration and reads its JSON events.
func runPilot(t *testing.T, binary, endpoint, token string, provider config.AIProviderConfig, question string) pilotResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	home, work := t.TempDir(), t.TempDir()
	cfg, err := filepath.Abs("testdata/opencode/opencode.json")
	if err != nil {
		t.Fatal(err)
	}
	env := []string{
		"HOME=" + home,
		"USERPROFILE=" + home,
		"APPDATA=" + filepath.Join(home, "roaming"),
		"LOCALAPPDATA=" + filepath.Join(home, "local"),
		"XDG_CONFIG_HOME=" + home + "/config",
		"XDG_DATA_HOME=" + home + "/data",
		"XDG_CACHE_HOME=" + home + "/cache",
		"XDG_STATE_HOME=" + home + "/state",
		"OPENCODE_CONFIG=" + cfg,
		"CURATED_PILOT_MODEL_KEY=" + provider.APIKey,
		"CURATED_PILOT_MODEL=" + provider.Model,
		"CURATED_PILOT_MODEL_URL=" + provider.BaseURL,
		"CURATED_PILOT_MCP_URL=" + endpoint,
		"CURATED_PILOT_MCP_TOKEN=" + token,
	}
	for _, key := range []string{"PATH", "SystemRoot", "TMPDIR", "TEMP", "TMP"} {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	run := func(args ...string) []byte {
		t.Helper()
		// 两次启动共用时限及临时配置。
		cmd := exec.CommandContext(ctx, binary, args...)
		cmd.Dir, cmd.Env = work, env
		cmd.WaitDelay = 3 * time.Second
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			detail := strings.ReplaceAll(stderr.String()+string(out), token, "[redacted]")
			detail = strings.ReplaceAll(detail, provider.APIKey, "[redacted]")
			t.Fatalf("OpenCode %s: %v: %s", args[0], err, detail)
		}
		return out
	}
	if version := strings.TrimSpace(string(run("--version"))); version != "opencode v2.4.5" {
		t.Fatalf("expected OpenCode 2.4.5, got %q", version)
	}
	events := run("run", "--format", "json", "--title", "Pilot", question)
	decoder := json.NewDecoder(bytes.NewReader(events))
	var finished bool
	var result pilotResult
	var answer strings.Builder
	for {
		var event struct {
			Type string
			Part struct {
				Text, Tool, Reason string
				Tokens             json.RawMessage
				State              struct{ Status, Output string }
			}
		}
		err := decoder.Decode(&event)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("invalid CLI event: %v", err)
		}
		switch event.Type {
		case "tool_use":
			name := strings.TrimPrefix(event.Part.Tool, "curated_")
			if name == event.Part.Tool || !slices.Contains(pilotTools, name) || event.Part.State.Status != "completed" {
				t.Fatalf("unexpected tool event: %s (%s)", event.Part.Tool, event.Part.State.Status)
			}
			var receipt struct {
				OK bool `json:"ok"`
			}
			if json.Unmarshal([]byte(event.Part.State.Output), &receipt) != nil || !receipt.OK {
				t.Fatalf("unsuccessful Curated receipt for %s", name)
			}
			result.tools = append(result.tools, name)
		case "text":
			if len(result.tools) > 0 {
				answer.WriteString(event.Part.Text)
			}
		case "step_start":
			answer.Reset()
		case "step_finish":
			finished = event.Part.Reason == "stop"
			result.calls++
			t.Logf("step=%d finish=%s tokens=%s", result.calls, event.Part.Reason, event.Part.Tokens)
		case "error":
			t.Fatal("OpenCode emitted an error event")
		}
	}
	if len(result.tools) == 0 || !finished {
		t.Fatalf("tools=%v, stop=%v, answer=%q", result.tools, finished, answer.String())
	}
	result.answer = answer.String()
	return result
}

// pilotModel verifies the complete tool allowlist and a real lookup before emitting an answer.
func pilotModel(t *testing.T, calls *atomic.Int32) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// 脚本模型解析 CLI 实际发送的请求，独立检查模型看到的能力。
		var req struct {
			Tools    []struct{ Function struct{ Name string } }
			Messages []struct {
				Role, Content string
				ToolCallID    string `json:"tool_call_id"`
			}
		}
		if r.URL.Path != "/v1/chat/completions" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode model request: %v", err)
			http.Error(w, "invalid request", 400)
			return
		}
		var names []string
		for _, tool := range req.Tools {
			names = append(names, tool.Function.Name)
		}
		slices.Sort(names)
		if !slices.Equal(names, []string{"curated_get_library_overview", "curated_get_movie_detail", "curated_search_movies"}) {
			t.Errorf("unexpected tool list: %v", req.Tools)
			http.Error(w, "unexpected tools", 400)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		switch calls.Add(1) {
		case 1:
			fmt.Fprintf(w, `data: {"id":"pilot","object":"chat.completion.chunk","model":"fixture","created":1,"choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":%q,"arguments":"{}"}}]},"finish_reason":null}]}`+"\n\n", pilotOverview)
			pilotFinish(w, "tool_calls")
		case 2:
			if len(req.Messages) == 0 {
				t.Error("missing tool result")
				http.Error(w, "missing tool result", 400)
				return
			}
			last := req.Messages[len(req.Messages)-1]
			var result struct {
				OK   bool
				Data struct{ Source struct{ MovieCount int } }
			}
			if last.Role != "tool" || last.ToolCallID != "call_1" || json.Unmarshal([]byte(last.Content), &result) != nil || !result.OK || result.Data.Source.MovieCount != 1 {
				t.Errorf("invalid overview result: %+v", last)
				http.Error(w, "invalid overview result", http.StatusBadRequest)
				return
			}
			fmt.Fprint(w, `data: {"id":"pilot","object":"chat.completion.chunk","model":"fixture","created":1,"choices":[{"index":0,"delta":{"role":"assistant","content":"1 movie"},"finish_reason":null}]}`+"\n\n")
			pilotFinish(w, "stop")
		default:
			t.Error("extra model call")
			http.Error(w, "unexpected call", 400)
		}
	}
}

// pilotFinish emits the terminal chunk for one scripted model call.
func pilotFinish(w http.ResponseWriter, reason string) {
	fmt.Fprintf(w, `data: {"id":"pilot","object":"chat.completion.chunk","model":"fixture","created":1,"choices":[{"index":0,"delta":{},"finish_reason":%q}]}`+"\n\ndata: [DONE]\n\n", reason)
}
