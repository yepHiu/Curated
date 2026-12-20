package portable

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/google/uuid"

	"curated-backend/internal/config"
	"curated-backend/internal/storage"
)

const Original = "original"

type Receipt struct {
	Snapshot string   `json:"snapshot"`
	Created  string   `json:"created"`
	Report   Report   `json:"report"`
	Bindings Bindings `json:"bindings"`
	Roots    []Root   `json:"roots"`
}

type State struct {
	Prepared string `json:"prepared,omitempty"`
	Active   string `json:"active"`
	Previous string `json:"previous,omitempty"`
	Pending  string `json:"pending,omitempty"`
	Failure  string `json:"failure,omitempty"`
}

// Status reads the machine-local selection without opening or creating a database.
func Status(base string) (State, error) {
	s := State{Active: Original}
	err := readJSON(base+".migration.json", &s)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	for _, id := range []string{s.Active, s.Previous, s.Pending, s.Prepared} {
		if id != "" && id != Original && !candidateID(id) {
			return s, errors.New("invalid library selection")
		}
	}
	if s.Active == "" {
		return s, errors.New("missing active library")
	}
	return s, nil
}
func candidateID(id string) bool          { v, e := uuid.Parse(id); return e == nil && v.String() == id }
func candidateDir(base, id string) string { return filepath.Join(base+".libraries", id) }

// Paths resolves an already validated selection against the original installation.
func Paths(base, hostSettings, id string) (db, settings string) {
	if id == Original {
		return base, hostSettings
	}
	dir := candidateDir(base, id)
	return filepath.Join(dir, "curated.db"), filepath.Join(dir, "library-config.cfg")
}
func ReadReceipt(base, id string) (Receipt, error) {
	var r Receipt
	if !candidateID(id) {
		return r, errors.New("invalid candidate")
	}
	err := readJSON(filepath.Join(candidateDir(base, id), "receipt.json"), &r)
	return r, err
}

// Schedule runs under the Server migration operation lock or the offline CLI runtime lock.
func Schedule(base, action, id string) (State, error) {
	s, err := Status(base)
	if err != nil {
		return s, err
	}
	switch action {
	case "cancel":
		s.Pending = ""
	case "rollback", "activate":
		if action == "rollback" {
			id = s.Previous
		} else if !candidateID(id) || s.Prepared != id {
			return s, errors.New("invalid candidate")
		}
		if id == "" || id == s.Active {
			return s, errors.New("no other library selected")
		}
		if s.Pending != "" && s.Pending != id {
			return s, errors.New("another switch is pending")
		}
		if id != Original {
			if _, err = ReadReceipt(base, id); err != nil {
				return s, err
			}
		}
		s.Pending = id
	default:
		return s, errors.New("unknown switch operation")
	}
	s.Failure = ""
	return s, writeJSON(base+".migration.json", s)
}

// Finish commits a validated switch, or preserves the old selection with a diagnostic.
func Finish(base string, s State, failure error) error {
	if s.Pending == "" {
		return nil
	}
	if failure != nil {
		s.Failure = failure.Error()
	} else {
		if s.Prepared == s.Pending {
			s.Prepared = ""
		}
		s.Previous, s.Active = s.Active, s.Pending
		s.Failure = ""
	}
	s.Pending = ""
	return writeJSON(base+".migration.json", s)
}

var preferenceKeys = []string{"comicLibraryEnabled", "photoLibraryEnabled", "comicReader", "photoViewer", "curatedFrameExportMode", "curatedFrameExportFormat"}
var libraryKeys = append(preferenceKeys, "autoLibraryWatch", "autoPhotoLibraryWatch", "autoComicLibraryWatch", "autoActorProfileScrape", "organizeLibrary", "defaultImportLibraryPathId", "defaultComicImportLibraryPathId", "defaultPhotoImportLibraryPathId")

// copySwitchSettings keeps machine settings with this Server and library preferences with their catalog.
func copySwitchSettings(from, to string) error {
	machine, err := config.ReadLibrarySettingsMap(from)
	if err != nil {
		return err
	}
	library, err := config.ReadLibrarySettingsMap(to)
	if err != nil {
		return err
	}
	for _, key := range libraryKeys {
		delete(machine, key)
		if v, ok := library[key]; ok {
			machine[key] = v
		}
	}
	return writeJSON(to, machine)
}

// PrepareSwitch validates the selected directory before exposing it to the application.
// The caller holds the installation runtime lock until Finish and Server shutdown.
func PrepareSwitch(ctx context.Context, base, hostSettings string, s State) error {
	old, oldSettings := Paths(base, hostSettings, s.Active)
	db, settings := Paths(base, hostSettings, s.Pending)
	for _, path := range []string{old, db} {
		st, e := os.Stat(path)
		if e != nil {
			return e
		}
		if !st.Mode().IsRegular() {
			return fmt.Errorf("invalid database %s", path)
		}
	}
	if s.Pending != Original && s.Pending != s.Previous {
		var m Manifest
		dir := candidateDir(base, s.Pending)
		if err := readJSON(filepath.Join(dir, catalogFile), &m); err != nil {
			return err
		}
		if err := verifyBlobs(ctx, m, dir, true); err != nil {
			return err
		}
		receipt, err := ReadReceipt(base, s.Pending)
		if err != nil {
			return err
		}
		r, err := Check(ctx, m, receipt.Bindings)
		if err != nil {
			return err
		}
		if r.Conflicts != 0 {
			return fmt.Errorf("media verification failed: %v", r.Problems)
		}
	}
	target, err := storage.NewSQLiteStore(db)
	if err != nil {
		return err
	}
	defer target.Close()
	if _, err = target.CheckIntegrity(ctx); err != nil {
		return err
	}
	if err = target.UseHostSecurity(ctx, old); err != nil {
		return err
	}
	return copySwitchSettings(oldSettings, settings)
}

// Configure resolves the cache and database together. Candidate rows always use absolute target paths.
func Configure(cfg *config.Config, id string) {
	if id == Original {
		return
	}
	cfg.DatabasePath, _ = Paths(cfg.PortableBasePath, "", id)
	cfg.CacheDir = filepath.Join(filepath.Dir(cfg.DatabasePath), "cache")
	cfg.LibraryPaths = nil
	cfg.AutoScanIntervalSeconds = 0
}
