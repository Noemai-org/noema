package db_test

// PLT-10 (REQ-DATA-001; AGENTS.md section 7, "forward-only migrations, never edited after merge"): a database keeps the checksum of each file it was given, and Migrate refuses a file that
// changed, a comment included. So a release that edits a merged file cannot start on any database that main migrated. CI starts from an empty database and does not see it (SR2 on noema#1830).
// testdata/merged_migrations.sha256 holds the checksum of every migration on main. A new migration needs no line here; a line is added once its file is on main, and never changed.

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"io/fs"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/migrations"
)

//go:embed testdata/merged_migrations.sha256
var mergedMigrations string

func TestNoMergedMigrationIsEdited(t *testing.T) {
	lines := strings.Split(strings.TrimSpace(mergedMigrations), "\n")
	if len(lines) < 86 {
		t.Fatalf("%d merged migrations are listed; want at least the 86 that main had on 26 December 2026", len(lines))
	}
	for _, line := range lines {
		want, name, ok := strings.Cut(line, "  ")
		if !ok {
			t.Fatalf("the line %q is not a checksum and a file name", line)
		}
		raw, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			t.Errorf("%s is on main and is missing here: %v", name, err)
			continue
		}
		if sum := sha256.Sum256(raw); hex.EncodeToString(sum[:]) != want {
			t.Errorf("%s differs from the file on main: a database that main migrated would refuse this release", name)
		}
	}
}
