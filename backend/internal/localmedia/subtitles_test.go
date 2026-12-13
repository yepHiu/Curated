package localmedia

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLocalSubtitleTracks(t *testing.T) {
	ctx, s, lib := localFixture(t, t.TempDir())
	root := lib.Roots[0]
	put := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	sub := "1\n00:00:00,000 --> 00:00:02,000\nText"
	put("Trip.mp4", "video")
	put("Trip.zh-CN.srt", sub)
	put("Trip.en.vtt", "WEBVTT\n\n00:00:00.000 --> 00:00:02.000\nEnglish")
	put("Trip.ja.vtt", sub)
	put("Trip.en.exe.srt", sub)
	put("Trip2.fr.srt", sub)
	_ = os.Symlink("Trip.zh-CN.srt", filepath.Join(root, "Trip.it.srt"))
	if err := s.scan(lib); err != nil {
		t.Fatal(err)
	}
	items, _, err := s.store.LocalMovies(ctx, lib.ID, "", 1, 0)
	if err != nil || !items[0].HasSubtitle {
		t.Fatal(items, err)
	}
	tracks, err := s.Subtitles(ctx, lib.ID, items[0].ID)
	if err != nil || len(tracks) != 2 || tracks[0].Language != "en" || tracks[1].Language != "zh-CN" {
		t.Fatal(tracks, err)
	}
	for _, lang := range []string{"da", "de", "es", "fi", "fr", "ja", "nl", "pl", "pt"} {
		put("Trip."+lang+".srt", sub)
	}
	tracks, err = s.Subtitles(ctx, lib.ID, items[0].ID)
	if err != nil || len(tracks) > maxTracks || len(tracks) < 7 {
		t.Fatal(tracks, err)
	}
}
