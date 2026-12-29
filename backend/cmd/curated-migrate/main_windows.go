//go:build windows

// curated-migrate is embedded in installers, never installed as a user-facing command.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"curated-backend/internal/installmigration"
)

// main dispatches private installer helper actions and writes actionable failure details.
func main() {
	action := flag.String("action", "", "validate-directory, enable-login, probe or stop")
	errorFile := flag.String("error-file", "", "UTF-8 installer error output")
	programDir := flag.String("program-dir", "", "exact installation directory to inspect or stop")
	installedDir := flag.String("installed-dir", "", "registered directory for an existing installation")
	flag.Parse()
	local := os.Getenv("LOCALAPPDATA")
	if !filepath.IsAbs(local) {
		fmt.Fprintln(os.Stderr, "LOCALAPPDATA is unavailable")
		os.Exit(1)
	}
	var err error
	switch *action {
	case "validate-directory":
		err = installmigration.ValidateProgramDirectory(*programDir, *installedDir)
	case "enable-login":
		err = installmigration.EnableServerLogin(*programDir)
	case "probe":
		var running bool
		running, err = installmigration.InstallationRunning(*programDir)
		if err == nil && running {
			os.Exit(2) // 0 = stopped, 2 = running, 1 = cannot determine safely
		}
	case "stop":
		err = installmigration.StopInstallation(context.Background(), *programDir)
	default:
		err = fmt.Errorf("unknown installer action")
	}
	if err != nil {
		message := err.Error()
		if *errorFile != "" {
			_ = os.WriteFile(*errorFile, []byte(message), 0600)
		}
		fmt.Fprintln(os.Stderr, message)
		os.Exit(1)
	}
}
