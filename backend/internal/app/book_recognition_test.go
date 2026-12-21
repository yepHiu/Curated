package app

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"curated-backend/internal/contracts"
	"curated-backend/internal/llm"
	"curated-backend/internal/storage"
)

// TestBookRecognitionParallelTitles 核对模型实际收到的并列题名与统计，不能披露其它书名或路径。
func TestBookRecognitionParallelTitles(t *testing.T) {
	ctx := context.Background()
	db, err := storage.NewSQLiteStore(filepath.Join(t.TempDir(), "books.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	a := &App{store: db, cfg: enabledAITestConfig(), comicLibraryEnabled: true}
	var id string
	for _, title := range []string{"[雨社 (青野)] private", "(C99) [雨社 (青野)] 雨の日 02｜雨天 02 [中文版]"} {
		book, err := db.UpsertComicBook(ctx, storage.ComicBookUpsert{Title: title, SourceFileName: title + ".zip", Location: "private/" + title + ".zip", PageCount: 1})
		if err != nil {
			t.Fatal(err)
		}
		id = book.ID
	}
	// 模拟 Provider，检查本书的输入边界与源片段校验。
	model := metadataCompleter(func(_ context.Context, messages []llm.ChatMessage, _ int) (string, error) {
		var data struct {
			LibraryHints       storage.BookRecognitionHints
			ParallelTitleParts []string
		}
		input := messages[1].Content
		if err := json.Unmarshal([]byte(input), &data); err != nil || data.LibraryHints.PrefixBooks != 2 || len(data.ParallelTitleParts) != 2 || data.ParallelTitleParts[1] != "雨天 02 [中文版]" || strings.Contains(input, "private") {
			t.Fatalf("unexpected input: %s", input)
		}
		return `{"cleanTitle":"雨の日 02","translatedTitle":"雨天 02","authors":[{"name":"青野","evidence":"[雨社 (青野)]"}]}`, nil
	})
	preview, err := a.runBookMetadataAction(ctx, model, contracts.AIActionRequest{ComicID: id, TargetLocale: "zh-CN"})
	if err != nil || preview.ProposedText != "雨天 02" || preview.ConfirmToken == "" {
		t.Fatalf("unexpected preview: %+v, %v", preview, err)
	}
}
