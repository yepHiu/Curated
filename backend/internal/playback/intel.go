package playback

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Select only an accessible Intel render node. Containers may expose a single
// node, with an index different from the first adapter on the host.
func intelRenderNode() string {
	nodes, _ := filepath.Glob("/dev/dri/renderD[0-9]*")
	if pinned := strings.TrimSpace(os.Getenv("CURATED_INTEL_RENDER_NODE")); pinned != "" {
		nodes = []string{pinned}
	}
	for _, node := range nodes {
		name := filepath.Base(node)
		if !strings.HasPrefix(name, "renderD") || node != "/dev/dri/"+name {
			continue
		}
		if _, err := strconv.ParseUint(strings.TrimPrefix(name, "renderD"), 10, 32); err != nil {
			continue
		}
		vendor, err := os.ReadFile(filepath.Join("/sys/class/drm", name, "device/vendor"))
		if err != nil || strings.TrimSpace(string(vendor)) != "0x8086" {
			continue
		}
		info, err := os.Lstat(node)
		if err != nil || info.Mode()&os.ModeCharDevice == 0 {
			continue
		}
		f, err := os.OpenFile(node, os.O_RDWR, 0)
		if err != nil {
			continue
		}
		f.Close()
		return node
	}
	return ""
}

func intelQSVSpec(node string) hwEncoderProfileSpec {
	// On Windows choose an Intel D3D11 adapter even on hybrid systems. Linux
	// derives QSV from the same VA display used by the VAAPI fallback.
	device := []string{"-init_hw_device", "d3d11va=igpu:,vendor_id=0x8086", "-init_hw_device", "qsv=qs@igpu"}
	encoder := []string{"-c:v", "h264_qsv", "-preset", "fast", "-global_quality", "24"}
	if node != "" {
		device = []string{"-init_hw_device", "vaapi=va:" + node, "-init_hw_device", "qsv=qs@va"}
		// Debian's free iHD driver exposes low-power H.264 with CQP, not ICQ.
		encoder = []string{"-c:v", "h264_qsv", "-low_power", "1", "-q:v", "24"}
	}
	// FFmpeg QSV otherwise publishes a single long GOP despite force_key_frames.
	encoder = append(encoder, "-forced_idr", "1")
	return hwEncoderProfileSpec{
		Name:           "h264_qsv",
		DeviceArgs:     device,
		InputArgs:      []string{"-hwaccel", "qsv", "-hwaccel_device", "qs", "-hwaccel_output_format", "qsv"},
		HardwareFilter: "vpp_qsv=format=nv12",
		UploadFilter:   "format=nv12",
		EncoderArgs:    encoder,
	}
}

func linuxIntelSpecs(node string) []hwEncoderProfileSpec {
	if node == "" {
		return nil
	}
	transfer := []string{"-hwaccel", "vaapi", "-hwaccel_device", "va"}
	qsv := intelQSVSpec(node)
	qsv.TransferArgs = transfer
	return []hwEncoderProfileSpec{qsv, {
		TransferArgs:   transfer,
		Name:           "h264_vaapi",
		DeviceArgs:     []string{"-init_hw_device", "vaapi=va:" + node, "-filter_hw_device", "va"},
		InputArgs:      []string{"-hwaccel", "vaapi", "-hwaccel_device", "va", "-hwaccel_output_format", "vaapi"},
		HardwareFilter: "scale_vaapi=format=nv12",
		UploadFilter:   "format=nv12,hwupload",
		EncoderArgs:    []string{"-c:v", "h264_vaapi", "-qp", "24"},
	}}
}

// Expand only after ranking so all variants respect the encoder preference.
func expandEncoderAttempts(profiles []transcodeProfile) []transcodeProfile {
	var attempts []transcodeProfile
	for _, profile := range profiles {
		attempts = append(attempts, profile)
		for _, args := range profile.AlternateArgs {
			profile.Args = args
			attempts = append(attempts, profile)
		}
	}
	return attempts
}
