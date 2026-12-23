package playback

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"curated-backend/internal/executil"
)

func TestIntelProfiles(t *testing.T) {
	const device = "/dev/dri/renderD129"
	for _, test := range []struct {
		platform, preference, expected, init, filter string
		attempts                                     int
	}{
		{"windows", "qsv", "h264_qsv", "d3d11va=igpu:,vendor_id=0x8086", "vpp_qsv=format=nv12", 2},
		{"linux", "auto", "h264_qsv", "vaapi=va:" + device, "vpp_qsv=format=nv12", 3},
		{"linux", "vaapi", "h264_vaapi", "vaapi=va:" + device, "scale_vaapi=format=nv12", 3},
	} {
		t.Run(test.platform+"-"+test.preference, func(t *testing.T) {
			specs := linuxIntelSpecs(device)
			if test.platform == "windows" {
				specs = platformEncoderSpecs("windows")
			}
			zero := 0.0
			cfg := Config{HardwareDecode: true, HardwareEncoder: test.preference}
			opts := buildProfileOptions{RemuxInputSeekSec: &zero, PreferredProfile: "h264_qsv"}
			profiles := buildProfilesWithEncoders(cfg, "x.mkv", hlsSegmentPattern, "index.m3u8", opts, specs)
			attempts := expandEncoderAttempts(profiles)
			if attempts[0].Name != "remux_copy" || attempts[1].Name != test.expected || attempts[len(attempts)-1].Name != "libx264" {
				t.Fatalf("wrong candidate order: %#v", attempts)
			}
			for _, p := range []transcodeProfile{attempts[0], attempts[len(attempts)-1]} {
				if slices.Contains(p.Args, "-init_hw_device") || slices.Contains(p.Args, "-hwaccel") {
					t.Fatalf("device leaked to %q", p.Name)
				}
			}
			for i := 1; i <= test.attempts; i++ {
				p := attempts[i]
				if p.Name != test.expected || !slices.Contains(p.Args, test.init) || slices.Contains(p.Args, "yuv420p") || slices.Index(p.Args, test.init) > slices.Index(p.Args, "-i") {
					t.Fatal(p)
				}
				if p.Name == "h264_qsv" && !strings.Contains(strings.Join(p.Args, " "), "-forced_idr 1") {
					t.Fatal(p)
				}
			}
			if !slices.Contains(attempts[1].Args, test.filter) || slices.Contains(attempts[test.attempts].Args, "-hwaccel") {
				t.Fatalf("wrong hardware/software decode split: %+v", attempts)
			}
			if test.platform == "linux" && !strings.Contains(strings.Join(attempts[2].Args, " "), "-hwaccel vaapi -hwaccel_device va") {
				t.Fatal(attempts[2])
			}
			for _, s := range specs {
				if s.Name == test.expected {
					probe := encoderProbeArgs(s)
					if !slices.Contains(probe, s.UploadFilter) || !slices.Contains(probe, test.init) || !slices.Contains(probe, s.Name) {
						t.Fatal(probe)
					}
				}
			}
			opts.EncoderAvailability = map[string]bool{}
			if got := buildProfilesWithEncoders(cfg, "x.mkv", hlsSegmentPattern, "index.m3u8", opts, specs); len(got) != 2 || got[1].Name != "libx264" {
				t.Fatal(got)
			}
		})
	}
}

func TestIntelDeviceSelectionFailsClosed(t *testing.T) {
	for _, node := range []string{"/tmp/renderD128", "/dev/dri/card0", "/dev/dri/renderD128,foo", "/dev/dri/../renderD128"} {
		t.Setenv("CURATED_INTEL_RENDER_NODE", node)
		if specs := linuxIntelSpecs(intelRenderNode()); len(specs) != 0 {
			t.Fatal(specs)
		}
	}
}

func TestEncoderStatusHotReload(t *testing.T) {
	m := New(Config{})
	t.Cleanup(m.Close)
	if m.EncoderStatus().State != "disabled" {
		t.Fatal(m.EncoderStatus())
	}
	m.probeEncoder = func(_ context.Context, _ string, spec hwEncoderProfileSpec) bool { return true }
	cfg := Config{Enabled: true, HardwareDecode: true, FFmpegCommand: "fake-ffmpeg"}
	m.SetConfig(cfg)
	if result := m.encoderAvailabilitySnapshot(resolveFFmpegCommand(cfg.FFmpegCommand), time.Second); result == nil {
		t.Fatal("probe unfinished")
	}
	status := m.EncoderStatus()
	if len(hardwareEncoderSpecs()) > 0 && (status.State != "ready" || len(status.Available) != len(hardwareEncoderSpecs())) {
		t.Fatal(status)
	}
	cfg.HardwareEncoder = "software"
	m.SetConfig(cfg)
	if m.EncoderStatus().State != "disabled" {
		t.Fatal(m.EncoderStatus())
	}
	m.probeEncoder = func(_ context.Context, _ string, spec hwEncoderProfileSpec) bool { return false }
	cfg.HardwareEncoder = "auto"
	m.SetConfig(cfg)
	m.encoderAvailabilitySnapshot(resolveFFmpegCommand(cfg.FFmpegCommand), time.Second)
	if got := m.EncoderStatus(); got.State != "unavailable" && got.State != "no_device" {
		t.Fatal(got)
	}
}

// Explicitly require real hardware when running this test on an Intel host.
func TestIntelHLSOnDevice(t *testing.T) {
	encoder := os.Getenv("CURATED_TEST_INTEL")
	if encoder == "" {
		t.Skip("set CURATED_TEST_INTEL=qsv or vaapi on an Intel Server")
	}
	if encoder != "qsv" && encoder != "vaapi" {
		t.Fatal("invalid encoder")
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "source.mp4")
	ffmpeg := resolveFFmpegCommand("ffmpeg")
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	if output, err := executil.CommandContext(ctx, ffmpeg, "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=640x360:rate=24", "-t", "12", "-c:v", "libx264", "-preset", "ultrafast", source).CombinedOutput(); err != nil {
		t.Fatalf("fixture: %v %s", err, output)
	}
	m := New(Config{Enabled: true, HardwareDecode: true, HardwareEncoder: encoder, SessionRoot: dir, FFmpegCommand: ffmpeg})
	defer m.Close()
	for _, start := range []float64{0, 4} {
		s, err := m.StartHLSSession(ctx, "test", source, StartHLSSessionOptions{StartPositionSec: start, SourceVideoCodec: "h264"})
		if err != nil {
			t.Fatal(err)
		}
		if s.ProfileName != "h264_"+encoder || s.StartPositionSec != start {
			t.Fatal(s)
		}
		list, err := os.ReadFile(s.PlaylistPath)
		if err != nil || !strings.Contains(string(list), "#EXTINF:2.") {
			t.Fatalf("first GOP: %v %s", err, list)
		}
		if output, err := executil.CommandContext(ctx, ffmpeg, "-v", "error", "-xerror", "-i", s.PlaylistPath, "-frames:v", "3", "-f", "null", "-").CombinedOutput(); err != nil {
			t.Fatalf("decode: %v %s", err, output)
		}
		if err := m.DeleteSession(s.ID); err != nil {
			t.Fatal(err)
		}
	}
}
