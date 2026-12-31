package qualsig_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// EXE-15, ruling A1024 (REQ-OPS-006, REQ-SEC-005; INV-34, INV-29, AGENT-16; SoT section 51 boundary rules): records are signed only through the ops/admin path. The bench runner and the model
// service never sign one. Who may IMPORT the signer is this test's: a new importer is a decision for the Security Reviewer and a line here with the reason. The verifying half (qualsig) has no
// way to sign, and the key directory is named in no file of the bench runner, the model service, the synthetic environment or their Compose overlays.

const signerPath = `"github.com/Noemai-org/noema/services/core/execution/connector/qualsig/sign"`

var maySignRecords = map[string]string{
	"cmd/ops": "the operator process (A699): the only process that holds a tenant's admin identity; signing a qualification record is an operator act",
}

func coreRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestOnlyTheOpsPathImportsTheSigner(t *testing.T) { // A1024
	root := coreRoot(t)
	found := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, perr := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if perr != nil {
			return perr
		}
		for _, imp := range f.Imports {
			if imp.Path.Value == signerPath {
				rel, _ := filepath.Rel(root, filepath.Dir(path))
				found[filepath.ToSlash(rel)] = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for dir := range found {
		if dir != "execution/connector/qualsig/sign" {
			got = append(got, dir)
		}
	}
	sort.Strings(got)
	for _, dir := range got {
		if _, ok := maySignRecords[dir]; !ok {
			t.Errorf("%s imports the qualification signer: only the ops/admin path may (A1024)", dir)
		}
	}
}

func TestTheVerifyingHalfHasNoWayToSign(t *testing.T) { // A1024: Execution holds the ring to verify, never to sign
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no source files: %v", err)
	}
	signs := regexp.MustCompile(`^(Sign|Seal)`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), f, nil, 0)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.IsExported() && signs.MatchString(fn.Name.Name) {
				t.Errorf("%s declares %s: the verifying half must not sign", f, fn.Name.Name)
			}
		}
		for _, imp := range file.Imports {
			if imp.Path.Value == signerPath {
				t.Errorf("%s imports the signer", f)
			}
		}
	}
}

// Nothing outside the core's own tree and the records of its decisions names the qualification key settings, the label or the signer. The bench runner and the model service are Python and cannot
// import Go, so the boundary for them, and for every other tree and Compose overlay, is that none of their files names the settings: a key directory they are never given is a signature they
// cannot make. The overlay that may name them for signing is the ops overlay (a line here, with the reason). The core VERIFIES with the same ring, so the composition that gives the core its
// verifying half names the settings too (EXE-15, A1046): the bench stack and its secret, and the netcheck pins of those values. These lines are for the Security Reviewer to confirm. The bench runner's
// and the model service's services never name them: netcheck pins that the model mounts no key volume of the ring, and no other service reads it.
var mayNameQualificationKeys = map[string]string{
	"tools/ci/neutrality_baseline.json":              "the neutrality guard's word counts, by file path (NEU-09)",
	"deploy/compose/bench-ops.yml":                   "the operator process's overlay: the ops path holds the signing ring (A1024)",
	"deploy/compose/bench-stack.yml":                 "the core's verifying half and the one-shot that writes the ring (A1024, A1046); the core never signs",
	"deploy/compose/secrets_local.sh":                "the SYNTHETIC local secret of the ring, made beside the other key secrets (A1024)",
	"contracts/README.md":                            "the migration note of the qualification record's signature (documentation only, A2010)",
	"deploy/compose/netcheck/profiles.py":            "the pins of the ring's settings and volume, and the mutation cases that keep the model and every other service out of it (A1024)",
	"benchmark/connector_kit/ops_bench_stack.py":     "BEN-36: starts a throwaway SYNTHETIC ops process whose ring is made in a temporary directory only that process reads; the benchmark never holds a key (A1024; the Founder's approval of 29 Dec 2026)",
	"benchmark/connector_kit/test_post_gwsyn_ops.py": "BEN-36: the test of the gwsyn post against that throwaway ops process; it names the settings to point the process at its own temporary ring (A1024; the Founder's approval of 29 Dec 2026)",
}

func TestNoFileOutsideTheCoreNamesTheQualificationKeySettings(t *testing.T) { // A1024
	repo, err := filepath.Abs("../../../../..")
	if err != nil {
		t.Fatal(err)
	}
	skip := map[string]bool{"services/core": true, "docs": true, "status": true, ".git": true, "node_modules": true, "__pycache__": true, ".venv": true}
	needle := regexp.MustCompile(`NOEMA_QUALIFICATION_(PUBLIC_)?KEY|qualification\.(hmac|ed25519)|connector-qualification/v[12]|qualsig`)
	scanned := 0
	err = filepath.WalkDir(repo, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(repo, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if skip[rel] || skip[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil || len(raw) > 4<<20 {
			return nil
		}
		scanned++
		if _, ok := mayNameQualificationKeys[rel]; !ok && needle.Match(raw) {
			t.Errorf("%s names the qualification key settings, label or signer: only the ops/admin path holds them (A1024)", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if scanned < 100 {
		t.Fatalf("scanned %d files: the test is not reading the repository", scanned)
	}
}

// A2012-style, A2010: the verifying half holds public keys and nothing else. No file of qualsig (outside its own sign sub-package) imports a private-key loader (execution/signing) or the
// signer interface, so the core, which holds this half, cannot make a signature; and nothing of it is exported that signs or seals.
func TestTheVerifyingHalfImportsNoPrivateKeyCode(t *testing.T) { // A2010, INV-29
	forbidden := []string{`"github.com/Noemai-org/noema/services/core/execution/signing"`, `"github.com/Noemai-org/noema/services/core/platform/signer"`, `"crypto/rand"`}
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no source files: %v", err)
	}
	more, _ := filepath.Glob("internal/ring/*.go")
	for _, f := range append(files, more...) {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, imp := range file.Imports {
			for _, bad := range forbidden {
				if imp.Path.Value == bad {
					t.Errorf("%s imports %s: the verifying half holds public keys only", f, bad)
				}
			}
		}
	}
}
