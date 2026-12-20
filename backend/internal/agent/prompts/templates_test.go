package prompts

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
)

// TestTXTTemplatesRejectMissingVariables 确认缺失变量无法生成并发送不完整的内置提示词。
func TestTXTTemplatesRejectMissingVariables(t *testing.T) {
	for _, name := range []string{"action-source.txt", "translate-display.txt", "insights-narrative.txt"} {
		var out bytes.Buffer
		if err := promptTemplates.ExecuteTemplate(&out, name, map[string]string{}); err == nil {
			t.Errorf("%s accepted missing variables", name)
		}
	}
}

// TestTXTStaticPromptsPreserveRules 对照原内联文本，确保迁移未改变整理规则及探针。
func TestTXTStaticPromptsPreserveRules(t *testing.T) {
	vocabulary, classification := TopicVocabularyPrompt(), TopicClassificationPrompt()
	if vocabulary.Version != "topic-vocabulary-v5" || classification.Version != "topic-classification-v1" {
		t.Fatal("topic audit versions changed")
	}
	cases := []struct{ name, text, hash string }{
		{"topic-vocabulary.txt", vocabulary.Text, "260b36f261e69bb4e9a26a2feecd3062ab7a3e0cd1e31d168b9507e8b16e5d1f"},
		{"topic-classification.txt", classification.Text, "978671cc99f7ba26d825b8df914450db76e43dc10ccb3521ee9210fcbbd75acf"},
		{"provider-probe.txt", ProviderProbePrompt(), "34f22dd3f9172cb9d328266e996b8d46727e41171d05a4137bd59bb7fee0ee7c"},
	}
	for _, tc := range cases {
		if got := fmt.Sprintf("%x", sha256.Sum256([]byte(tc.text))); got != tc.hash {
			t.Errorf("%s: rules changed: %s", tc.name, got)
		}
	}
}

func TestBookMetadataPromptKeepsLibraryKind(t *testing.T) {
	photo := BookMetadataPrompt("photo", "zh-CN")
	comic := BookMetadataPrompt("comic", "ja")
	if !strings.Contains(photo, "Always return authors: [] and circles: []") || strings.Contains(photo, "This is the COMIC library") {
		t.Fatal("photo prompt has incorrect role scope")
	}
	if !strings.Contains(comic, "Always return models: [] and photographers: []") || strings.Contains(comic, "This is the PHOTO library") {
		t.Fatal("comic prompt has incorrect role scope")
	}
	if !strings.Contains(BookMetadataCorrectionPrompt("roles do not match book kind"), "roles do not match book kind") {
		t.Fatal("correction omits validation failure")
	}
}
