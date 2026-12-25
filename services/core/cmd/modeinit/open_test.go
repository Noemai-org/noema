package main

// TRU-22 (REQ-TRU-017, REQ-SEC-004; INV-12; AGENT-13): the real store of the command is built from files, each checked, and no error carries a DSN, a path or a key. A pool connects lazily, so the success path
// is tested without a database. SYNTHETIC.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modesource"
)

// dsnPassword is a SYNTHETIC value made at run time, so no key-like literal is in the file.
var dsnPassword = strings.Repeat("ab", 10)

func files(t *testing.T) settings {
	t.Helper()
	dir := t.TempDir()
	dsn := filepath.Join(dir, "ten_aa")
	if err := os.WriteFile(dsn, []byte("postgres://record_emitter__ten_aa__admin:"+dsnPassword+"@db.invalid:5432/noema\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	keys := filepath.Join(dir, "keys")
	if err := os.Mkdir(keys, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(keys, "admin.ed25519.1.key"), []byte(strings.Repeat("ab", 32)), 0o400); err != nil {
		t.Fatal(err)
	}
	evidence := filepath.Join(dir, "evidence")
	if err := os.Mkdir(evidence, 0o700); err != nil {
		t.Fatal(err)
	}
	return settings{tenant: "ten_aa", operator: "operator:provisioner_1", dsnFile: dsn, keyDir: keys, keyMaxActive: 2,
		packs: modesource.PackSettings{Dir: filepath.Join("..", "..", "..", "..", "packs"), Manifest: "fintech/manifest.v3.json", MaxBytes: 1 << 22}, evidenceDir: evidence}
}

func TestTheStoreIsBuiltFromCheckedFilesForTheOneTenant(t *testing.T) {
	st, closeStore, err := openStore(context.Background(), files(t))
	if err != nil {
		t.Fatal(err)
	}
	defer closeStore()
	if st == nil || st.Logins == nil || st.Appender == nil || st.Sources == nil || st.Timeout <= 0 {
		t.Fatalf("%+v", st)
	}
	if _, err := st.Logins.For("ten_aa"); err != nil {
		t.Errorf("the tenant of the run has no login: %v", err)
	}
	if _, err := st.Logins.For("ten_bb"); err == nil {
		t.Error("another tenant was given the run's login")
	}
}

func TestAFileTheCommandCannotUseStopsItAndNamesNothing(t *testing.T) {
	for name, damage := range map[string]func(*settings){
		"no DSN file":           func(s *settings) { s.dsnFile = filepath.Join(filepath.Dir(s.dsnFile), "missing") },
		"a DSN anyone can read": func(s *settings) { _ = os.Chmod(s.dsnFile, 0o444) },
		"a DSN that is not one": func(s *settings) {
			_ = os.Chmod(s.dsnFile, 0o600)
			_ = os.WriteFile(s.dsnFile, []byte("SECRET-VALUE ::: not a dsn \x00"), 0o400)
		},
		"no key directory": func(s *settings) { s.keyDir = filepath.Join(filepath.Dir(s.dsnFile), "nokeys") },
		"a key that is no seed": func(s *settings) {
			_ = os.Chmod(filepath.Join(s.keyDir, "admin.ed25519.1.key"), 0o600)
			_ = os.WriteFile(filepath.Join(s.keyDir, "admin.ed25519.1.key"), []byte("SECRET-VALUE"), 0o400)
		},
		"no pack":               func(s *settings) { s.packs.Dir = filepath.Join(filepath.Dir(s.dsnFile), "nopack") },
		"no evidence directory": func(s *settings) { s.evidenceDir = filepath.Join(filepath.Dir(s.dsnFile), "noevidence") },
		"a bad evidence record": func(s *settings) {
			_ = os.WriteFile(filepath.Join(s.evidenceDir, "tst.cap.example_write.json"), []byte("SECRET-VALUE"), 0o400)
		},
	} {
		s := files(t)
		damage(&s)
		_, _, err := openStore(context.Background(), s)
		if err == nil {
			t.Errorf("%s: opened", name)
			continue
		}
		for _, leak := range []string{"SECRET-VALUE", dsnPassword, "postgres://", s.dsnFile, s.keyDir, s.packs.Dir} {
			if leak != "" && strings.Contains(err.Error(), leak) {
				t.Errorf("%s: the error names %q: %v", name, leak, err)
			}
		}
	}
}
