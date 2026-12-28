package moviecode

import "testing"

func TestNormalizeForStorageID(t *testing.T) {
	t.Parallel()
	if got, want := NormalizeForStorageID("  ABC_123 "), "abc-123"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if got, want := NormalizeForStorageID("EBWH-287"), "ebwh-287"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestSeries(t *testing.T) {
	for code, want := range map[string]string{
		"SONE-001": "SONE", " start_002 ": "START", "AB12-CD1": "AB", "FC2-PPV-123": "FC2",
		"123-456": "", "ABC": "", "": "", "ABC.123": "",
	} {
		if got := Series(code); got != want {
			t.Errorf("Series(%q) = %q, want %q", code, got, want)
		}
	}
}
