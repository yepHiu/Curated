//go:build !no_scraper && !external_metadata

package app

import (
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/proxyenv"
	"curated-backend/internal/scraper"
	"curated-backend/internal/scraper/metatube"
)

func newMetadataProvider(logger *zap.Logger, timeout time.Duration) (scraper.Service, error) {
	if err := proxyenv.StartLegacyBridge(); err != nil {
		return nil, err
	}
	return metatube.NewService(logger, timeout)
}
