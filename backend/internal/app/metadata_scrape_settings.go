package app

import (
	"fmt"
	"strings"

	"curated-backend/internal/config"
	"curated-backend/internal/scraper"
	"curated-backend/internal/scraper/metatube"
)

// MetadataMovieProvider returns the persisted single-provider name for settings UI (not chain[0]).
// Effective scrape provider is chosen by movieScrapeOptionsForRun using MetadataMovieScrapeMode.
func (a *App) MetadataMovieProvider() string {
	a.metadataMovieMu.RLock()
	defer a.metadataMovieMu.RUnlock()
	return strings.TrimSpace(a.cfg.MetadataMovieProvider)
}

func (a *App) effectiveMetadataMovieScrapeModeLocked() string {
	m := strings.TrimSpace(strings.ToLower(a.cfg.MetadataMovieScrapeMode))
	if m == "auto" || m == "specified" || m == "chain" {
		return m
	}
	if len(a.metadataMovieProviderChain) > 0 {
		return "chain"
	}
	if strings.TrimSpace(a.cfg.MetadataMovieProvider) != "" {
		return "specified"
	}
	return "auto"
}

// MetadataMovieScrapeMode returns auto | specified | chain for API/settings UI.
func (a *App) MetadataMovieScrapeMode() string {
	a.metadataMovieMu.RLock()
	defer a.metadataMovieMu.RUnlock()
	return a.effectiveMetadataMovieScrapeModeLocked()
}

// MetadataMovieStrategy returns the active provider scheduling strategy for settings UI.
func (a *App) MetadataMovieStrategy() string {
	a.metadataMovieMu.RLock()
	defer a.metadataMovieMu.RUnlock()
	strategy := strings.TrimSpace(strings.ToLower(a.cfg.MetadataMovieStrategy))
	switch strategy {
	case "auto-global", "auto-cn-friendly", "custom-chain", "specified":
		return strategy
	default:
		mode := a.effectiveMetadataMovieScrapeModeLocked()
		switch mode {
		case "chain":
			return "custom-chain"
		case "specified":
			return "specified"
		default:
			return "auto-cn-friendly"
		}
	}
}

// movieScrapeOptionsForRun 将设置映射为运行策略，并区分自动生成链与用户自定义链。
func (a *App) movieScrapeOptionsForRun() scraper.MovieScrapeOptions {
	a.metadataMovieMu.RLock()
	defer a.metadataMovieMu.RUnlock()
	if ms, ok := a.scraper.(*metatube.Service); ok {
		switch strings.TrimSpace(strings.ToLower(a.cfg.MetadataMovieStrategy)) {
		case "auto-cn-friendly":
			return scraper.MovieScrapeOptions{ProviderChain: ms.PreferredMovieProviderChain("auto-cn-friendly"), Automatic: true}
		case "auto-global":
			return scraper.MovieScrapeOptions{}
		case "custom-chain":
			ch := make([]string, len(a.metadataMovieProviderChain))
			copy(ch, a.metadataMovieProviderChain)
			return scraper.MovieScrapeOptions{ProviderChain: ch}
		case "specified":
			return scraper.MovieScrapeOptions{Provider: strings.TrimSpace(a.cfg.MetadataMovieProvider)}
		}
	}
	mode := a.effectiveMetadataMovieScrapeModeLocked()
	switch mode {
	case "chain":
		ch := make([]string, len(a.metadataMovieProviderChain))
		copy(ch, a.metadataMovieProviderChain)
		return scraper.MovieScrapeOptions{Provider: "", ProviderChain: ch}
	case "specified":
		return scraper.MovieScrapeOptions{Provider: strings.TrimSpace(a.cfg.MetadataMovieProvider), ProviderChain: nil}
	default:
		return scraper.MovieScrapeOptions{Provider: "", ProviderChain: nil}
	}
}

// MetadataMovieProviderChain returns the ordered list of providers to try in sequence.
// Empty slice means "auto" (all sources).
func (a *App) MetadataMovieProviderChain() []string {
	a.metadataMovieMu.RLock()
	defer a.metadataMovieMu.RUnlock()
	out := make([]string, len(a.metadataMovieProviderChain))
	copy(out, a.metadataMovieProviderChain)
	return out
}

// SetMetadataMovieProvider persists the single provider and sets scrape mode to auto or specified.
// Does not remove metadataMovieProviderChain from disk so users can switch back to chain mode without re-entering the list.
func (a *App) SetMetadataMovieProvider(name string) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	trimmed := strings.TrimSpace(name)
	mode := "auto"
	if trimmed != "" {
		mode = "specified"
	}
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["metadataMovieProvider"] = trimmed
		m["metadataMovieScrapeMode"] = mode
		return nil
	}); err != nil {
		return err
	}
	a.metadataMovieMu.Lock()
	a.cfg.MetadataMovieProvider = trimmed
	a.cfg.MetadataMovieScrapeMode = mode
	a.metadataMovieMu.Unlock()
	return nil
}

// SetMetadataMovieProviderChain persists the ordered provider list to library-config.cfg and updates memory.
// Empty slice means "auto". Also clears the single provider field.
func (a *App) SetMetadataMovieProviderChain(chain []string) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	// Filter and trim
	filtered := make([]string, 0, len(chain))
	for _, p := range chain {
		if s := strings.TrimSpace(p); s != "" {
			filtered = append(filtered, s)
		}
	}
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		if len(filtered) == 0 {
			delete(m, "metadataMovieProviderChain")
			delete(m, "metadataMovieProvider")
			m["metadataMovieScrapeMode"] = "auto"
		} else {
			m["metadataMovieProviderChain"] = filtered
			delete(m, "metadataMovieProvider")
			m["metadataMovieScrapeMode"] = "chain"
		}
		return nil
	}); err != nil {
		return err
	}
	a.metadataMovieMu.Lock()
	a.metadataMovieProviderChain = filtered
	a.cfg.MetadataMovieProviderChain = filtered
	if len(filtered) == 0 {
		a.cfg.MetadataMovieProvider = ""
		a.cfg.MetadataMovieScrapeMode = "auto"
	} else {
		a.cfg.MetadataMovieProvider = ""
		a.cfg.MetadataMovieScrapeMode = "chain"
	}
	a.metadataMovieMu.Unlock()
	return nil
}

// SetMetadataMovieScrapeMode persists auto | specified | chain without changing saved provider or chain lists.
func (a *App) SetMetadataMovieScrapeMode(mode string) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	normalized := strings.TrimSpace(strings.ToLower(mode))
	if normalized != "auto" && normalized != "specified" && normalized != "chain" {
		return fmt.Errorf("invalid metadataMovieScrapeMode %q", mode)
	}
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["metadataMovieScrapeMode"] = normalized
		return nil
	}); err != nil {
		return err
	}
	a.metadataMovieMu.Lock()
	a.cfg.MetadataMovieScrapeMode = normalized
	a.metadataMovieMu.Unlock()
	return nil
}

// SetMetadataMovieStrategy persists the provider scheduling strategy to library-config.cfg and updates memory.
func (a *App) SetMetadataMovieStrategy(strategy string) error {
	path := a.librarySettingsPath
	if path == "" {
		return fmt.Errorf("library settings path not configured")
	}
	normalized := strings.TrimSpace(strings.ToLower(strategy))
	switch normalized {
	case "auto-global", "auto-cn-friendly", "custom-chain", "specified":
	default:
		return fmt.Errorf("invalid metadataMovieStrategy %q", strategy)
	}
	if err := config.WriteLibrarySettingsMerge(path, func(m map[string]any) error {
		m["metadataMovieStrategy"] = normalized
		return nil
	}); err != nil {
		return err
	}
	a.metadataMovieMu.Lock()
	a.cfg.MetadataMovieStrategy = normalized
	a.metadataMovieMu.Unlock()
	return nil
}

// ListMetadataMovieProviders returns registered Metatube movie provider names (sorted), or nil if scraper is not Metatube.
func (a *App) ListMetadataMovieProviders() []string {
	ms, ok := a.scraper.(*metatube.Service)
	if !ok {
		return nil
	}
	return ms.ListMovieProviderNames()
}
