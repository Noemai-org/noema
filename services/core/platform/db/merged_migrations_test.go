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
	"testing/fstest"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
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

// A database that holds what main holds, given this release's files, ends with the catalog of a new database, and a second run applies nothing. The test above makes "what main holds" main's own bytes.
func TestADatabaseThatMainMigratedTakesThisReleaseAndEqualsANewOne(t *testing.T) {
	merged := fstest.MapFS{}
	for _, line := range strings.Split(strings.TrimSpace(mergedMigrations), "\n") {
		_, name, _ := strings.Cut(line, "  ")
		raw, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			t.Fatal(err)
		}
		merged[name] = &fstest.MapFile{Data: raw}
	}
	upgraded, _ := testpg.NewDatabase(t)
	if first, err := db.Migrate(ctx(t), upgraded, merged); err != nil || len(first) != len(merged) {
		t.Fatalf("main's migrations: applied %d of %d, %v", len(first), len(merged), err)
	}
	if _, err := db.Migrate(ctx(t), upgraded, migrations.FS); err != nil {
		t.Fatalf("this release on a database that main migrated: %v", err)
	}
	if again, err := db.Migrate(ctx(t), upgraded, migrations.FS); err != nil || len(again) != 0 {
		t.Fatalf("a second run applied %v, %v; want nothing", again, err)
	}
	fresh, _ := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), fresh, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if d := diff(catalog(t, upgraded), catalog(t, fresh)); len(d) > 0 {
		t.Fatalf("the upgraded database differs from a new one (%d lines):\n%s", len(d), strings.Join(d, "\n"))
	}
}
