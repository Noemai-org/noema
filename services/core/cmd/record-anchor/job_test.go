package main

// REC-07 / REQ-AUD-007 (INV-11, OD-06; AGENT-13, AGENT-16; A1894, A2020): the command that RUNS the anchoring. These tests need no database: the Record is a double that answers heads, and
// the object store is an in-memory double of the write-once store (record/anchor's own tests drive the real client). They prove what the command does with its settings (it refuses to
// run on any absent one and fabricates none), what it publishes, what it prints (identifiers and enums, never a credential, a store error or event content) and its exit codes.
// Every tenant, key and value is SYNTHETIC.

import (
	"bytes"
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/anchorstatus"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/verify"
)

// Markers stand for a credential and for stored content: no run of the command, on any path, may print one.
const (
	dsnMarker    = "SYNTHETIC-DSN-PASSWORD-QZX"
	resMarker    = "SYNTHETIC-RESULT-DSN-PASSWORD-QZX"
	secretMarker = "SYNTHETIC-STORE-SECRET-QZX"
	keyMarker    = "SYNTHETICKEYIDQZX"
	storeErrText = "SYNTHETIC-STORE-ERROR-TEXT-QZX"
)

var fixedNow = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

// memStore is the double of the write-once store: a put-only writer and a read-only reader over the same versions.
type memStore struct {
	mu      sync.Mutex
	objects []struct {
		key, version string
		body         []byte
	}
	putErr  error
	listErr error
}

func (m *memStore) Put(_ context.Context, key string, body []byte) (anchor.Receipt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.putErr != nil {
		return anchor.Receipt{}, m.putErr
	}
	v := "v" + string(rune('a'+len(m.objects)))
	m.objects = append(m.objects, struct {
		key, version string
		body         []byte
	}{key, v, append([]byte(nil), body...)})
	return anchor.Receipt{VersionID: v}, nil
}

func (m *memStore) List(_ context.Context, prefix string) ([]anchor.Version, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.listErr != nil {
		return nil, m.listErr
	}
	var out []anchor.Version
	for _, o := range m.objects {
		if strings.HasPrefix(o.key, prefix) {
			out = append(out, anchor.Version{Key: o.key, VersionID: o.version})
		}
	}
	return out, nil
}

func (m *memStore) Get(_ context.Context, key, version string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, o := range m.objects {
		if o.key == key && o.version == version {
			return o.body, nil
		}
	}
	return nil, errors.New("no such version")
}

func (m *memStore) keys() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var ks []string
	for _, o := range m.objects {
		ks = append(ks, o.key)
	}
	sort.Strings(ks)
	return ks
}

// fakeRunner reports what the real verifier reports.
type fakeRunner struct {
	alerts   verify.Alerts
	metrics  verify.Metrics
	anchors  verify.AnchorChecker
	results  verify.ResultStore
	findings []verify.Finding
	report   verify.Report
	err      error
	calls    int
	deadline bool
}

func (f *fakeRunner) Run(ctx context.Context) (verify.Report, error) {
	f.calls++
	_, f.deadline = ctx.Deadline()
	var errs []error
	for _, fi := range f.findings {
		f.metrics.ChainBreak(string(fi.Kind))
		if err := f.alerts.ChainBreak(ctx, fi); err != nil {
			errs = append(errs, err)
		}
	}
	return f.report, errors.Join(append(errs, f.err)...)
}

type fakeSource struct {
	recs map[string]anchorstatus.Record
	err  error
}

func (f fakeSource) Latest(_ context.Context, id string) (anchorstatus.Record, bool, error) {
	r, ok := f.recs[id]
	return r, ok, f.err
}

type fakeDB struct {
	heads    map[string]anchor.Head
	headsErr error
	runner   *fakeRunner
	src      fakeSource
	closed   int
}

func (d *fakeDB) Tenants(context.Context) ([]string, error) {
	var ids []string
	for id := range d.heads {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids, d.headsErr
}

func (d *fakeDB) Head(_ context.Context, id string) (anchor.Head, bool, error) {
	h, ok := d.heads[id]
	return h, ok, d.headsErr
}

func (d *fakeDB) verifier(a verify.Alerts, m verify.Metrics, anchors verify.AnchorChecker, _ clock.Clock, results verify.ResultStore, _ []verify.PinnedKey) runner {
	d.runner.alerts, d.runner.metrics, d.runner.anchors, d.runner.results = a, m, anchors, results
	return d.runner
}

func (d *fakeDB) results() anchorstatus.Source { return d.src }

// harness wires the command to its doubles and records what it asked for.
type harness struct {
	db        *fakeDB
	writerSt  *memStore
	readerSt  *memStore
	files     map[string]string
	read      []string // the files the command read, in order
	opened    []string // the DSNs the database was opened with
	openedRes []string // the DSNs the result writer was opened with
	resDB     *fakeResults
	resErr    error
	resClosed int
	writerFor []anchor.StoreSettings
	readerFor []anchor.StoreSettings
	waits     []time.Duration
	ticks     int // the waits of one whole interval so far (the others are retry backoffs)
	cancelAt  int // the number of interval waits after which the base context ends (the signal)
	cancel    context.CancelFunc
}

const (
	dsnPath       = "/run/secrets/record-anchor-dsn"
	resultDSNPath = "/run/secrets/record-anchor-result-dsn"
	writerPath    = "/run/secrets/anchor-writer.json"
	verifierPath  = "/run/secrets/anchor-verifier.json"
	limitsPath    = "/etc/noema/anchor_limits.json"
	packID        = "synthetic-pack"
)

func storeDoc(id string) string {
	return `{"schema_version":"1.0","region":"eu-west-1","bucket":"synthetic-anchor-bucket","key_id":"` + id + `","secret":"` + secretMarker + `"}`
}

const limitsDoc = `{"schema_version":"1.0","pack_id":"synthetic-pack","label":"SYNTHETIC","anchor_publisher":{"interval_s":3600,"attempts":2,"attempt_timeout_s":15,"backoff_s":2,"max_backoff_s":60}}`

func newHarness() *harness {
	st := &memStore{}
	return &harness{
		db:       &fakeDB{heads: map[string]anchor.Head{"ten_aa": {Seq: 4, Hash: "sha256:" + strings.Repeat("a", 64)}, "ten_bb": {Seq: 2, Hash: "sha256:" + strings.Repeat("b", 64)}}, runner: &fakeRunner{}},
		writerSt: st, readerSt: st,
		files: map[string]string{dsnPath: "postgres://record_verify:" + dsnMarker + "@db.synthetic.invalid:5432/noema\n", resultDSNPath: "postgres://record_verify_result:" + resMarker + "@db.synthetic.invalid:5432/noema\n", writerPath: storeDoc("W" + keyMarker), verifierPath: storeDoc("V" + keyMarker), limitsPath: limitsDoc},
	}
}

func (h *harness) env(extra ...string) map[string]string {
	e := map[string]string{envDSNFile: dsnPath, envResultDSNFile: resultDSNPath, envWriterFile: writerPath, envVerifierFile: verifierPath, envLimitsFile: limitsPath, envPackID: packID, envRunTimeout: "600"}
	for i := 0; i+1 < len(extra); i += 2 {
		if extra[i+1] == "" {
			delete(e, extra[i])
		} else {
			e[extra[i]] = extra[i+1]
		}
	}
	return e
}

// fakeResults is the result writer's store as the command sees it.
type fakeResults struct{ stored []verify.StoredResult }

func (f *fakeResults) Store(_ context.Context, r verify.StoredResult) error {
	f.stored = append(f.stored, r)
	return nil
}

func (h *harness) deps(openErr error) deps {
	h.resDB = &fakeResults{}
	return deps{
		openResults: func(_ context.Context, dsn string) (verify.ResultStore, func(), error) {
			h.openedRes = append(h.openedRes, dsn)
			if h.resErr != nil {
				return nil, nil, h.resErr
			}
			return h.resDB, func() { h.resClosed++ }, nil
		},
		open: func(_ context.Context, dsn string) (database, func(), error) {
			h.opened = append(h.opened, dsn)
			if openErr != nil {
				return nil, nil, openErr
			}
			return h.db, func() { h.db.closed++ }, nil
		},
		writer: func(s anchor.StoreSettings, _ clock.Clock) (anchor.Putter, error) {
			h.writerFor = append(h.writerFor, s)
			return h.writerSt, nil
		},
		reader: func(s anchor.StoreSettings, _ clock.Clock) (anchor.Reader, error) {
			h.readerFor = append(h.readerFor, s)
			return h.readerSt, nil
		},
		wait: func(_ context.Context, d time.Duration) error {
			h.waits = append(h.waits, d)
			if d == time.Hour {
				h.ticks++
			}
			if h.cancelAt > 0 && h.ticks >= h.cancelAt {
				h.cancel()
				return context.Canceled
			}
			return nil
		},
		base: func() (context.Context, context.CancelFunc) {
			c, cancel := context.WithCancel(context.Background())
			h.cancel = cancel
			return c, cancel
		},
	}
}

func (h *harness) exec(t *testing.T, env map[string]string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errw bytes.Buffer
	readFile := func(p string) ([]byte, error) {
		h.read = append(h.read, p)
		s, ok := h.files[p]
		if !ok {
			return nil, errors.New("no such file " + p)
		}
		return []byte(s), nil
	}
	code = run(args, func(k string) string { return env[k] }, readFile, &out, &errw, h.deps(nil), clock.NewManual(fixedNow))
	for _, m := range []string{dsnMarker, resMarker, secretMarker, keyMarker, storeErrText} {
		if strings.Contains(out.String()+errw.String(), m) {
			t.Fatalf("the command printed %q (AGENT-13): stdout %q stderr %q", m, out.String(), errw.String())
		}
	}
	return code, out.String(), errw.String()
}

// AGENT-16, REQ-OPS-003: every setting is required. A run without one refuses before it opens the database or builds a store client, and names the setting, not a value.
func TestARunRefusesWhenAnyRequiredSettingIsAbsent(t *testing.T) {
	cases := []struct {
		verb    string
		missing string
	}{
		{"publish", envDSNFile}, {"publish", envWriterFile}, {"publish", envLimitsFile}, {"publish", envPackID},
		{"publish-once", envDSNFile}, {"publish-once", envWriterFile}, {"publish-once", envLimitsFile}, {"publish-once", envPackID}, {"publish-once", envRunTimeout},
		{"verify", envDSNFile}, {"verify", envResultDSNFile}, {"verify", envVerifierFile}, {"verify", envRunTimeout},
		{"status", envDSNFile}, {"status", envRunTimeout},
	}
	for _, c := range cases {
		t.Run(c.verb+" without "+c.missing, func(t *testing.T) {
			h := newHarness()
			code, _, stderr := h.exec(t, h.env(c.missing, ""), c.verb)
			if code != 2 || !strings.Contains(stderr, c.missing) {
				t.Fatalf("exit %d, stderr %q: want exit 2 naming %s", code, stderr, c.missing)
			}
			if len(h.opened)+len(h.writerFor)+len(h.readerFor) != 0 || len(h.writerSt.keys()) != 0 || h.db.runner.calls != 0 {
				t.Fatal("the command opened the database or a store, or ran, with a setting missing")
			}
		})
	}
}

// Fabricate nothing: a settings file that is absent, empty, not the document, or missing a value of the store is a refusal; the schedule's absent interval likewise.
func TestARunRefusesWhenAFileIsAbsentEmptyOrIncompleteAndInventsNoValue(t *testing.T) {
	cases := map[string]struct {
		verb string
		file string
		body string
		drop bool
	}{
		"writer file absent":           {"publish-once", writerPath, "", true},
		"writer file empty":            {"publish-once", writerPath, "", false},
		"writer file with no secret":   {"publish-once", writerPath, `{"schema_version":"1.0","region":"eu-west-1","bucket":"synthetic-anchor-bucket","key_id":"` + keyMarker + `","secret":""}`, false},
		"writer file not json":         {"publish-once", writerPath, "region=eu-west-1", false},
		"verifier file absent":         {"verify", verifierPath, "", true},
		"verifier file with no key":    {"verify", verifierPath, `{"schema_version":"1.0","region":"eu-west-1","bucket":"synthetic-anchor-bucket","key_id":"","secret":"` + secretMarker + `"}`, false},
		"limits file absent":           {"publish-once", limitsPath, "", true},
		"limits file without interval": {"publish-once", limitsPath, `{"schema_version":"1.0","pack_id":"synthetic-pack","label":"SYNTHETIC","anchor_publisher":{"attempts":2,"attempt_timeout_s":15,"backoff_s":2,"max_backoff_s":60}}`, false},
		"limits of another pack":       {"publish-once", limitsPath, strings.Replace(limitsDoc, "synthetic-pack", "another-pack", 1), false},
		"limits with a zero interval":  {"publish-once", limitsPath, strings.Replace(limitsDoc, `"interval_s":3600`, `"interval_s":0`, 1), false},
		"dsn file absent":              {"verify", dsnPath, "", true},
		"result dsn file absent":       {"verify", resultDSNPath, "", true},
		"result dsn file empty":        {"verify", resultDSNPath, "  \n", false},
		"dsn file empty":               {"verify", dsnPath, "  \n", false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness()
			if c.drop {
				delete(h.files, c.file)
			} else {
				h.files[c.file] = c.body
			}
			code, _, _ := h.exec(t, h.env(), c.verb)
			if code != 2 {
				t.Fatalf("exit %d, want 2", code)
			}
			if len(h.writerSt.keys()) != 0 || h.db.runner.calls != 0 {
				t.Fatal("the command anchored or verified with a setting it could not read")
			}
		})
	}
}

func TestARunRefusesBadSettingValuesAndBadUsage(t *testing.T) {
	for name, c := range map[string]struct {
		env  map[string]string
		args []string
	}{
		"no verb":               {nil, nil},
		"an unknown verb":       {nil, []string{"restart"}},
		"an extra argument":     {nil, []string{"verify", "ten_aa"}},
		"a relative dsn path":   {map[string]string{envDSNFile: "dsn"}, []string{"verify"}},
		"a zero timeout":        {map[string]string{envRunTimeout: "0"}, []string{"verify"}},
		"a negative timeout":    {map[string]string{envRunTimeout: "-1"}, []string{"verify"}},
		"a non-numeric timeout": {map[string]string{envRunTimeout: "10m"}, []string{"verify"}},
		"an oversized timeout":  {map[string]string{envRunTimeout: "99999999999"}, []string{"verify"}},
		"a bad pack id":         {map[string]string{envPackID: "../x"}, []string{"publish-once"}},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness()
			env := h.env()
			for k, v := range c.env {
				env[k] = v
			}
			if code, _, _ := h.exec(t, env, c.args...); code != 2 {
				t.Fatalf("exit %d, want 2", code)
			}
			if len(h.opened) != 0 {
				t.Fatal("the database was opened")
			}
		})
	}
}

// REQ-AUD-007: one tick anchors every tenant's head as SCHEDULED with the writer identity only; the verifier's file is not read (least privilege).
func TestPublishOnceAnchorsEveryTenantsHeadWithTheWriterAndReadsNoVerifierFile(t *testing.T) {
	h := newHarness()
	code, stdout, stderr := h.exec(t, h.env(), "publish-once")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	want := []string{anchor.TenantPrefix("ten_aa") + "00000000000000000004-SCHEDULED.json", anchor.TenantPrefix("ten_bb") + "00000000000000000002-SCHEDULED.json"}
	if got := h.writerSt.keys(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("stored %v, want %v", got, want)
	}
	if len(h.writerFor) != 1 || h.writerFor[0].KeyID != "W"+keyMarker || len(h.readerFor) != 0 {
		t.Fatalf("writer built %+v, reader built %d times: the publisher uses the put-only identity alone", h.writerFor, len(h.readerFor))
	}
	for _, p := range h.read {
		if p == verifierPath {
			t.Fatal("the publisher read the verifier's credential file")
		}
	}
	if !strings.Contains(stdout, `"msg":"RECORD_ANCHOR_PUBLISHED"`) || !strings.Contains(stdout, `"tenant_id":"ten_aa"`) || !strings.Contains(stdout, `"result":"published"`) {
		t.Fatalf("stdout %q", stdout)
	}
	if h.db.closed != 1 {
		t.Fatal("the database was not released")
	}
	// Replay: a second run writes a second version; nothing is overwritten.
	if code, _, _ := h.exec(t, h.env(), "publish-once"); code != 0 || len(h.writerSt.objects) != 4 {
		t.Fatalf("a second run: exit %d, %d versions, want 4", code, len(h.writerSt.objects))
	}
}

// REQ-AUD-007 (at every benchmark-run boundary): `publish-boundary <run-id>` anchors every tenant's head once as RUN_BOUNDARY with the run's ID, with the writer identity only, and
// prints the same lines and exit codes as publish-once. A run anchors its start and its end under two IDs.
func TestPublishBoundaryAnchorsEveryTenantAsARunBoundaryWithTheWriterAndReadsNoVerifierFile(t *testing.T) {
	h := newHarness()
	code, stdout, stderr := h.exec(t, h.env(), "publish-boundary", "run-42-start")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	want := []string{anchor.TenantPrefix("ten_aa") + "00000000000000000004-RUN_BOUNDARY-run-42-start.json", anchor.TenantPrefix("ten_bb") + "00000000000000000002-RUN_BOUNDARY-run-42-start.json"}
	if got := h.writerSt.keys(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("stored %v, want %v", got, want)
	}
	if len(h.writerFor) != 1 || len(h.readerFor) != 0 {
		t.Fatalf("writer built %d times, reader built %d times: a boundary uses the put-only identity alone", len(h.writerFor), len(h.readerFor))
	}
	for _, p := range h.read {
		if p == verifierPath {
			t.Fatal("the boundary anchor read the verifier's credential file")
		}
	}
	if strings.Count(stdout, `"kind":"RUN_BOUNDARY"`) != 2 || !strings.Contains(stdout, `"msg":"RECORD_ANCHOR_PUBLISHED"`) || !strings.Contains(stdout, `"result":"published"`) {
		t.Fatalf("stdout %q", stdout)
	}
	if code, _, _ := h.exec(t, h.env(), "publish-boundary", "run-42-end"); code != 0 || len(h.writerSt.objects) != 4 {
		t.Fatalf("the end of the run: exit %d, %d versions, want 4: one anchor per tenant per boundary", code, len(h.writerSt.objects))
	}
}

func TestPublishBoundaryNeedsExactlyOneValidRunIDAndStoresNothingWithout(t *testing.T) {
	for _, args := range [][]string{{"publish-boundary"}, {"publish-boundary", "a", "b"}, {"publish-boundary", ""}, {"publish-boundary", "../run"}, {"publish-boundary", "run 1"}, {"publish-boundary", strings.Repeat("a", 65)}} {
		h := newHarness()
		code, stdout, _ := h.exec(t, h.env(), args...)
		if code != 2 || len(h.writerSt.objects) != 0 || strings.Contains(stdout, "RECORD_ANCHOR_PUBLISHED") {
			t.Fatalf("args %q: exit %d, stored %d: want exit 2 and no anchor", args, code, len(h.writerSt.objects))
		}
	}
	for _, args := range [][]string{{"publish-once", "run-1"}, {"verify", "run-1"}, {"status", "run-1"}, {"publish", "run-1"}} {
		if code, _, _ := newHarness().exec(t, newHarness().env(), args...); code != 2 {
			t.Fatalf("args %q: exit %d, want the usage refusal: only publish-boundary takes an argument", args, code)
		}
	}
}

func TestAMissedBoundaryAnchorExitsOneWithTheAlertAndNeverReportsPublished(t *testing.T) {
	h := newHarness()
	h.writerSt.putErr = errors.New(storeErrText)
	code, stdout, stderr := h.exec(t, h.env(), "publish-boundary", "run-9")
	if code != 1 || strings.Count(stdout, `"msg":"RECORD_ANCHOR_MISSED"`) != 2 || strings.Contains(stdout, "RECORD_ANCHOR_PUBLISHED") || !strings.Contains(stdout, `"result":"missed"`) || !strings.Contains(stdout, `"kind":"RUN_BOUNDARY"`) {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if strings.Contains(stdout+stderr, storeErrText) || strings.Contains(stdout+stderr, secretMarker) {
		t.Fatal("the store's own text or a credential reached the output")
	}
}

func TestPublishBoundaryWithNoTenantAnchorsNothingAndIsNotAPass(t *testing.T) {
	h := newHarness()
	h.db.heads = map[string]anchor.Head{}
	if code, stdout, _ := h.exec(t, h.env(), "publish-boundary", "run-1"); code != 2 || !strings.Contains(stdout, `"result":"nothing_to_anchor"`) {
		t.Fatalf("exit %d, stdout %q", code, stdout)
	}
}

func TestPublishBoundaryRefusesWithoutItsSettingsAndInventsNone(t *testing.T) {
	for _, drop := range []string{envDSNFile, envWriterFile, envLimitsFile, envPackID, envRunTimeout} {
		h := newHarness()
		if code, _, _ := h.exec(t, h.env(drop, ""), "publish-boundary", "run-1"); code != 2 || len(h.writerSt.objects) != 0 {
			t.Fatalf("without %s: exit %d, stored %d", drop, code, len(h.writerSt.objects))
		}
	}
}

// SEC-14 A6: an anchor the store did not take is a missed anchor: exit 1, the alert line with identifiers only, never the store's own text.
func TestAMissedAnchorExitsOneWithTheAlertAndNeverTheStoresText(t *testing.T) {
	h := newHarness()
	h.writerSt.putErr = errors.New(storeErrText)
	code, stdout, stderr := h.exec(t, h.env(), "publish-once")
	if code != 1 {
		t.Fatalf("exit %d, want 1; stderr %q", code, stderr)
	}
	if strings.Count(stdout, `"msg":"RECORD_ANCHOR_MISSED"`) != 2 || !strings.Contains(stdout, `"tenant_id":"ten_aa"`) || !strings.Contains(stdout, `"result":"missed"`) {
		t.Fatalf("stdout %q", stdout)
	}
}

func TestATenantListThatCannotBeReadIsAMissedAnchorNotASilentSuccess(t *testing.T) {
	h := newHarness()
	h.db.headsErr = errors.New(storeErrText)
	if code, stdout, _ := h.exec(t, h.env(), "publish-once"); code != 1 || !strings.Contains(stdout, "RECORD_ANCHOR_MISSED") {
		t.Fatalf("exit %d, stdout %q", code, stdout)
	}
}

func TestPublishOnceWithNoTenantAnchorsNothingAndSaysSo(t *testing.T) {
	h := newHarness()
	h.db.heads = map[string]anchor.Head{}
	code, stdout, _ := h.exec(t, h.env(), "publish-once")
	if code != 2 || !strings.Contains(stdout, `"result":"nothing_to_anchor"`) {
		t.Fatalf("exit %d, stdout %q: nothing anchored is not a pass", code, stdout)
	}
}

// REQ-AUD-007 (on a schedule): publish ticks at the configured interval until the process is told to stop, and a stop is a clean exit.
func TestPublishTicksAtTheConfiguredIntervalUntilStopped(t *testing.T) {
	h := newHarness()
	h.cancelAt = 3
	code, stdout, stderr := h.exec(t, h.env(), "publish")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if len(h.waits) != 3 || h.waits[0] != time.Hour || h.waits[2] != time.Hour {
		t.Fatalf("waits %v, want three of the configured interval (1h)", h.waits)
	}
	if strings.Count(stdout, `"msg":"RECORD_ANCHOR_PUBLISHED"`) != 6 || len(h.writerSt.objects) != 6 {
		t.Fatalf("published %d lines, %d versions, want 2 tenants x 3 ticks", strings.Count(stdout, "RECORD_ANCHOR_PUBLISHED"), len(h.writerSt.objects))
	}
}

func TestAPublishLoopThatMissesAnAnchorKeepsTickingAndEndsNonZero(t *testing.T) {
	h := newHarness()
	h.writerSt.putErr = errors.New(storeErrText)
	h.cancelAt = 2
	code, stdout, _ := h.exec(t, h.env(), "publish")
	if code != 1 || strings.Count(stdout, "RECORD_ANCHOR_MISSED") != 4 || len(h.waits) < 2 {
		t.Fatalf("exit %d, waits %v, stdout %q: want the alert on every tick and exit 1 at the stop", code, h.waits, stdout)
	}
}

// REQ-AUD-007 (the verifier's check): verify gives the verifier the anchor checker over the verifier's read-only identity and the result store, and reads no writer file.
func TestVerifyRunsTheVerifierWithTheAnchorCheckOverTheReadOnlyIdentity(t *testing.T) {
	h := newHarness()
	h.db.runner.report = verify.Report{Results: []verify.TenantResult{{TenantID: "ten_aa", Checked: 4, Status: verify.StatusOK, Anchor: verify.AnchorReport{Outcome: verify.AnchorOK, Anchors: 1}}}}
	code, stdout, stderr := h.exec(t, h.env(), "verify")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	r := h.db.runner
	if r.calls != 1 || !r.deadline {
		t.Fatalf("ran %d times, deadline %v", r.calls, r.deadline)
	}
	if c, ok := r.anchors.(anchor.Checker); !ok || c.Reader != anchor.Reader(h.readerSt) || c.Clock == nil {
		t.Fatalf("the verifier's anchor checker is %#v: want the read-only store with the clock", r.anchors)
	}
	if len(h.readerFor) != 1 || h.readerFor[0].KeyID != "V"+keyMarker || len(h.writerFor) != 0 {
		t.Fatalf("reader built %+v, writer built %d times", h.readerFor, len(h.writerFor))
	}
	for _, p := range h.read {
		if p == writerPath || p == limitsPath {
			t.Fatalf("the verify run read %s", p)
		}
	}
	if !strings.Contains(stdout, `"msg":"RECORD_ANCHOR_VERIFY_RESULT"`) || !strings.Contains(stdout, `"result":"clean"`) {
		t.Fatalf("stdout %q", stdout)
	}
}

func TestVerifyExitCodesBreakBeatsNotVerifiedAndUnknownIsNeverAPass(t *testing.T) {
	brk := verify.Finding{TenantID: "ten_aa", Seq: 4, Kind: verify.BreakAnchorTruncated, Detail: storeErrText}
	cases := []struct {
		name   string
		report verify.Report
		finds  []verify.Finding
		err    error
		want   int
		result string
	}{
		{"clean", verify.Report{Results: []verify.TenantResult{{TenantID: "ten_aa", Checked: 4, Status: verify.StatusOK, Anchor: verify.AnchorReport{Outcome: verify.AnchorOK, Anchors: 1}}}}, nil, nil, 0, "clean"},
		{"a tenant with events and no anchor", verify.Report{Results: []verify.TenantResult{{TenantID: "ten_aa", Checked: 4, Status: verify.StatusOK, Anchor: verify.AnchorReport{Outcome: verify.AnchorNone}}}}, nil, nil, 2, "error"},
		{"a tenant with no event and no anchor", verify.Report{Results: []verify.TenantResult{{TenantID: "ten_aa", Checked: 0, Status: verify.StatusOK, Anchor: verify.AnchorReport{Outcome: verify.AnchorNone}}}}, nil, nil, 0, "clean"},
		{"anchors that were not checked", verify.Report{Results: []verify.TenantResult{{TenantID: "ten_aa", Checked: 4, Status: verify.StatusOK, Anchor: verify.AnchorReport{Outcome: verify.AnchorNotChecked}}}}, nil, nil, 2, "error"},
		{"an anchor break", verify.Report{Results: []verify.TenantResult{{TenantID: "ten_aa", Status: verify.StatusBreak, Finding: &brk}}}, []verify.Finding{brk}, nil, 1, "break"},
		{"a break and an unreadable tenant", verify.Report{Results: []verify.TenantResult{{TenantID: "ten_aa", Status: verify.StatusBreak, Finding: &brk}, {TenantID: "ten_bb", Status: verify.StatusError}}}, []verify.Finding{brk}, errors.New(storeErrText), 1, "break"},
		{"an unreadable store", verify.Report{Results: []verify.TenantResult{{TenantID: "ten_aa", Status: verify.StatusError, Anchor: verify.AnchorReport{Outcome: verify.AnchorError}}}}, nil, errors.New(storeErrText), 2, "error"},
		{"no tenant at all", verify.Report{}, nil, nil, 2, "error"},
		{"an error with every tenant ok", verify.Report{Results: []verify.TenantResult{{TenantID: "ten_aa", Status: verify.StatusOK}}}, nil, errors.New(storeErrText), 2, "error"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness()
			h.db.runner.report, h.db.runner.findings, h.db.runner.err = c.report, c.finds, c.err
			code, stdout, _ := h.exec(t, h.env(), "verify")
			if code != c.want || !strings.Contains(stdout, `"result":"`+c.result+`"`) {
				t.Fatalf("exit %d, stdout %q, want %d %s", code, stdout, c.want, c.result)
			}
			if c.want == 1 && (!strings.Contains(stdout, `"msg":"RECORD_CHAIN_BREAK"`) || !strings.Contains(stdout, `"kind":"ANCHOR_TRUNCATED"`) || !strings.Contains(stdout, `"seq":4`)) {
				t.Fatalf("the break line is missing: %q", stdout)
			}
		})
	}
}

func TestAnUnopenableDatabaseIsNotVerifiedAndPrintsNoCredential(t *testing.T) {
	h := newHarness()
	var out, errw bytes.Buffer
	d := h.deps(errors.New("could not connect to " + dsnMarker))
	code := run([]string{"verify"}, func(k string) string { return h.env()[k] }, func(p string) ([]byte, error) { return []byte(h.files[p]), nil }, &out, &errw, d, clock.NewManual(fixedNow))
	if code != 2 || strings.Contains(out.String()+errw.String(), dsnMarker) {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), errw.String())
	}
}

// A1894: the status is read from the stored results. With no result and with no tolerance the state is UNKNOWN, and only CURRENT exits 0.
func TestStatusIsUnknownWithNothingStoredOrNoToleranceAndOnlyCurrentExitsZero(t *testing.T) {
	good := anchorstatus.Record{VerifiedAt: fixedNow.Add(-10 * time.Minute), ChainOutcome: "OK", AnchorOutcome: "OK", Anchors: 3, NewestSeq: ptr(4), NewestAt: ptrT(fixedNow.Add(-30 * time.Minute))}
	cases := []struct {
		name string
		tol  string
		recs map[string]anchorstatus.Record
		want int
		sub  []string
	}{
		{"nothing stored", "10800", nil, 2, []string{`"tenant_id":"ten_aa"`, `"state":"UNKNOWN"`, `"reason":"NO_RESULT"`}},
		{"no tolerance configured", "", map[string]anchorstatus.Record{"ten_aa": good, "ten_bb": good}, 2, []string{`"state":"UNKNOWN"`, `"reason":"TOLERANCE_NOT_SET"`}},
		{"every tenant current", "10800", map[string]anchorstatus.Record{"ten_aa": good, "ten_bb": good}, 0, []string{`"state":"CURRENT"`}},
		{"one tenant stale", "10800", map[string]anchorstatus.Record{"ten_aa": good, "ten_bb": func() anchorstatus.Record { r := good; r.NewestAt = ptrT(fixedNow.Add(-4 * time.Hour)); return r }()}, 1, []string{`"state":"STALE"`, `"reason":"ANCHOR_TOO_OLD"`}},
		{"one tenant unknown and one stale", "10800", map[string]anchorstatus.Record{"ten_bb": func() anchorstatus.Record { r := good; r.AnchorOutcome = "FINDINGS"; r.Findings = 1; return r }()}, 2, []string{`"state":"UNKNOWN"`, `"state":"STALE"`}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness()
			h.db.src = fakeSource{recs: c.recs}
			env := h.env()
			if c.tol != "" {
				env[anchorstatus.EnvTolerance] = c.tol
			}
			code, stdout, _ := h.exec(t, env, "status")
			if code != c.want {
				t.Fatalf("exit %d, want %d; stdout %q", code, c.want, stdout)
			}
			for _, s := range c.sub {
				if !strings.Contains(stdout, s) {
					t.Errorf("stdout lacks %s: %q", s, stdout)
				}
			}
			if len(h.writerFor)+len(h.readerFor) != 0 {
				t.Fatal("the status read built a store client: it reads the stored results only")
			}
		})
	}
}

func TestStatusDoesNotNeedAnyStoreValueAndNeverSaysCurrentWithoutOne(t *testing.T) {
	h := newHarness()
	delete(h.files, writerPath)
	delete(h.files, verifierPath)
	code, stdout, _ := h.exec(t, map[string]string{envDSNFile: dsnPath, envRunTimeout: "60"}, "status")
	if code != 2 || strings.Contains(stdout, "CURRENT") || !strings.Contains(stdout, `"state":"UNKNOWN"`) {
		t.Fatalf("exit %d, stdout %q", code, stdout)
	}
}

func ptr(n int64) *int64          { return &n }
func ptrT(t time.Time) *time.Time { return &t }

var _ = chain.GenesisHash

// A2240 (REQ-AUD-007; OD-06): verify reads the verification login's string to READ and the result writer's own string to write, and hands the verifier the writer's store, not its reading connection.
func TestVerifyWritesItsResultsThroughTheResultWritersOwnLogin(t *testing.T) {
	h := newHarness()
	h.db.runner.report = verify.Report{Results: []verify.TenantResult{{TenantID: "ten_aa", Checked: 4, Status: verify.StatusOK, Anchor: verify.AnchorReport{Outcome: verify.AnchorOK, Anchors: 1}}}}
	if code, _, stderr := h.exec(t, h.env(), "verify"); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if len(h.opened) != 1 || len(h.openedRes) != 1 || strings.Contains(h.opened[0], resMarker) || strings.Contains(h.openedRes[0], dsnMarker) {
		t.Fatalf("reader opened with %v, writer opened with %v: each login uses its own string", h.opened, h.openedRes)
	}
	if h.db.runner.results != verify.ResultStore(h.resDB) {
		t.Fatalf("the verifier's result store is %#v, want the result writer's", h.db.runner.results)
	}
	if h.resClosed != 1 || h.db.closed != 1 {
		t.Fatalf("closed writer %d, reader %d times, want once each", h.resClosed, h.db.closed)
	}
}

// A2240: the other verbs have no use for the writer's string: publish and status never read it nor open it (least privilege per process).
func TestPublishAndStatusNeverReadOrOpenTheResultWritersLogin(t *testing.T) {
	for _, verb := range []string{"publish-once", "status"} {
		h := newHarness()
		h.exec(t, h.env(), verb)
		for _, p := range h.read {
			if p == resultDSNPath {
				t.Fatalf("%s read the result writer's connection string", verb)
			}
		}
		if len(h.openedRes) != 0 {
			t.Fatalf("%s opened the result writer", verb)
		}
	}
}

// A2240: verify refuses the same connection string for both: a verifier that can write its own results is the take-over the separate login prevents. Nothing is opened.
func TestVerifyRefusesTheSameConnectionStringForReadingAndWriting(t *testing.T) {
	h := newHarness()
	h.files[resultDSNPath] = h.files[dsnPath]
	code, _, stderr := h.exec(t, h.env(), "verify")
	if code != 2 || !strings.Contains(stderr, envResultDSNFile) {
		t.Fatalf("exit %d, stderr %q, want exit 2 naming %s", code, stderr, envResultDSNFile)
	}
	if len(h.opened)+len(h.openedRes) != 0 || h.db.runner.calls != 0 {
		t.Fatal("the command opened a connection or ran with one login for both")
	}
}

// A2240: a result writer that cannot be opened (refused by its preflight, or down) is not verified: exit 2, the verifier does not run, no credential printed.
func TestVerifyDoesNotRunWhenTheResultWriterCannotBeOpened(t *testing.T) {
	h := newHarness()
	h.resErr = errors.New("could not connect to " + resMarker)
	code, _, stderr := h.exec(t, h.env(), "verify")
	if code != 2 || h.db.runner.calls != 0 || strings.Contains(stderr, resMarker) {
		t.Fatalf("exit %d, %d runs, stderr %q", code, h.db.runner.calls, stderr)
	}
}

// A2240 (design A2090): a malformed anchor is an ERROR and not a halt. The operator is alerted (the finding line), no tenant is stopped by the command, and the result is not a clean one.
func TestAMalformedAnchorIsAlertedAndTheRunIsNotCleanAndStopsNoOne(t *testing.T) {
	mal := verify.Finding{TenantID: "ten_aa", Seq: 0, Kind: verify.BreakAnchorMalformed, Detail: storeErrText}
	h := newHarness()
	h.db.runner.report = verify.Report{Results: []verify.TenantResult{{TenantID: "ten_aa", Checked: 4, Status: verify.StatusBreak, Finding: &mal, Anchor: verify.AnchorReport{Outcome: verify.AnchorFindings, Anchors: 2, Findings: 1, Malformed: 1}}}}
	h.db.runner.findings = []verify.Finding{mal}
	code, stdout, _ := h.exec(t, h.env(), "verify")
	if code == 0 || !strings.Contains(stdout, `"msg":"RECORD_CHAIN_BREAK"`) || !strings.Contains(stdout, `"kind":"ANCHOR_MALFORMED"`) || strings.Contains(stdout, `"result":"clean"`) {
		t.Fatalf("exit %d, stdout %q: the malformed anchor must be alerted and the run not clean", code, stdout)
	}
}
