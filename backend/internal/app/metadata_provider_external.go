//go:build external_metadata && !no_scraper

package app

import (
	"os"
	"time"

	"curated-backend/internal/metadataext"
	"curated-backend/internal/proxyenv"
	"curated-backend/internal/scraper"
	"go.uber.org/zap"
)

func newMetadataProvider(logger *zap.Logger, timeout time.Duration) (scraper.Service, error) {
	path, sha := os.Getenv("CURATED_METADATA_EXTENSION"), os.Getenv("CURATED_METADATA_EXTENSION_SHA256")
	if path == "" && sha == "" {
		return nil, nil
	}
	// An unavailable helper must not prevent opening the catalog or consume jobs.
	if err := proxyenv.StartLegacyBridge(); err != nil {
		logger.Warn("metadata extension unavailable", zap.Error(err))
		return nil, nil
	}
	client, err := metadataext.New(path, sha, timeout)
	if err != nil {
		logger.Warn("metadata extension disabled", zap.Error(err))
		return nil, nil
	}
	return client, nil
}
