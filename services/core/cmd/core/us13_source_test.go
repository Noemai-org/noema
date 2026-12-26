package main

// The source of us13_world_test.go: the stand-in's own binary, whose document the test changes through its control listener (US-13; AGENT-12). All data is SYNTHETIC.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/standinsource"
)

// us13Source is the stand-in's own process, over a document the test changes.
type us13Source struct {
	settings envMap
	control  string
	bench    string
	doc      map[string]any
	words    us13Words
}

func us13StartSource(t *testing.T, now time.Time, words us13Words) *us13Source {
	t.Helper()
	module, dir := filepath.Join(rcvRepoRoot(), "synthetic", "standin"), t.TempDir()
	bin := filepath.Join(dir, "standin")
	build := exec.Command("go", "build", "-o", bin, "./cmd/standin")
	build.Dir = module
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build the stand-in: %v: %s", err, out)
	}
	write := func(name, v string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(v+"\n"), 0o400); err != nil {
			t.Fatal(err)
		}
		return p
	}
	secret := func(name string) string { return strings.TrimPrefix(us18Hash(t.Name()+name), "sha256:") } // SYNTHETIC, made here
	token, key := write("runtime", secret("runtime")), write("principal", secret("principal"))
	data, control := rcvFreeAddr(t), rcvFreeAddr(t)
	s := &us13Source{control: "http://" + control, bench: secret("bench"), words: words,
		settings: envMap{standinsource.EnvURL: "http://" + data, standinsource.EnvTenantID: clzTenant, standinsource.EnvRuntimeTokenFile: token, standinsource.EnvPrincipalKeyFile: key}}
	logs := &rcvLog{}
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "STANDIN_DATA_LISTEN="+data, "STANDIN_CONTROL_LISTEN="+control, "STANDIN_BENCH_TOKEN_FILE="+write("bench", s.bench), "STANDIN_RUNTIME_TOKEN_FILE="+token,
		"STANDIN_PRINCIPAL_KEY_FILE="+key, "STANDIN_TENANT_ID="+clzTenant, "STANDIN_CLOCK_START="+now.Format(time.RFC3339))
	cmd.Stdout, cmd.Stderr = logs, logs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	for i := 0; !strings.Contains(logs.String(), "listening"); i++ {
		if i == 600 {
			t.Fatalf("the stand-in did not start: %s", logs.String())
		}
		time.Sleep(50 * time.Millisecond)
	}
	raw, err := os.ReadFile(filepath.Join(module, "internal", "standin", "testdata", "derive-golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(bytes.ReplaceAll(raw, []byte("usr_aa"), []byte(clzUser)), &s.doc); err != nil {
		t.Fatal(err)
	}
	s.says(t, words.StatusBefore, now.Add(-10*time.Minute))
	return s
}

// says sets the status the source gives of the transaction, with the time it began.
func (s *us13Source) says(t *testing.T, status string, since time.Time) {
	t.Helper()
	d := s.doc[s.words.Statuses].(map[string]any)[s.words.Transaction].(map[string]any)
	d[s.words.StatusField], d["effective_at"], d["observed_at"] = status, since.Format(time.RFC3339), since.Format(time.RFC3339)
	s.load(t)
}

// undone is the source after the change: the original entry marked as undone, the entry that undoes it, and the status.
func (s *us13Source) undone(t *testing.T, at time.Time) {
	t.Helper()
	l := s.doc[s.words.Entries].(map[string]any)[s.words.Transaction].(map[string]any)
	first := l["entries"].([]any)[0].(map[string]any)
	next := map[string]any{}
	for k, v := range first {
		next[k] = v
	}
	first["posting_status"] = s.words.OriginalAfter
	next["entry_id"], next["entry_type"], next["posting_status"], next["posted_at"], next["version"] = "le_us13_2", s.words.UndoType, s.words.UndoStatus, at.Format(time.RFC3339), 2
	l["entries"] = []any{first, next}
	s.says(t, s.words.StatusAfter, at)
}

// undoneInParts is the source after a change that did not undo the whole: the original stands, one undoing entry per amount follows it, and the status is the final one. The other end was credited.
func (s *us13Source) undoneInParts(t *testing.T, at time.Time, amounts ...int64) {
	t.Helper()
	l := s.doc[s.words.Entries].(map[string]any)[s.words.Transaction].(map[string]any)
	first := l["entries"].([]any)[0].(map[string]any)
	entries := []any{first}
	for i, amount := range amounts {
		next := maps.Clone(first)
		next["entry_id"], next["entry_type"], next["posting_status"], next["posted_at"], next["version"] = fmt.Sprintf("le_us13_%d", i+2), s.words.UndoType, s.words.UndoStatus, at.Format(time.RFC3339), i+2
		next[s.words.AmountField] = amount
		entries = append(entries, next)
	}
	l["entries"] = entries
	s.says(t, s.words.StatusAfter, at)
}

// amount is the original's amount, as the source gives it.
func (s *us13Source) amount(t *testing.T) int64 {
	t.Helper()
	l := s.doc[s.words.Entries].(map[string]any)[s.words.Transaction].(map[string]any)
	v, ok := l["entries"].([]any)[0].(map[string]any)[s.words.AmountField].(float64)
	if !ok || v < 2 || int64(v)%2 != 0 {
		t.Fatalf("the original's amount is %v; the test needs one with two halves", v)
	}
	return int64(v)
}

func (s *us13Source) load(t *testing.T) {
	t.Helper()
	s.put(t, http.MethodPut, "/control/v1/standin", s.doc)
}

// put sends one control request of the bench.
func (s *us13Source) put(t *testing.T, method, path string, doc map[string]any) {
	t.Helper()
	body, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(clzCtx(t), method, s.control+path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+s.bench)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if out, _ := io.ReadAll(res.Body); res.StatusCode != http.StatusOK {
		t.Fatalf("%s: %d %s", path, res.StatusCode, out)
	}
}
