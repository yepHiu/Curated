package playback

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"curated-backend/internal/executil"
)

// ffmpegBurstSupport 按命令缓存是否支持 -readrate_initial_burst。
var ffmpegBurstSupport sync.Map

// ffmpegSupportsInitialBurst 判断这个 FFmpeg 是否至少为 6.1。探测失败时不附加新参数。
func ffmpegSupportsInitialBurst(command string) bool {
	command = strings.TrimSpace(command)
	if command == "" {
		command = "ffmpeg"
	}
	if cached, ok := ffmpegBurstSupport.Load(command); ok {
		supported, _ := cached.(bool)
		return supported
	}
	supported := ffmpegVersionSupportsInitialBurst(readFFmpegVersion(command))
	ffmpegBurstSupport.Store(command, supported)
	return supported
}

// readFFmpegVersion 读取 ffmpeg -version 的文本。失败时返回空字符串。
func readFFmpegVersion(command string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	output, err := executil.CommandContext(ctx, command, "-version").Output()
	if err != nil {
		return ""
	}
	return string(output)
}

// ffmpegVersionSupportsInitialBurst 根据版本文本判断能否使用读取突发。
func ffmpegVersionSupportsInitialBurst(output string) bool {
	major, minor, ok := parseFFmpegVersion(output)
	if !ok {
		return false
	}
	return major > 6 || (major == 6 && minor >= 1)
}

// parseFFmpegVersion 从 ffmpeg -version 中取出主版本和次版本。
func parseFFmpegVersion(output string) (int, int, bool) {
	index := strings.Index(strings.ToLower(output), "version")
	if index < 0 {
		return 0, 0, false
	}
	rest := strings.TrimSpace(output[index+len("version"):])
	rest = strings.TrimPrefix(rest, "n")
	rest = strings.TrimPrefix(rest, "N")
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return 0, 0, false
	}
	number := fields[0]
	if cut := strings.IndexAny(number, "-+"); cut >= 0 {
		number = number[:cut]
	}
	parts := strings.Split(number, ".")
	if len(parts) < 2 {
		return 0, 0, false
	}
	major, majorErr := strconv.Atoi(parts[0])
	minor, minorErr := strconv.Atoi(parts[1])
	if majorErr != nil || minorErr != nil {
		return 0, 0, false
	}
	return major, minor, true
}
