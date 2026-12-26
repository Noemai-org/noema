package main

// The benchmark's operator is out of reach of every other profile (BEN-42; SoT §47; PERD §65.1): no image holds the program, and no file but the benchmark's names it, its issuer or its keys.

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const root = "../../../.."

func mentions(t *testing.T, path string) bool {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"synthetic-operator-idp", "bench-operator-idp", "bench-operator-k1", "idp/operator"} {
		if strings.Contains(string(raw), word) {
			return true
		}
	}
	return false
}

func TestNoImageHoldsIt(t *testing.T) {
	files := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if n := d.Name(); n == ".git" || n == "node_modules" || strings.HasPrefix(n, ".venv") || n == "out" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.Contains(d.Name(), "Dockerfile") {
			files++
			if mentions(t, path) {
				t.Errorf("%s names the synthetic operator", path)
			}
		}
		return nil
	})
	if err != nil || files == 0 {
		t.Fatalf("%d image files read: %v", files, err)
	}
}

func TestOnlyTheBenchmarksProfileNamesIt(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(root, "deploy", "compose", "*"))
	if err != nil {
		t.Fatal(err)
	}
	set := 0
	for _, path := range files {
		name := filepath.Base(path)
		if info, err := os.Stat(path); err != nil || info.IsDir() || name == "README.md" || !mentions(t, path) {
			continue
		}
		if !strings.HasPrefix(name, "bench") && !strings.HasPrefix(name, "test_bench") {
			t.Errorf("deploy/compose/%s names the synthetic operator and is no bench file", name)
		}
		if name == "bench_tokens.sh" {
			set++
		}
	}
	if set != 1 {
		t.Error("bench_tokens.sh does not set the synthetic operator up")
	}
}
