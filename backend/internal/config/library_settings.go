package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"go.uber.org/zap/zapcore"
)

const librarySettingsFileName = "library-config.cfg"

var librarySettingsWriteMu sync.Mutex

// DefaultLibrarySettingsPath returns library-config.cfg: release builds use
// <curatedDataRoot>/config/library-config.cfg; dev builds use repo-relative paths (same rules as defaultDatabasePath).
func DefaultLibrarySettingsPath() string {
	if root := curatedDataRoot(); root != "" {
		return filepath.Join(root, "config", librarySettingsFileName)
	}
	cwd, err := os.Getwd()
	if err == nil && filepath.Base(cwd) == "backend" {
		return filepath.FromSlash("../config/" + librarySettingsFileName)
	}
	return filepath.FromSlash("config/" + librarySettingsFileName)
}

// MergeLibrarySettingsFile reads library-config.cfg (if present) and applies recognized keys
// onto cfg. Unknown JSON keys are ignored for the in-memory struct; they are preserved on disk
// when using WriteLibrarySettingsMerge. If the file is missing or empty, cfg is unchanged.
func MergeLibrarySettingsFile(cfg *Config, path string) error {
	if cfg == nil {
		return errors.New("nil config")
	}
	path = filepath.Clean(path)
	m, err := ReadLibrarySettingsMap(path)
	if err != nil {
		return err
	}
	if v, ok := m["organizeLibrary"]; ok {
		b, err := parseJSONBool(v, "organizeLibrary")
		if err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
		cfg.OrganizeLibrary = b
	}
	if v, ok := m["autoLibraryWatch"]; ok {
		b, err := parseJSONBool(v, "autoLibraryWatch")
		if err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
		cfg.AutoLibraryWatch = b
	}
	if v, ok := m["autoActorProfileScrape"]; ok {
		b, err := parseJSONBool(v, "autoActorProfileScrape")
		if err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
		cfg.AutoActorProfileScrape = b
	}
	if v, ok := m["autoDownloadUpdates"]; ok {
		b, err := parseJSONBool(v, "autoDownloadUpdates")
		if err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
		cfg.AutoDownloadUpdates = b
	}
	if v, ok := m["launchAtLogin"]; ok {
		b, err := parseJSONBool(v, "launchAtLogin")
		if err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
		cfg.LaunchAtLogin = b
	}
	if v, ok := m["browserPluginEnabled"]; ok {
		b, err := parseJSONBool(v, "browserPluginEnabled")
		if err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
		cfg.BrowserPluginEnabled = b
	}
	if v, ok := m["discoveryEnabled"]; ok {
		b, err := parseJSONBool(v, "discoveryEnabled")
		if err != nil {
			return err
		}
		cfg.DiscoveryEnabled = &b
	}
	if v, ok := m["lanEnabled"]; ok {
		b, err := parseJSONBool(v, "lanEnabled")
		if err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
		cfg.LANEnabled = b
	}
	if v, ok := m["curatedFrameExportFormat"]; ok {
		s, err := parseJSONStringTrim(v)
		if err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
		cfg.CuratedFrameExportFormat = NormalizeCuratedFrameExportFormat(s)
	}
	if v, ok := m["curatedFrameExportMode"]; ok {
		s, err := parseJSONStringTrim(v)
		if err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
		cfg.CuratedFrameExportMode = NormalizeCuratedFrameExportMode(s)
	}
	if v, ok := m["defaultImportLibraryPathId"]; ok {
		s, err := parseJSONStringTrim(v)
		if err != nil {
			return fmt.Errorf("library settings %q: defaultImportLibraryPathId: %w", path, err)
		}
		cfg.DefaultImportLibraryPathID = s
	}
	if v, ok := m["backupDirectory"]; ok {
		s, err := parseJSONStringTrim(v)
		if err != nil {
			return fmt.Errorf("library settings %q: backupDirectory: %w", path, err)
		}
		cfg.BackupDirectory = s
	}
	if v, ok := m["comicLibraryEnabled"]; ok {
		b, err := parseJSONBool(v, "comicLibraryEnabled")
		if err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
		cfg.ComicLibraryEnabled = b
	}
	if v, ok := m["autoComicLibraryWatch"]; ok {
		b, err := parseJSONBool(v, "autoComicLibraryWatch")
		if err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
		cfg.AutoComicLibraryWatch = b
	}
	if v, ok := m["defaultComicImportLibraryPathId"]; ok {
		s, err := parseJSONStringTrim(v)
		if err != nil {
			return fmt.Errorf("library settings %q: defaultComicImportLibraryPathId: %w", path, err)
		}
		cfg.DefaultComicImportLibraryPathID = s
	}
	if v, ok := m["comicReader"]; ok {
		if err := parseComicReaderConfig(v, &cfg.ComicReader); err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
	}
	if v, ok := m["comicCache"]; ok {
		if err := parseComicCacheConfig(v, &cfg.ComicCache); err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
	}
	if v, ok := m["photoLibraryEnabled"]; ok {
		b, err := parseJSONBool(v, "photoLibraryEnabled")
		if err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
		cfg.PhotoLibraryEnabled = b
	}
	if v, ok := m["autoPhotoLibraryWatch"]; ok {
		b, err := parseJSONBool(v, "autoPhotoLibraryWatch")
		if err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
		cfg.AutoPhotoLibraryWatch = b
	}
	if v, ok := m["defaultPhotoImportLibraryPathId"]; ok {
		s, err := parseJSONStringTrim(v)
		if err != nil {
			return fmt.Errorf("library settings %q: defaultPhotoImportLibraryPathId: %w", path, err)
		}
		cfg.DefaultPhotoImportLibraryPathID = s
	}
	if v, ok := m["photoViewer"]; ok {
		if err := parsePhotoViewerConfig(v, &cfg.PhotoViewer); err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
	}
	if v, ok := m["photoCache"]; ok {
		if err := parsePhotoCacheConfig(v, &cfg.PhotoCache); err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
	}
	if v, ok := m["metadataMovieProvider"]; ok {
		s, err := parseJSONStringTrim(v)
		if err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
		cfg.MetadataMovieProvider = s
	}
	if v, ok := m["metadataMovieProviderChain"]; ok {
		chain, err := parseJSONStringSlice(v)
		if err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
		cfg.MetadataMovieProviderChain = chain
	}
	if v, ok := m["metadataMovieScrapeMode"]; ok {
		s, err := parseJSONStringTrim(v)
		if err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "auto", "specified", "chain":
			cfg.MetadataMovieScrapeMode = strings.ToLower(strings.TrimSpace(s))
		}
	}
	if v, ok := m["metadataMovieStrategy"]; ok {
		s, err := parseJSONStringTrim(v)
		if err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "auto-global", "auto-cn-friendly", "custom-chain", "specified":
			cfg.MetadataMovieStrategy = strings.ToLower(strings.TrimSpace(s))
		}
	}
	if v, ok := m["proxy"]; ok {
		if err := parseProxyConfig(v, &cfg.Proxy); err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
	}
	if v, ok := m["subtitleProvider"]; ok {
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if err = json.Unmarshal(raw, &cfg.SubtitleProvider); err != nil {
			return err
		}
		if err = cfg.SubtitleProvider.Validate(); err != nil {
			return err
		}
	}
	if v, ok := m["aiProvider"]; ok {
		if m, ok := v.(map[string]any); ok {
			if raw, exists := m["alternatives"]; exists {
				entries, ok := raw.([]any)
				if !ok {
					return fmt.Errorf("aiProvider.alternatives: expected array")
				}
				profiles := make([]AIProviderConfig, len(entries))
				for i, item := range entries {
					if err := parseAIProviderConfig(item, &profiles[i]); err != nil {
						return fmt.Errorf("aiProvider.alternatives[%d]: %w", i, err)
					}
					if profiles[i].BaseURL == "" || profiles[i].Model == "" {
						return fmt.Errorf("aiProvider.alternatives[%d]: baseUrl and model are required", i)
					}
				}
				cfg.AIProviderAlternatives = profiles
			}
		}
		if err := parseAIProviderConfig(v, &cfg.AIProvider); err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
	}
	if v, ok := m["aiGovernance"]; ok {
		value := DefaultAIGovernance()
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &value); err != nil {
			return fmt.Errorf("aiGovernance: %w", err)
		}
		if err := value.Validate(); err != nil {
			return err
		}
		cfg.AIGovernance = &value
	}
	if v, ok := m["mcp"]; ok {
		value := DefaultMCPConfig()
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &value); err != nil {
			return fmt.Errorf("mcp: %w", err)
		}
		if value.MaxWritesPerMinute == 0 {
			value.MaxWritesPerMinute = DefaultMCPWritesPerMin
		}
		if value.MaxWritesPerBatch == 0 {
			value.MaxWritesPerBatch = DefaultMCPWritesPerBatch
		}
		value.ClampWriteLimits()
		if err := value.Validate(); err != nil {
			return fmt.Errorf("mcp: %w", err)
		}
		cfg.MCP = &value
	}
	if v, ok := m["logDir"]; ok {
		s, err := parseJSONStringTrim(v)
		if err != nil {
			return fmt.Errorf("library settings %q: logDir: %w", path, err)
		}
		cfg.LogDir = ResolveLogDir(s)
	}
	if v, ok := m["logFilePrefix"]; ok {
		s, err := parseJSONStringTrim(v)
		if err != nil {
			return fmt.Errorf("library settings %q: logFilePrefix: %w", path, err)
		}
		cfg.LogFilePrefix = s
	}
	if v, ok := m["logMaxAgeDays"]; ok {
		n, err := parseJSONIntNonNegative(v, "logMaxAgeDays")
		if err != nil {
			return fmt.Errorf("library settings %q: %w", path, err)
		}
		cfg.LogMaxAgeDays = n
	}
	if v, ok := m["logLevel"]; ok {
		s, err := parseJSONStringTrim(v)
		if err != nil {
			return fmt.Errorf("library settings %q: logLevel: %w", path, err)
		}
		if s != "" {
			var zl zapcore.Level
			if err := zl.UnmarshalText([]byte(s)); err != nil {
				return fmt.Errorf("library settings %q: invalid logLevel %q", path, s)
			}
			cfg.LogLevel = s
		}
	}
	if v, ok := m["player"]; ok {
		playerMap, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("library settings %q: player: expected object, got %T", path, v)
		}
		if pv, ok := playerMap["hardwareDecode"]; ok {
			b, err := parseJSONBool(pv, "player.hardwareDecode")
			if err != nil {
				return fmt.Errorf("library settings %q: %w", path, err)
			}
			cfg.Player.HardwareDecode = b
		}
		if pv, ok := playerMap["hardwareEncoder"]; ok {
			s, err := parseJSONStringTrim(pv)
			if err != nil {
				return fmt.Errorf("library settings %q: player.hardwareEncoder: %w", path, err)
			}
			cfg.Player.HardwareEncoder = NormalizeHardwareEncoderPreference(s)
		}
		if pv, ok := playerMap["nativePlayerPreset"]; ok {
			s, err := parseJSONStringTrim(pv)
			if err != nil {
				return fmt.Errorf("library settings %q: player.nativePlayerPreset: %w", path, err)
			}
			cfg.Player.NativePlayerPreset = NormalizeNativePlayerPreset(s)
		}
		if pv, ok := playerMap["nativePlayerEnabled"]; ok {
			b, err := parseJSONBool(pv, "player.nativePlayerEnabled")
			if err != nil {
				return fmt.Errorf("library settings %q: %w", path, err)
			}
			cfg.Player.NativePlayerEnabled = b
		}
		if pv, ok := playerMap["nativePlayerCommand"]; ok {
			s, err := parseJSONStringTrim(pv)
			if err != nil {
				return fmt.Errorf("library settings %q: player.nativePlayerCommand: %w", path, err)
			}
			if s != "" {
				cfg.Player.NativePlayerCommand = s
			}
		}
		if pv, ok := playerMap["streamPushEnabled"]; ok {
			b, err := parseJSONBool(pv, "player.streamPushEnabled")
			if err != nil {
				return fmt.Errorf("library settings %q: %w", path, err)
			}
			cfg.Player.StreamPushEnabled = b
		}
		if pv, ok := playerMap["forceStreamPush"]; ok {
			b, err := parseJSONBool(pv, "player.forceStreamPush")
			if err != nil {
				return fmt.Errorf("library settings %q: %w", path, err)
			}
			cfg.Player.ForceStreamPush = b
		}
		if pv, ok := playerMap["ffmpegCommand"]; ok {
			s, err := parseJSONStringTrim(pv)
			if err != nil {
				return fmt.Errorf("library settings %q: player.ffmpegCommand: %w", path, err)
			}
			if s != "" {
				cfg.Player.FFmpegCommand = s
			}
		}
		if pv, ok := playerMap["preferNativePlayer"]; ok {
			b, err := parseJSONBool(pv, "player.preferNativePlayer")
			if err != nil {
				return fmt.Errorf("library settings %q: %w", path, err)
			}
			cfg.Player.PreferNativePlayer = b
		}
		if pv, ok := playerMap["seekForwardStepSec"]; ok {
			n, err := parseJSONIntPositive(pv, "player.seekForwardStepSec")
			if err != nil {
				return fmt.Errorf("library settings %q: %w", path, err)
			}
			cfg.Player.SeekForwardStepSec = n
		}
		if pv, ok := playerMap["seekBackwardStepSec"]; ok {
			n, err := parseJSONIntPositive(pv, "player.seekBackwardStepSec")
			if err != nil {
				return fmt.Errorf("library settings %q: %w", path, err)
			}
			cfg.Player.SeekBackwardStepSec = n
		}
	}
	return nil
}

func parseJSONIntNonNegative(v any, key string) (int, error) {
	switch x := v.(type) {
	case float64:
		if x < 0 || x != float64(int(x)) {
			return 0, fmt.Errorf("%s: invalid number %v", key, x)
		}
		return int(x), nil
	case int:
		if x < 0 {
			return 0, fmt.Errorf("%s: invalid number %v", key, x)
		}
		return x, nil
	case json.Number:
		i64, err := x.Int64()
		if err != nil || i64 < 0 {
			return 0, fmt.Errorf("%s: invalid number %v", key, v)
		}
		return int(i64), nil
	default:
		return 0, fmt.Errorf("%s: unsupported type %T", key, v)
	}
}

func parseJSONIntPositive(v any, key string) (int, error) {
	n, err := parseJSONIntNonNegative(v, key)
	if err != nil {
		return 0, err
	}
	if n <= 0 {
		return 0, fmt.Errorf("%s: invalid number %v", key, v)
	}
	return n, nil
}

func parseJSONStringTrim(v any) (string, error) {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x), nil
	case nil:
		return "", nil
	case float64:
		// unlikely in hand-edited JSON; tolerate numeric as empty
		if x == 0 {
			return "", nil
		}
		return "", fmt.Errorf("metadataMovieProvider: invalid number %v", x)
	default:
		return "", fmt.Errorf("metadataMovieProvider: unsupported type %T", x)
	}
}

// parseJSONStringSlice parses a JSON value as []string, filtering out non-string elements.
func parseJSONStringSlice(v any) ([]string, error) {
	if v == nil {
		return nil, nil
	}
	switch x := v.(type) {
	case []any:
		out := make([]string, 0, len(x))
		for _, elem := range x {
			switch s := elem.(type) {
			case string:
				if trimmed := strings.TrimSpace(s); trimmed != "" {
					out = append(out, trimmed)
				}
			default:
				// skip non-string elements
			}
		}
		return out, nil
	case []string:
		out := make([]string, 0, len(x))
		for _, s := range x {
			if trimmed := strings.TrimSpace(s); trimmed != "" {
				out = append(out, trimmed)
			}
		}
		return out, nil
	default:
		return nil, fmt.Errorf("metadataMovieProviderChain: expected array of strings, got %T", v)
	}
}

// WriteLibrarySettingsMerge reads the existing JSON object (or starts empty), lets mutator update it,
// then writes atomically via a temp file + rename. Preserves unrelated keys for forward-compatible settings.
func WriteLibrarySettingsMerge(path string, mutator func(map[string]any) error) error {
	if mutator == nil {
		return errors.New("nil mutator")
	}
	librarySettingsWriteMu.Lock()
	defer librarySettingsWriteMu.Unlock()

	path = filepath.Clean(path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	m, err := ReadLibrarySettingsMap(path)
	if err != nil {
		return err
	}
	if err := mutator(m); err != nil {
		return err
	}

	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(filepath.Dir(path), "."+librarySettingsFileName+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return replaceLibrarySettingsFileAtomically(tmpName, path)
}

func replaceLibrarySettingsFileAtomically(tmpPath string, finalPath string) error {
	// Temp file is created in the same directory as finalPath, so cross-volume
	// os.Rename is not possible. On Windows, Rename fails if target exists,
	// so remove the target first.
	_ = os.Remove(finalPath)
	return os.Rename(tmpPath, finalPath)
}

// ReadLibrarySettingsMap reads host preferences, including keys preserved across library switches.
func ReadLibrarySettingsMap(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return make(map[string]any), nil
	}
	if err != nil {
		return nil, err
	}
	b = bytes.TrimSpace(b)
	if len(b) == 0 {
		return make(map[string]any), nil
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	if m == nil {
		return make(map[string]any), nil
	}
	return m, nil
}

func parseJSONBool(v any, key string) (bool, error) {
	switch x := v.(type) {
	case bool:
		return x, nil
	case string:
		switch x {
		case "true", "1":
			return true, nil
		case "false", "0":
			return false, nil
		default:
			return false, fmt.Errorf("%s: invalid string %q", key, x)
		}
	case float64:
		// JSON numbers unmarshaled into map[string]any
		if x == 0 {
			return false, nil
		}
		if x == 1 {
			return true, nil
		}
		return false, fmt.Errorf("%s: invalid number %v", key, x)
	default:
		return false, fmt.Errorf("%s: unsupported type %T", key, v)
	}
}

// parseAIProviderConfig parses a JSON object into AIProviderConfig.
func parseAIProviderConfig(v any, cfg *AIProviderConfig) error {
	if v == nil {
		return nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("aiProvider: expected object, got %T", v)
	}
	if value, ok := m["name"]; ok {
		name, err := parseJSONStringTrim(value)
		if err != nil {
			return fmt.Errorf("aiProvider.name: %w", err)
		}
		cfg.Name = name
	}
	if value, ok := m["contextWindow"]; ok {
		window, err := parseJSONIntNonNegative(value, "aiProvider.contextWindow")
		if err != nil {
			return err
		}
		if !ValidAIContextWindow(window) {
			return fmt.Errorf("aiProvider.contextWindow must be between %d and %d tokens", MinAIContextWindow, MaxAIContextWindow)
		}
		cfg.ContextWindow = window
	}
	if kind, ok := m["kind"]; ok {
		s, err := parseJSONStringTrim(kind)
		if err != nil {
			return fmt.Errorf("aiProvider.kind: %w", err)
		}
		if !ValidAIProviderKind(s) {
			return fmt.Errorf("aiProvider.kind: unsupported kind %q", s)
		}
		cfg.Kind = NormalizeAIProviderKind(s)
	}
	if url, ok := m["baseUrl"]; ok {
		s, err := parseJSONStringTrim(url)
		if err != nil {
			return fmt.Errorf("aiProvider.baseUrl: %w", err)
		}
		cfg.BaseURL = s
	}
	if apiKey, ok := m["apiKey"]; ok {
		s, err := parseJSONStringTrim(apiKey)
		if err != nil {
			return fmt.Errorf("aiProvider.apiKey: %w", err)
		}
		cfg.APIKey = s
	}
	if model, ok := m["model"]; ok {
		s, err := parseJSONStringTrim(model)
		if err != nil {
			return fmt.Errorf("aiProvider.model: %w", err)
		}
		cfg.Model = s
	}
	return nil
}

// parseProxyConfig parses a JSON object into ProxyConfig.
func parseProxyConfig(v any, cfg *ProxyConfig) error {
	if v == nil {
		return nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("proxy: expected object, got %T", v)
	}
	if mode, ok := m["mode"]; ok {
		s, err := parseJSONStringTrim(mode)
		if err != nil {
			return fmt.Errorf("proxy.mode: %w", err)
		}
		cfg.Mode = s
	} else {
		cfg.Mode = ""
	}
	if enabled, ok := m["enabled"]; ok {
		b, err := parseJSONBool(enabled, "proxy.enabled")
		if err != nil {
			return err
		}
		cfg.Enabled = b
	}
	if url, ok := m["url"]; ok {
		s, err := parseJSONStringTrim(url)
		if err != nil {
			return fmt.Errorf("proxy.url: %w", err)
		}
		cfg.URL = s
	}
	if username, ok := m["username"]; ok {
		s, err := parseJSONStringTrim(username)
		if err != nil {
			return fmt.Errorf("proxy.username: %w", err)
		}
		cfg.Username = s
	}
	if password, ok := m["password"]; ok {
		s, err := parseJSONStringTrim(password)
		if err != nil {
			return fmt.Errorf("proxy.password: %w", err)
		}
		cfg.Password = s
	}
	normalized, err := NormalizeProxy(*cfg)
	if err == nil {
		*cfg = normalized
	}
	return err
}
