package main

// EXE-18 (A2126; REQ-TRU-017; TRU-23): no tenant gets an ASSISTED setting until nobody can approve their own action. The store refuses it, no composition opens it, and no committed file asks for it.

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/modes"
)

func TestTheCommandSetsNoAssistedMode(t *testing.T) {
	for _, synthetic := range []bool{true, false} {
		w := newWorld(t, synthetic)
		w.store.AssistedOpen = false // as openStore leaves it
		code, _, errOut := w.runWith("["+seedA+"]", goodArgs(), opens(w))
		if code != exitRefused || !strings.Contains(errOut, string(modes.CodeAssistedNotOpen)) {
			t.Errorf("synthetic %v: exit %d, %q", synthetic, code, errOut)
		}
		if n := w.count(`SELECT count(*) FROM capability_mode_config`) + w.count(`SELECT count(*) FROM record_event WHERE event_type = 'CONFIG_CHANGED' AND payload ->> 'config' IS DISTINCT FROM 'HANDOFF_SETTING'`); n != 0 {
			t.Errorf("synthetic %v: %d rows were written", synthetic, n)
		}
	}
	st, closeStore, err := openStore(context.Background(), files(t))
	if err != nil {
		t.Fatal(err)
	}
	defer closeStore()
	if st.AssistedOpen {
		t.Error("the command opens ASSISTED")
	}
}

var (
	opensAssisted = regexp.MustCompile(`AssistedOpen\s*[:=]\s*([^=\s,}]+)`)
	asksAssisted  = regexp.MustCompile(`"write_mode"\s*:\s*"ASSISTED"`)
)

// The whole of the core, and every file that could seed a mode. The contracts' fixtures are examples of the form and seed nothing.
func TestNothingCommittedOpensOrAsksForAssisted(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	read := 0
	skipped := map[string]bool{".git": true, "node_modules": true, "contracts": true}
	scan := func(dir string, take func(string) bool, bad *regexp.Regexp) {
		t.Helper()
		if err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() && (skipped[d.Name()] || strings.HasPrefix(d.Name(), ".venv")) {
				return fs.SkipDir
			}
			if err != nil || d.IsDir() || !take(path) {
				return err
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			read++
			for _, m := range bad.FindAllString(string(raw), -1) {
				if m != "AssistedOpen: s.AssistedOpen" { // the store hands on what it was given, and is given it by nobody
					t.Errorf("%s: %s", path, m)
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	scan("services/core", func(p string) bool { return strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") }, opensAssisted)
	scan("", func(p string) bool {
		return strings.HasSuffix(p, ".json") || strings.HasSuffix(p, ".yml") || strings.HasSuffix(p, ".yaml") || strings.HasSuffix(p, ".sh")
	}, asksAssisted)
	if read < 100 {
		t.Fatalf("only %d files were read: the check looks in the wrong place", read)
	}
}
