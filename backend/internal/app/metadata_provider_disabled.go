//go:build no_scraper

package app

import (
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/scraper"
)

// Development build for verifying the dependency boundary. Existing settings
// and queued jobs must remain intact for a subsequent full build.
func newMetadataProvider(*zap.Logger, time.Duration) (scraper.Service, error) {
	return nil, nil
}
