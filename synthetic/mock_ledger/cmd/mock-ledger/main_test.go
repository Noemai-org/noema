package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// REQ-ENV-009, REQ-SEC-004, INV-22, AGENT-13: the target does not start unless its read, write and bench credentials are three different secrets in files and its tenant is named, and it never prints one.
// Moved here from the configuration tests of the retired case system (EXE-16, A2307 to A2310). Every value is SYNTHETIC. The refusals come before the database is opened.
func TestItRefusesToStartWithoutThreeDifferentCredentialsInFilesAndATenant(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "mock-ledger")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	file := func(name, value string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	const read, write, bench = "MOCK_LEDGER_READ_CREDENTIAL_FILE", "MOCK_LEDGER_WRITE_CREDENTIAL_FILE", "MOCK_LEDGER_BENCH_CREDENTIAL_FILE"
	good := map[string]string{
		read: file("read", "SYNTHETIC-value-r"), write: file("write", "SYNTHETIC-value-w"), bench: file("bench", "SYNTHETIC-value-b"),
		"MOCK_LEDGER_DSN_FILE": file("dsn", "postgres://127.0.0.1:1/none?connect_timeout=1"), "MOCK_LEDGER_TENANT_ID": "ten_synthetic01",
	}
	run := func(changes map[string]string) string {
		cmd := exec.CommandContext(ctx, bin)
		cmd.Env = []string{}
		for k, v := range good {
			if c, ok := changes[k]; ok {
				v = c
			}
			cmd.Env = append(cmd.Env, k+"="+v)
		}
		for k, v := range changes {
			if _, ok := good[k]; !ok {
				cmd.Env = append(cmd.Env, k+"="+v)
			}
		}
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("%v: it started", changes)
		}
		if strings.Contains(string(out), "SYNTHETIC-value") {
			t.Errorf("%v: a credential is in the output: %s", changes, out)
		}
		return string(out)
	}
	for name, c := range map[string]struct {
		changes map[string]string
		want    string
	}{
		"no read credential":                          {map[string]string{read: ""}, "ERROR read credential"},
		"no write credential":                         {map[string]string{write: ""}, "ERROR write credential"},
		"no bench credential":                         {map[string]string{bench: ""}, "ERROR bench credential"},
		"an empty credential":                         {map[string]string{write: file("empty", " \n")}, "is empty"},
		"a value in the environment is not a file":    {map[string]string{read: "", "MOCK_LEDGER_READ_CREDENTIAL": "SYNTHETIC-value-r"}, "ERROR read credential"},
		"read and write the same":                     {map[string]string{write: good[read]}, "must all differ"},
		"the bench credential is the read credential": {map[string]string{bench: good[read]}, "must all differ"},
		"the bench credential is the write one":       {map[string]string{bench: good[write]}, "must all differ"},
		"no tenant":                                   {map[string]string{"MOCK_LEDGER_TENANT_ID": ""}, "MOCK_LEDGER_TENANT_ID must be"},
		"nothing wrong but the database":              {nil, "ERROR open"},
	} {
		if out := run(c.changes); !strings.Contains(out, c.want) {
			t.Errorf("%s: %q does not name %q", name, out, c.want)
		}
	}
}
