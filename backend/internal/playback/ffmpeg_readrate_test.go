package playback

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFFmpegVersionSupportsInitialBurst(t *testing.T) {
	cases := []struct {
		output string
		want   bool
	}{
		{"ffmpeg version 6.1.1 Copyright", true},
		{"ffmpeg version n6.1 Copyright", true},
		{"ffmpeg version 7.0 Copyright", true},
		{"ffmpeg version 6.0.1 Copyright", false},
		{"ffmpeg version 5.1.4-0ubuntu", false},
		{"ffmpeg version N-11111-gabcdef", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := ffmpegVersionSupportsInitialBurst(tc.output); got != tc.want {
			t.Fatalf("output %q support=%v want %v", tc.output, got, tc.want)
		}
	}
}

func TestBuildHLSInputPrefixAddsBurstOnlyWhenAllowed(t *testing.T) {
	withBurst := strings.Join(buildHLSInputPrefix("2.5", true), " ")
	if !strings.Contains(withBurst, "-readrate 2.5") || !strings.Contains(withBurst, "-readrate_initial_burst 4") {
		t.Fatalf("burst prefix = %q", withBurst)
	}
	withoutBurst := strings.Join(buildHLSInputPrefix("1.5", false), " ")
	if !strings.Contains(withoutBurst, "-readrate 1.5") || strings.Contains(withoutBurst, "-readrate_initial_burst") {
		t.Fatalf("plain prefix = %q", withoutBurst)
	}
	if strings.Contains(strings.Join(buildHLSInputPrefix("", true), " "), "-readrate") {
		t.Fatal("empty read rate must not add burst")
	}
}

func TestProbeRemuxStartKeyframeSkipsTranscode(t *testing.T) {
	calls := 0
	restore := probeKeyframeAtOrBeforeFunc
	probeKeyframeAtOrBeforeFunc = func(ctx context.Context, sourcePath string, ffmpegCommand string, targetSec float64, windowSec float64) (float64, bool) {
		calls++
		return 11, true
	}
	defer func() { probeKeyframeAtOrBeforeFunc = restore }()

	skipped := probeRemuxStartKeyframe(context.Background(), Config{}, "movie.mkv", StartHLSSessionOptions{
		StartPositionSec: 40,
		PreferRemux:      false,
		SourceVideoCodec: "h264",
		SourceAudioCodec: "aac",
	})
	if skipped != nil || calls != 0 {
		t.Fatalf("transcode probed keyframe: calls=%d seek=%v", calls, skipped)
	}
	probed := probeRemuxStartKeyframe(context.Background(), Config{}, "movie.mkv", StartHLSSessionOptions{
		StartPositionSec: 40,
		PreferRemux:      true,
		SourceVideoCodec: "h264",
		SourceAudioCodec: "aac",
	})
	if calls != 1 || probed == nil || *probed != 11 {
		t.Fatalf("remux probe calls=%d seek=%v", calls, probed)
	}
}

func TestWaitForFileStopsWhenContextCancels(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)
	started := time.Now()
	err := waitForFile(ctx, filepath.Join(t.TempDir(), "missing"), 5*time.Second)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
	if elapsed := time.Since(started); elapsed > 200*time.Millisecond {
		t.Fatalf("cancel waited %s", elapsed)
	}
}
