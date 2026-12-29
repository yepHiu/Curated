package installmigration

import (
	"os"
	"path/filepath"
	"testing"
)

// TestComponentProgramTree protects user data inside a directory being upgraded.
func TestComponentProgramTree(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "resources", "app")
	if err := os.MkdirAll(nested, 0700); err != nil {
		t.Fatal(err)
	}
	if err := checkProgramTree(root); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"curated.db", "user.SQLite", "existing.sqlite3", "library-config.cfg"} {
		file := filepath.Join(nested, name)
		if err := os.WriteFile(file, []byte("preserve"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := checkProgramTree(root); err == nil {
			t.Fatalf("allowed replacement of %s", name)
		}
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
	}
}

// TestComponentLinkedDirectory covers links under an installation and above a future target.
func TestComponentLinkedDirectory(t *testing.T) {
	root := t.TempDir()
	real, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "linked")
	if err := os.Symlink(real, alias); err != nil {
		t.Skip(err)
	}
	if err := checkProgramTree(root); err == nil {
		t.Fatal("accepted linked program contents")
	}
	got, err := canonical(filepath.Join(alias, "new", "program"))
	if err != nil || got != filepath.Join(real, "new", "program") {
		t.Fatalf("resolved %q: %v", got, err)
	}
}
