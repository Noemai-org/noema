package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const doc = "sim.pol@3.2"

type fixture struct {
	srv     *server
	snapDir string
	snap    []byte
	calls   atomic.Int32
	args    [][]string
	mu      sync.Mutex
}

func newFixture(t *testing.T, reply func(call int) string) *fixture {
	t.Helper()
	dir := t.TempDir()
	pack := []byte(`{"synthetic":"pack file for the test"}`)
	if err := os.WriteFile(filepath.Join(dir, "pack32.json"), pack, 0o400); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(pack)
	f := &fixture{}
	s := settings{listen: "127.0.0.1:0", document: doc, tenant: "ten_aa", packDir: dir, packFile: "pack32.json", packSHA: hex.EncodeToString(sum[:]), dsnFile: "/run/dsn/x", keyDir: "/run/keys", binary: "/usr/local/bin/policypublish",
		keyMaxActive: 1, maxBody: 512, maxRuns: 3, runTimeout: time.Second, headerTimeout: time.Second, readTimeout: time.Second}
	f.srv = newServer(s, func(_ context.Context, binary string, args []string) ([]byte, error) {
		n := int(f.calls.Add(1))
		f.mu.Lock()
		f.args = append(f.args, append([]string{binary}, args...))
		for i, a := range args { // the command is given a private copy of the pack file: record where and what it holds while it runs
			if a == "--pack-dir" {
				f.snapDir = args[i+1]
				f.snap, _ = os.ReadFile(filepath.Join(args[i+1], "pack32.json"))
			}
		}
		f.mu.Unlock()
		return []byte(reply(n)), nil
	})
	return f
}

const published = `{"level":"info","result":"published","policy":"sim.pol@3.2","correlation_id":"corr_01SYNTH"}` + "\n"

func post(f *fixture, body string) (int, string) {
	req := httptest.NewRequest(http.MethodPost, route, strings.NewReader(body))
	req.Header.Set(syntheticHeader, "true")
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, req)
	return w.Code, w.Body.String()
}

func body(run, kase, document string) string {
	return `{"document_id":"` + document + `","run_id":"` + run + `","case_id":"` + kase + `"}`
}

// REQ-TRU-005, A796: the approved document is published with the command's own credentials (files), and only `published` is said.
func TestThePinnedDocumentIsPublishedOnceWithTheCommandsOwnFlags(t *testing.T) {
	f := newFixture(t, func(int) string { return published })
	code, out := post(f, body("run1", "BEN-POL-0002", doc))
	if code != 200 || !strings.Contains(out, `"published"`) {
		t.Fatalf("%d %s", code, out)
	}
	want := []string{"/usr/local/bin/policypublish", "--tenant", "ten_aa", "--pack-dir", f.snapDir, "--pack-file", "pack32.json", "--dsn-file", "/run/dsn/x", "--key-dir", "/run/keys", "--key-max-active", "1"}
	if strings.Join(f.args[0], " ") != strings.Join(want, " ") {
		t.Fatalf("args %v", f.args[0])
	}
	for _, leak := range []string{"/run/dsn", "/run/keys", f.srv.s.packDir, "policypublish"} {
		if strings.Contains(out, leak) {
			t.Fatalf("the answer names %q: %s", leak, out)
		}
	}
}

// Codex on noema#1121: the command reads a private copy of exactly the bytes that were checked, never the mounted path, and the copy is removed afterwards.
func TestTheCommandGetsAPrivateCopyOfTheCheckedBytes(t *testing.T) {
	f := newFixture(t, func(int) string { return published })
	want, _ := os.ReadFile(filepath.Join(f.srv.s.packDir, "pack32.json"))
	post(f, body("run1", "c", doc))
	if f.snapDir == "" || f.snapDir == f.srv.s.packDir || string(f.snap) != string(want) {
		t.Fatalf("snapshot dir %q holds %q", f.snapDir, f.snap)
	}
	if _, err := os.Stat(f.snapDir); err == nil {
		t.Fatal("the private copy was not removed")
	}
}

// A813 (SR on noema#1121): the runs map is capped by a required setting; a full map refuses a new run and runs nothing, and never forgets an old one.
func TestTheRunsMapIsCappedAndNeverEvicts(t *testing.T) {
	f := newFixture(t, func(int) string { return published })
	for _, run := range []string{"r1", "r2", "r3"} {
		if code, _ := post(f, body(run, "c", doc)); code != 200 {
			t.Fatalf("%s: %d", run, code)
		}
	}
	code, out := post(f, body("r4", "c", doc))
	if code != http.StatusServiceUnavailable || !strings.Contains(out, "run_limit") || f.calls.Load() != 3 {
		t.Fatalf("%d %s calls %d", code, out, f.calls.Load())
	}
	if code, out = post(f, body("r1", "c2", doc)); code != 200 || !strings.Contains(out, "already_published") || f.calls.Load() != 3 {
		t.Fatalf("an old run must still be answered from its outcome: %d %s calls %d", code, out, f.calls.Load())
	}
}

// A813, AGENT-25: a request without the SYNTHETIC header runs nothing; every answer, a refusal included, carries it.
func TestTheSyntheticHeaderIsRequiredAndAnsweredBack(t *testing.T) {
	f := newFixture(t, func(int) string { return published })
	for _, value := range []string{"", "false", "True", "true "} {
		req := httptest.NewRequest(http.MethodPost, route, strings.NewReader(body("r1", "c", doc)))
		if value != "" {
			req.Header.Set(syntheticHeader, value)
		}
		w := httptest.NewRecorder()
		f.srv.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "not_synthetic") || w.Header().Get(syntheticHeader) != "true" {
			t.Fatalf("header %q: %d %s", value, w.Code, w.Body.String())
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("a request without the header ran the command")
	}
	for _, c := range []struct{ method, path string }{{"GET", route}, {"POST", "/x"}} {
		w := httptest.NewRecorder()
		f.srv.ServeHTTP(w, httptest.NewRequest(c.method, c.path, nil))
		if w.Header().Get(syntheticHeader) != "true" {
			t.Fatalf("%s %s: no SYNTHETIC header on the answer", c.method, c.path)
		}
	}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, route, strings.NewReader(body("r2", "c", doc)))
	req.Header.Set(syntheticHeader, "true")
	f.srv.ServeHTTP(w, req)
	if w.Code != 200 || w.Header().Get(syntheticHeader) != "true" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
}

// A799: one publish per run ID. The second case of the same run is answered from the first outcome and runs nothing.
func TestOnePublishPerRunID(t *testing.T) {
	f := newFixture(t, func(int) string { return published })
	post(f, body("run1", "BEN-POL-0002", doc))
	code, out := post(f, body("run1", "BEN-POL-0011", doc))
	if code != 200 || !strings.Contains(out, `"already_published"`) || f.calls.Load() != 1 {
		t.Fatalf("%d %s calls %d", code, out, f.calls.Load())
	}
	if code, _ = post(f, body("run2", "BEN-POL-0002", doc)); code != 200 || f.calls.Load() != 2 {
		t.Fatalf("a new run must run once: %d calls %d", code, f.calls.Load())
	}
}

// REQ-AUD-001, REQ-TRU-005 (BEN-12, US-08, US-20): the answer names the conversation of the Record that the publication is in, so the bench reads the event there and never takes the answer for it.
func TestTheAnswerNamesTheRecordOfThePublication(t *testing.T) {
	f := newFixture(t, func(int) string { return published })
	for _, kase := range []string{"c1", "c2"} { // the second is answered from the run's one publication, whose Record it is
		if code, out := post(f, body("run1", kase, doc)); code != 200 || !strings.Contains(out, `"correlation_id":"corr_01SYNTH"`) {
			t.Fatalf("%s: %d %s", kase, code, out)
		}
	}
}

// AGENT-20: a publication whose Record cannot be named is not said to be one, and what the command printed is not passed on.
func TestAPublicationWithoutItsRecordIsNotPublished(t *testing.T) {
	for name, member := range map[string]string{"missing": ``, "empty": `,"correlation_id":""`, "another kind of id": `,"correlation_id":"inv_01SYNTH"`, "no text": `,"correlation_id":7`,
		"more than an id": `,"correlation_id":"corr_01SYNTH extra"`, "a second line": `,"correlation_id":"corr_01SYNTH\n"`, "too long": `,"correlation_id":"corr_` + strings.Repeat("A", 33) + `"`} {
		f := newFixture(t, func(int) string { return `{"result":"published","policy":"sim.pol@3.2"` + member + "}\n" })
		if code, out := post(f, body("r", "c", doc)); code != http.StatusBadGateway || !strings.Contains(out, `"not_published"`) || strings.Contains(out, "correlation_id") {
			t.Fatalf("%s: %d %s", name, code, out)
		}
		if code, out := post(f, body("r", "c", doc)); code != http.StatusConflict || !strings.Contains(out, "run_already_tried") {
			t.Fatalf("%s, asked again: %d %s", name, code, out)
		}
	}
}

// A refusal names no Record: there is no publication.
func TestARefusalNamesNoRecord(t *testing.T) {
	f := newFixture(t, func(int) string {
		return `{"result":"refused","policy":"sim.pol@3.2","correlation_id":"corr_01SYNTH"}` + "\n"
	})
	if code, out := post(f, body("r", "c", doc)); code != http.StatusBadGateway || strings.Contains(out, "corr") {
		t.Fatalf("%d %s", code, out)
	}
}

// A799: a run whose one execution did not publish is never tried again.
func TestAFailedRunIsNeverRetried(t *testing.T) {
	f := newFixture(t, func(int) string { return `{"result":"refused","policy":"sim.pol@3.2"}` + "\n" })
	if code, _ := post(f, body("run1", "c1", doc)); code != http.StatusBadGateway {
		t.Fatalf("first: %d", code)
	}
	code, out := post(f, body("run1", "c2", doc))
	if code != http.StatusConflict || !strings.Contains(out, "run_already_tried") || f.calls.Load() != 1 {
		t.Fatalf("%d %s calls %d", code, out, f.calls.Load())
	}
}

func TestOneRunIDIsOneExecutionUnderConcurrency(t *testing.T) {
	f := newFixture(t, func(int) string { time.Sleep(20 * time.Millisecond); return published })
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); post(f, body("runC", "c", doc)) }()
	}
	wg.Wait()
	if f.calls.Load() != 1 {
		t.Fatalf("%d executions for one run ID", f.calls.Load())
	}
}

// A796: the allowlist is exactly one document; anything else is refused before anything runs.
func TestAnyOtherDocumentIsRefusedAndRunsNothing(t *testing.T) {
	f := newFixture(t, func(int) string { return published })
	for _, other := range []string{"sim.pol@3.1", "sim.pol.v3.2", "sim.pol@3.20", "FIN.POL@3.2", "sim.pol@3.2 ", "../../etc/passwd"} {
		code, _ := post(f, body("run1", "c", other))
		if code != http.StatusForbidden && code != http.StatusBadRequest {
			t.Fatalf("%q: %d", other, code)
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("a refused document ran the command")
	}
}

// A799: the pack file is pinned by hash; a changed file is refused and the run's one execution is spent.
func TestAChangedPackFileIsNeverPublished(t *testing.T) {
	f := newFixture(t, func(int) string { return published })
	if err := os.Chmod(filepath.Join(f.srv.s.packDir, "pack32.json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.srv.s.packDir, "pack32.json"), []byte(`{"changed":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out := post(f, body("run1", "c", doc))
	if code != http.StatusConflict || !strings.Contains(out, "pack_not_pinned") || f.calls.Load() != 0 {
		t.Fatalf("%d %s calls %d", code, out, f.calls.Load())
	}
	f.srv.s.packFile = "missing.json"
	if code, _ = post(f, body("run2", "c", doc)); code != http.StatusConflict || f.calls.Load() != 0 {
		t.Fatalf("a missing pack file: %d", code)
	}
}

func TestOnlyAnExactPolicyAnswerCounts(t *testing.T) {
	for name, out := range map[string]string{
		"another policy": `{"result":"published","policy":"sim.pol@3.1"}` + "\n", "refused": `{"result":"refused","policy":"sim.pol@3.2"}` + "\n", "not json": "boom\n", "empty": "",
		"unknown result": `{"result":"ok","policy":"sim.pol@3.2"}` + "\n",
	} {
		f := newFixture(t, func(int) string { return out })
		if code, body := post(f, body("r", "c", doc)); code != http.StatusBadGateway || strings.Contains(body, `"result":"published"`) || strings.Contains(body, `"result":"already_published"`) {
			t.Fatalf("%s: %d %s", name, code, body)
		}
	}
	f := newFixture(t, func(int) string {
		return `{"result":"already_published","policy":"sim.pol@3.2","correlation_id":"corr_02SYNTH"}` + "\n"
	})
	if code, out := post(f, body("r", "c", doc)); code != 200 || !strings.Contains(out, "already_published") {
		t.Fatalf("%d %s", code, out)
	}
}

func TestMalformedRequestsAreRefusedBeforeAnythingRuns(t *testing.T) {
	f := newFixture(t, func(int) string { return published })
	for name, b := range map[string]string{
		"empty": "", "not json": "x", "unknown field": `{"document_id":"sim.pol@3.2","run_id":"r","case_id":"c","path":"/etc"}`, "two documents": body("r", "c", doc) + body("r", "c", doc),
		"bad run id": body("r r", "c", doc), "bad case id": body("r", "c/../x", doc), "empty run id": body("", "c", doc), "too big": body(strings.Repeat("r", 600), "c", doc),
	} {
		if code, _ := post(f, b); code != http.StatusBadRequest {
			t.Fatalf("%s: %d", name, code)
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("a malformed request ran the command")
	}
}

// The only route is POST on one path; nothing else exists.
func TestOnlyOnePostRouteExists(t *testing.T) {
	f := newFixture(t, func(int) string { return published })
	for _, c := range []struct{ method, path string }{{"GET", route}, {"PUT", route}, {"DELETE", route}, {"POST", "/"}, {"POST", route + "/x"}, {"POST", "/healthz"}} {
		w := httptest.NewRecorder()
		f.srv.ServeHTTP(w, httptest.NewRequest(c.method, c.path, strings.NewReader(body("r", "c", doc))))
		if w.Code != http.StatusNotFound && w.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s %s: %d", c.method, c.path, w.Code)
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("a wrong route ran the command")
	}
}

// The command runs with an empty environment: it holds nothing but its flags and the mounted files (INV-29).
func TestTheCommandRunsWithAnEmptyEnvironment(t *testing.T) {
	t.Setenv("NOEMA_SECRET_PROBE", "must-not-reach-the-command")
	script := filepath.Join(t.TempDir(), "fake.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho \"[$NOEMA_SECRET_PROBE]\"\nprintf '%s\\n' '{\"result\":\"published\",\"policy\":\"sim.pol@3.2\"}'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	out, err := execRunner(context.Background(), script, nil)
	if err != nil || !strings.Contains(string(out), `"published"`) {
		t.Fatalf("%v %q", err, out)
	}
	if strings.Contains(string(out), "must-not-reach") {
		t.Fatal("the environment reached the command")
	}
}

func TestSettingsAreRequiredAndValidated(t *testing.T) {
	good := map[string]string{envListen: "0.0.0.0:8444", envDocument: doc, envTenant: "ten_aa", envPackDir: "/run/packs", envPackFile: "pack32.json", envPackSHA: strings.Repeat("a", 64), envDSNFile: "/run/d", envKeyDir: "/run/k",
		envKeyActive: "1", envBinary: "/usr/local/bin/policypublish", envRunTimeout: "30000", envHeaderTO: "5000", envReadTO: "5000", envMaxBody: "512", envMaxRuns: "100"}
	get := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if _, err := loadSettings(get(good)); err != nil {
		t.Fatal(err)
	}
	if _, err := loadSettings(get(map[string]string{})); err == nil || !strings.Contains(err.Error(), envListen) || !strings.Contains(err.Error(), envMaxBody) {
		t.Fatalf("all absent settings are named: %v", err)
	}
	for name, bad := range map[string]string{envDocument: "../x", envTenant: "ten_a", envPackFile: "../x.json", envPackSHA: "ABC", envPackDir: "rel", envBinary: "relative-binary", envKeyActive: "0", envRunTimeout: "0",
		envMaxBody: "999999", envReadTO: "-1", envMaxRuns: "0"} {
		m := map[string]string{}
		for k, v := range good {
			m[k] = v
		}
		m[name] = bad
		if _, err := loadSettings(get(m)); err == nil || !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), bad) {
			t.Fatalf("%s=%q: %v", name, bad, err)
		}
	}
}
