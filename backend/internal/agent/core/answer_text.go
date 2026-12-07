package core

import (
	"html"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// This detector is a supplementary guard, not a proof of arbitrary prose.
// Concrete movie facts are published only by the structured renderer.
var catalogCodePattern = regexp.MustCompile(`(?i)\b(?:fc2[- _]?(?:ppv[- _]?)?[0-9]{3,10}|[a-z]{2,12}[- _]?[0-9]{2,8}(?:[- _](?:cd)?[0-9]{1,4})?|[0-9]{6}[- _][0-9]{2,4})\b`)
var answerLinkPattern = regexp.MustCompile(`(?i)(?:https?://|www\.|\]\s*\(|<\s*/?\s*[a-z]|ref_[a-z0-9_]+|/api/library/movies/)`)

// Some compatible providers emit their DSML tool envelope as content.
// Recognize the marker only. Arguments in prose never enter the gateway.
var textToolEnvelope = regexp.MustCompile(`<\|{1,2}dsml\|{1,2}(?:tool_calls|function_calls)\s*>`)

func HasTextToolEnvelope(text string) bool {
	return textToolEnvelope.MatchString(strings.ToLower(norm.NFKC.String(text)))
}

// NormalizedAnswerText 统一全角、HTML 实体与常见排版形式，避免简单格式绕过检查。
func NormalizedAnswerText(text string) string {
	text = norm.NFKC.String(html.UnescapeString(text))
	// 逐字符统一用于检测的文本；保留原始资料供最终展示。
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) || r == '*' || r == '`' || r == '\\' {
			return -1
		}
		switch r {
		case '‐', '‑', '‒', '–', '—', '−':
			return '-'
		}
		return unicode.ToLower(r)
	}, text)
}

// CanonicalCode 为校验比较移除编号分隔符，不据此合并不同来源记录。
func CanonicalCode(text string) string {
	// 逐字符统一用于检测的文本；保留原始资料供最终展示。
	return strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || unicode.IsSpace(r) {
			return -1
		}
		return r
	}, NormalizedAnswerText(text))
}

// CatalogCodes returns normalized identifiers for comparison within a source record.
func CatalogCodes(text string) []string {
	codes := catalogCodePattern.FindAllString(NormalizedAnswerText(text), -1)
	for i := range codes {
		codes[i] = CanonicalCode(codes[i])
	}
	return codes
}

func ContainsAnswerLink(text string) bool {
	return answerLinkPattern.MatchString(NormalizedAnswerText(text))
}

const maxAnswerBytes = 64 * 1024

// ProseNeedsReferences 检查自由文字是否需要改用结构化作品引用，不代替语义事实验证。
func ProseNeedsReferences(text string, refs *AnswerRefStore) bool {
	if len(text) > maxAnswerBytes {
		return true
	}
	n := NormalizedAnswerText(text)
	if len(CatalogCodes(text)) > 0 || ContainsAnswerLink(text) {
		return true
	}
	for _, ref := range refs.All() {
		for _, key := range []string{"code", "title"} {
			value, _ := ref.Fields[key].(string)
			value = NormalizedAnswerText(strings.TrimSpace(value))
			if value != "" && (key == "code" || len([]rune(value)) >= 4) && strings.Contains(n, value) {
				return true
			}
		}
	}
	return false
}
