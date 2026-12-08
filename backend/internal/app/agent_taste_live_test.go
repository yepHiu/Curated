package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
)

// Keep real-model presentation checks opt-in and use only synthetic records.
func TestAILiveTasteAnalysisAndRequestedExample(t *testing.T) {
	path := os.Getenv("CURATED_AI_EVAL_SETTINGS")
	if path == "" {
		t.Skip("set CURATED_AI_EVAL_SETTINGS to opt into paid model evaluation")
	}
	var cfg config.Config
	if !filepath.IsAbs(path) || config.MergeLibrarySettingsFile(&cfg, path) != nil || cfg.AIProvider.Model == "" {
		t.Fatal("missing evaluation provider configuration")
	}
	a := governanceTestApp(t)
	defer a.agentRT.engines.Close()
	a.cfg.AIProvider, a.cfg.Proxy = cfg.AIProvider, cfg.Proxy
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	titles := []string{"山间小屋", "海边清晨", "林间来信", "远行之路", "极限追逐", "午夜竞速"}
	for i, title := range titles {
		code := fmt.Sprintf("SYN-%03d", i+1)
		row, err := a.store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{TaskID: "taste", Path: filepath.Join(t.TempDir(), code+".mp4"), FileName: code + ".mp4", Number: code})
		if err != nil {
			t.Fatal(err)
		}
		favorite := i < 3
		runtime := 145
		if i < 4 {
			runtime = 78 + i
		}
		if err := a.store.PatchMovieUserPrefs(ctx, row.MovieID, contracts.PatchMovieInput{Favorite: &favorite, UserRatingSet: favorite, UserRating: 5, UserTitleSet: true, UserTitle: title, UserRuntimeMinutesSet: true, UserRuntimeMinutes: runtime}); err != nil {
			t.Fatal(err)
		}
	}
	var session string
	for i, question := range []string{"嗯，从影片库里面的影片分析一下我的爱好吧", "那就举一部库里的影片作为例子吧。"} {
		var text strings.Builder
		var reads, cards int
		var outcome string
		err := a.StreamAIChat(ctx, contracts.AIChatRequest{SessionID: session, Locale: "zh-CN", Messages: []contracts.AIChatMessage{{Role: "user", Content: question}}}, func(e contracts.AIChatSSEEvent) {
			session = e.SessionID
			switch e.Type {
			case "tool_call_result":
				if e.OK != nil && *e.OK && e.Evidence != nil && !e.Evidence.Failed {
					reads++
				}
			case "movie_cards":
				cards += len(e.Movies)
			case "text_delta":
				text.WriteString(e.Delta)
			case "message_done":
				outcome = e.Outcome.Status
			}
		})
		t.Logf("turn=%d reads=%d cards=%d outcome=%s answer=%s", i+1, reads, cards, outcome, text.String())
		if err != nil || outcome != "completed" || reads == 0 || text.Len() == 0 {
			t.Fatalf("incomplete answer: %v", err)
		}
		if i == 0 {
			if !strings.Contains(text.String(), "收藏") && !strings.Contains(text.String(), "分") {
				t.Fatal("analysis omitted both recorded preference signals")
			}
			if cards != 0 || strings.Contains(text.String(), "本地记录") || strings.Contains(text.String(), "SYN-") {
				t.Fatal("unrequested records shown")
			}
			for _, title := range titles {
				if strings.Contains(text.String(), title) {
					t.Fatal("unrequested title shown")
				}
			}
		} else if cards != 1 {
			t.Fatal("missing requested example")
		}
	}
}
