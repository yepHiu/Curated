// Command curated-metadata is the separately built compatibility adapter.
package main

import (
	"os"
	"time"

	"curated-backend/internal/metadataext"
	"curated-backend/internal/scraper/metatube"
	"go.uber.org/zap"
)

func main() {
	if len(os.Args) != 2 || os.Args[1] != metadataext.Protocol {
		os.Exit(2)
	}
	// The SDK creates loggers backed by os.Stdout during initialization.
	output := os.Stdout
	os.Stdout = os.Stderr
	if err := metadataext.Serve(os.Stdin, output, func(timeout time.Duration) (metadataext.Provider, error) {
		return metatube.NewService(zap.NewNop(), timeout)
	}); err != nil {
		os.Exit(1)
	}
}
