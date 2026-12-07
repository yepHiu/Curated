package run

import (
	"encoding/json"
	"strings"

	"curated-backend/internal/agent/core"
)

const maxAnswerBytes = 64 * 1024

// proseNeedsReferences 检查自由文字是否需要改用结构化作品引用，不代替语义事实验证。
func proseNeedsReferences(text string, refs *core.AnswerRefStore) bool {
	if len(text) > maxAnswerBytes {
		return true
	}
	n := core.NormalizedAnswerText(text)
	if len(core.CatalogCodes(text)) > 0 || core.ContainsAnswerLink(text) {
		return true
	}
	for _, ref := range refs.All() {
		for _, key := range []string{"code", "title"} {
			value, _ := ref.Fields[key].(string)
			value = core.NormalizedAnswerText(strings.TrimSpace(value))
			if value != "" && (key == "code" || len([]rune(value)) >= 4) && strings.Contains(n, value) {
				return true
			}
		}
	}
	return false
}

// A user's exact text may be kept in a write draft; that does not make it a
// verified movie. Newly introduced code-shaped strings require a read record.
func writeHasUnsupportedCodes(args json.RawMessage, refs *core.AnswerRefStore, userText string) bool {
	allowed := map[string]bool{}
	for _, code := range core.CatalogCodes(userText) {
		allowed[code] = true
	}
	for _, ref := range refs.All() {
		if code, ok := ref.Fields["code"].(string); ok {
			allowed[core.CanonicalCode(code)] = true
		}
	}
	var values any
	if json.Unmarshal(args, &values) != nil {
		return true
	}
	var unsupported func(any) bool
	// 递归检查参数中的字符串，避免嵌套预览字段绕过番号检查。
	unsupported = func(v any) bool {
		switch value := v.(type) {
		case string:
			for _, code := range core.CatalogCodes(value) {
				if !allowed[code] {
					return true
				}
			}
		case map[string]any:
			for key, child := range value {
				// A local foreign key may itself look like a catalog code. The
				// write handler validates its target; it is not generated prose.
				if key == "movieId" {
					continue
				}
				if unsupported(child) {
					return true
				}
			}
		case []any:
			for _, child := range value {
				if unsupported(child) {
					return true
				}
			}
		}
		return false
	}
	return unsupported(values)
}

// rejectedAnswerResult 向模型返回固定的修正说明，避免把错误草稿发送给用户。
func rejectedAnswerResult() core.Result {
	return core.Result{Error: &core.ToolError{Code: "AI_ANSWER_REJECTED", Message: "Answer not published. Use current answerRefs with submit_answer alone; do not introduce unsupported movie facts."}}
}
