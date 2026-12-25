package scanner

import (
	"curated-backend/internal/library/moviecode"
	"testing"
)

// TestLTXNumber 验证版本、番号、分部三项信息互不覆盖。
func TestLTXNumber(t *testing.T) {
	for _, tt := range []struct {
		name, code string
		part       int
	}{
		{"LTX_DEMO-123.mp4", "DEMO-123", 0}, {"LTX_123.mp4", "LTX-123", 0},
		{"DEMO-123LTX2.mp4", "DEMO-123", 0}, {"DEMO-123-CD1-LTX.mp4", "DEMO-123", 1},
		{"LTX-123.mp4", "LTX-123", 0}, {"[ltx] DEMO-123.mp4", "DEMO-123", 0},
		{"DEMO-123A-LTX.mp4", "DEMO-123", 1}, {"FC2-PPV-1000004Ltx.mp4", "FC2-1000004", 0},
	} {
		if !moviecode.IsLTX(tt.name) || ExtractNumber(tt.name) != tt.code || moviecode.ExtractPartIndex(tt.name, tt.code) != tt.part {
			t.Errorf("unexpected version/number/part: %s %s", tt.name, ExtractNumber(tt.name))
		}
	}
	if moviecode.IsLTX(`LTX\DEMO-123.mp4`) {
		t.Error("directory matched")
	}
}
