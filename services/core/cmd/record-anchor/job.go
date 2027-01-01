package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/anchorstatus"
	"github.com/Noemai-org/noema/services/core/record/verify"
)

// The exit codes. A finding is the result that matters, so it wins over anything that could not be read in the same run. Unknown is never a pass.
const (
	exitOK       = 0 // done, and for status: every tenant CURRENT
	exitFinding  = 1 // a missed anchor, a break or an anchor finding, or for status a STALE tenant
	exitNotKnown = 2 // could not run or could not tell: a setting, the database, the store, nothing to anchor, an UNKNOWN tenant
)

// runner is the verifier as the command uses it.
type runner interface {
	Run(ctx context.Context) (verify.Report, error)
}

// database is the login's view of the Record: the heads to anchor, a verifier, and the stored results.
type database interface {
	anchor.Heads
	verifier(a verify.Alerts, m verify.Metrics, anchors verify.AnchorChecker, clk clock.Clock, results verify.ResultStore, pinned []verify.PinnedKey) runner
	results() anchorstatus.Source
}

// deps is everything the command reaches outside itself, so a test can stand in for each.
type deps struct {
	open func(ctx context.Context, dsn string) (database, func(), error)
	// openResults opens the separate login that writes verification results (A2240).
	openResults func(ctx context.Context, dsn string) (verify.ResultStore, func(), error)
	writer      func(anchor.StoreSettings, clock.Clock) (anchor.Putter, error)
	reader      func(anchor.StoreSettings, clock.Clock) (anchor.Reader, error)
	wait        func(ctx context.Context, d time.Duration) error
	base        func() (context.Context, context.CancelFunc)
}

// out writes one JSON line per call. A line that cannot be written is an error the caller returns, never swallowed.
type out struct{ w io.Writer }

func (o out) line(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = o.w.Write(append(b, '\n'))
	return err
}

func usage(errw io.Writer) int {
	_, _ = fmt.Fprintln(errw, "usage: record-anchor publish | publish-once | publish-boundary <run-id> | verify | status | store-count (every setting is read from the environment and file-mounted files; see README.md)")
	return exitNotKnown
}

// run is the command. It prints identifiers, counts and enums to stdout and fixed sentences to errw: never an error's text, a finding's description, a store value, event content or the
// connection string. It returns the exit code.
func run(args []string, env func(string) string, readFile func(string) ([]byte, error), stdout, errw io.Writer, d deps, clk clock.Clock) int {
	// publish-boundary alone takes an argument, the run's ID; every other verb takes none.
	if len(args) == 0 || len(args) > 2 || (len(args) == 2) != (args[0] == "publish-boundary") {
		return usage(errw)
	}
	o := out{stdout}
	var code int
	switch args[0] {
	case "publish":
		code = publish(env, readFile, o, errw, d, clk, true, "")
	case "publish-once":
		code = publish(env, readFile, o, errw, d, clk, false, "")
	case "publish-boundary":
		if !anchor.ValidRunID(args[1]) { // checked before any setting is read, so a bad one reads and stores nothing
			_, _ = fmt.Fprintln(errw, "record-anchor: the run ID must be 1 to 64 letters, digits, - or _")
			return exitNotKnown
		}
		code = publish(env, readFile, o, errw, d, clk, false, args[1])
	case "verify":
		code = verifyRun(env, readFile, o, errw, d, clk)
	case "status":
		code = statusRun(env, readFile, o, errw, d, clk)
	case "store-count":
		code = storeCount(env, readFile, o, errw, d, clk)
	default:
		return usage(errw)
	}
	return code
}

func refuse(errw io.Writer, err error) int {
	var se settingError
	if errors.As(err, &se) {
		_, _ = fmt.Fprintln(errw, se.Error())
	} else {
		_, _ = fmt.Fprintln(errw, "record-anchor: a setting is not valid")
	}
	return exitNotKnown
}

// sqlState adds the five-character SQLSTATE of a database error, the one part of it that is a fixed code.
func sqlState(err error) string {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && len(pg.Code) == 5 {
		return " (SQLSTATE " + pg.Code + ")"
	}
	return ""
}

func openFailure(err error) string {
	if errors.Is(err, errUnrestrictedLogin) {
		return "record-anchor: refused: the run uses only the verification login (a member of record_verify, not a superuser, with no write privilege on the Record)"
	}
	if errors.Is(err, errVerifierCanWrite) {
		return "record-anchor: refused: the verification login can write a verification result; only the result writer's login may (A2240)"
	}
	if errors.Is(err, errUnrestrictedWriter) {
		return "record-anchor: refused: the result writer must be a member of record_verify_result only, with INSERT on the result table and no other privilege (A2240)"
	}
	return "record-anchor: could not open the verification session" + sqlState(err)
}

// ---- publish and publish-once ------------------------------------------------------------------------------------------------------------------------------------------------------

type publishedDoc struct {
	Msg      string `json:"msg"`
	TenantID string `json:"tenant_id"`
	Seq      int64  `json:"seq"`
	Kind     string `json:"kind"`
}

type missedDoc struct {
	Msg      string `json:"msg"`
	TenantID string `json:"tenant_id"`
	Seq      int64  `json:"seq"`
	Kind     string `json:"kind"`
	Attempts int    `json:"attempts"`
}

type anchorResultDoc struct {
	Msg       string         `json:"msg"`
	Result    string         `json:"result"`
	RunAt     string         `json:"run_at"`
	Published int            `json:"published"`
	Missed    int            `json:"missed"`
	Total     map[string]int `json:"noema_record_anchor_total"`
}

// recorder is the publisher's alert and metric, and a put-only writer that reports each anchor the store took. It writes one line for each; a line that cannot be written is remembered and
// ends the run as an error.
type recorder struct {
	inner     anchor.Putter
	o         out
	published int
	missed    int
	total     map[string]int
	werr      error
}

func (r *recorder) note(err error) {
	if err != nil && r.werr == nil {
		r.werr = err
	}
}

// Put writes through the real writer and, only when the store answered with a version ID, reports the anchor by tenant, sequence and kind (parsed from the key the publisher built).
func (r *recorder) Put(ctx context.Context, key string, body []byte) (anchor.Receipt, error) {
	rc, err := r.inner.Put(ctx, key, body)
	if err != nil || rc.VersionID == "" {
		return rc, err
	}
	r.published++
	tenant, seq, kind := parseKey(key)
	r.note(r.o.line(publishedDoc{Msg: "RECORD_ANCHOR_PUBLISHED", TenantID: tenant, Seq: seq, Kind: kind}))
	return rc, nil
}

// parseKey reads tenant, sequence and kind out of anchors/v1/<tenant>/<seq>-<KIND>[-<run>].json, which the publisher builds from a validated document.
func parseKey(key string) (tenant string, seq int64, kind string) {
	parts := strings.Split(key, "/")
	if len(parts) != 4 {
		return "", 0, ""
	}
	name := strings.TrimSuffix(parts[3], ".json")
	seqStr, rest, _ := strings.Cut(name, "-")
	n, _ := strconv.ParseInt(seqStr, 10, 64)
	kind, _, _ = strings.Cut(rest, "-")
	return parts[2], n, kind
}

func (r *recorder) AnchorMissed(_ context.Context, m anchor.Missed) error {
	r.missed++
	return r.o.line(missedDoc{Msg: "RECORD_ANCHOR_MISSED", TenantID: m.TenantID, Seq: m.Seq, Kind: string(m.Kind), Attempts: m.Attempts})
}

func (r *recorder) Anchor(kind, result string) { r.total[kind+"/"+result]++ }

// publish runs the publisher: a loop of scheduled ticks, one scheduled tick, or (boundaryRunID set) one RUN_BOUNDARY anchor of every tenant's head for that run (REQ-AUD-007).
func publish(env func(string) string, readFile func(string) ([]byte, error), o out, errw io.Writer, d deps, clk clock.Clock, loop bool, boundaryRunID string) int {
	dsnValue, err := dsn(env, readFile)
	if err != nil {
		return refuse(errw, err)
	}
	store, err := storeSettings(env, readFile, envWriterFile)
	if err != nil {
		return refuse(errw, err)
	}
	cfg, err := schedule(env, readFile)
	if err != nil {
		return refuse(errw, err)
	}
	var timeout time.Duration
	if !loop {
		if timeout, err = runTimeout(env); err != nil {
			return refuse(errw, err)
		}
	}
	writer, err := d.writer(store, clk)
	if err != nil {
		_, _ = fmt.Fprintln(errw, "record-anchor: the store client could not be built from the writer settings")
		return exitNotKnown
	}
	base, stop := d.base()
	defer stop()
	ctx := base
	if !loop {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(base, timeout)
		defer cancel()
	}
	db, closeDB, err := d.open(ctx, dsnValue)
	if err != nil {
		_, _ = fmt.Fprintln(errw, openFailure(err))
		return exitNotKnown
	}
	defer closeDB()
	rec := &recorder{inner: writer, o: o, total: map[string]int{}}
	pub := &anchor.Publisher{Heads: db, Store: rec, Clock: clk, Alerts: rec, Metrics: rec, Config: cfg, Wait: d.wait}
	var runErr error
	switch {
	case loop:
		runErr = pub.Run(ctx)
	case boundaryRunID != "":
		_, runErr = pub.Boundary(ctx, boundaryRunID)
	default:
		_, runErr = pub.Tick(ctx)
	}
	return finishPublish(o, errw, rec, runErr, loop, clk)
}

// finishPublish maps what happened to the result line and the exit code. A stop on a signal is a clean end; a missed anchor is exit 1; a publisher that could not run, a write that failed, or a run
// that anchored nothing is exit 2.
func finishPublish(o out, errw io.Writer, rec *recorder, runErr error, loop bool, clk clock.Clock) int {
	result, code := "published", exitOK
	switch {
	case errors.Is(runErr, anchor.ErrMissed) || rec.missed > 0:
		result, code = "missed", exitFinding
	case runErr != nil && !(loop && errors.Is(runErr, context.Canceled)):
		result, code = "error", exitNotKnown
		_, _ = fmt.Fprintln(errw, "record-anchor: the publisher could not run to the end")
	case loop:
		result = "stopped"
	case rec.published == 0:
		result, code = "nothing_to_anchor", exitNotKnown
	}
	if err := o.line(anchorResultDoc{Msg: "RECORD_ANCHOR_RESULT", Result: result, RunAt: clk.Now().Format(time.RFC3339), Published: rec.published, Missed: rec.missed, Total: rec.total}); err != nil || rec.werr != nil {
		_, _ = fmt.Fprintln(errw, "record-anchor: an output line could not be written")
		if code == exitOK {
			return exitNotKnown
		}
	}
	return code
}

// ---- verify ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------

type breakDoc struct {
	Msg      string `json:"msg"`
	TenantID string `json:"tenant_id"`
	Seq      int64  `json:"seq"`
	Kind     string `json:"kind"`
}

type verifyResultDoc struct {
	Msg             string         `json:"msg"`
	Result          string         `json:"result"`
	RunAt           string         `json:"run_at"`
	Tenants         int            `json:"tenants"`
	Events          int64          `json:"events"`
	Breaks          int            `json:"breaks"`
	AnchorsChecked  int            `json:"anchors_checked"`
	ChainBreakTotal map[string]int `json:"noema_record_chain_break_total"`
}

// alerts writes one RECORD_CHAIN_BREAK line per finding: identifiers and an enum, never the finding's description (REQ-AUD-005).
type alerts struct{ o out }

func (a alerts) ChainBreak(_ context.Context, f verify.Finding) error {
	return a.o.line(breakDoc{Msg: "RECORD_CHAIN_BREAK", TenantID: f.TenantID, Seq: f.Seq, Kind: string(f.Kind)})
}

// metrics counts noema_record_chain_break_total{kind}.
type metrics struct{ n map[string]int }

func (m metrics) ChainBreak(kind string) { m.n[kind]++ }

// anchored is true for a tenant whose chain verified and whose anchors were compared and found: with anchors that all match, or with no anchor at all and no event to anchor. A tenant with events and
// no anchor, an unreadable store and an unchecked store are not anchored, so they never read as a clean run.
func anchored(r verify.TenantResult) bool {
	return r.Status == verify.StatusOK && (r.Anchor.Outcome == verify.AnchorOK || (r.Anchor.Outcome == verify.AnchorNone && r.Checked == 0))
}

func verifyRun(env func(string) string, readFile func(string) ([]byte, error), o out, errw io.Writer, d deps, clk clock.Clock) int {
	dsnValue, err := dsn(env, readFile)
	if err != nil {
		return refuse(errw, err)
	}
	resultValue, err := resultDSN(env, readFile, dsnValue)
	if err != nil {
		return refuse(errw, err)
	}
	store, err := storeSettings(env, readFile, envVerifierFile)
	if err != nil {
		return refuse(errw, err)
	}
	timeout, err := runTimeout(env)
	if err != nil {
		return refuse(errw, err)
	}
	pinned, err := pinnedCorrectionKeys(env, readFile)
	if err != nil {
		return refuse(errw, err)
	}
	reader, err := d.reader(store, clk)
	if err != nil {
		_, _ = fmt.Fprintln(errw, "record-anchor: the store client could not be built from the verifier settings")
		return exitNotKnown
	}
	base, stop := d.base()
	defer stop()
	ctx, cancel := context.WithTimeout(base, timeout)
	defer cancel()
	db, closeDB, err := d.open(ctx, dsnValue)
	if err != nil {
		_, _ = fmt.Fprintln(errw, openFailure(err))
		return exitNotKnown
	}
	defer closeDB()
	results, closeResults, err := d.openResults(ctx, resultValue)
	if err != nil {
		_, _ = fmt.Fprintln(errw, openFailure(err))
		return exitNotKnown
	}
	defer closeResults()
	m := metrics{n: map[string]int{}}
	rep, runErr := db.verifier(alerts{o}, m, anchor.Checker{Reader: reader, Clock: clk}, clk, results, pinned).Run(ctx)
	doc := verifyResultDoc{Msg: "RECORD_ANCHOR_VERIFY_RESULT", Result: "clean", RunAt: clk.Now().Format(time.RFC3339), Tenants: len(rep.Results), ChainBreakTotal: m.n}
	allAnchored := len(rep.Results) > 0
	for _, r := range rep.Results {
		doc.Events += r.Checked
		doc.AnchorsChecked += r.Anchor.Anchors
		if r.Status == verify.StatusBreak {
			doc.Breaks++
		}
		allAnchored = allAnchored && anchored(r)
	}
	code := exitOK
	switch {
	case doc.Breaks > 0:
		doc.Result, code = "break", exitFinding
	case runErr != nil || !rep.Clean() || !allAnchored:
		doc.Result, code = "error", exitNotKnown
		_, _ = fmt.Fprintln(errw, "record-anchor: the verification did not complete, or a tenant is not anchored"+sqlState(runErr))
	}
	if err := o.line(doc); err != nil && code == exitOK {
		_, _ = fmt.Fprintln(errw, "record-anchor: the result could not be written")
		return exitNotKnown
	}
	return code
}

// ---- status ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------

type statusDoc struct {
	Msg            string `json:"msg"`
	TenantID       string `json:"tenant_id"`
	State          string `json:"state"`
	Reason         string `json:"reason,omitempty"`
	LastResult     string `json:"last_result"`
	LastAnchorAt   string `json:"last_anchor_at,omitempty"`
	LastAnchorSeq  *int64 `json:"last_anchor_seq,omitempty"`
	LastVerifiedAt string `json:"last_verified_at,omitempty"`
}

type statusResultDoc struct {
	Msg     string `json:"msg"`
	Result  string `json:"result"`
	RunAt   string `json:"run_at"`
	Current int    `json:"current"`
	Stale   int    `json:"stale"`
	Unknown int    `json:"unknown"`
}

func stamp(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// statusRun reads the stored results and prints each tenant's status. It reads no store and needs no store value: with none stored, or no tolerance set, every tenant is UNKNOWN. Only a run in
// which every tenant is CURRENT exits 0.
func statusRun(env func(string) string, readFile func(string) ([]byte, error), o out, errw io.Writer, d deps, clk clock.Clock) int {
	dsnValue, err := dsn(env, readFile)
	if err != nil {
		return refuse(errw, err)
	}
	timeout, err := runTimeout(env)
	if err != nil {
		return refuse(errw, err)
	}
	tolerance, tolErr := anchorstatus.ToleranceFromEnv(env) // an absent tolerance is not a refusal: every tenant is then UNKNOWN, TOLERANCE_NOT_SET
	if tolErr != nil {
		tolerance = 0
	}
	base, stop := d.base()
	defer stop()
	ctx, cancel := context.WithTimeout(base, timeout)
	defer cancel()
	db, closeDB, err := d.open(ctx, dsnValue)
	if err != nil {
		_, _ = fmt.Fprintln(errw, openFailure(err))
		return exitNotKnown
	}
	defer closeDB()
	tenants, err := db.Tenants(ctx)
	if err != nil {
		_, _ = fmt.Fprintln(errw, "record-anchor: the tenants could not be listed"+sqlState(err))
		return exitNotKnown
	}
	sort.Strings(tenants)
	rd := anchorstatus.Reader{Source: db.results(), Clock: clk, Tolerance: tolerance}
	res := statusResultDoc{Msg: "RECORD_ANCHOR_STATUS_RESULT", RunAt: clk.Now().Format(time.RFC3339)}
	failed := len(tenants) == 0
	for _, id := range tenants {
		st, err := rd.Read(ctx, id)
		if err != nil {
			failed = true
		}
		switch st.State {
		case anchorstatus.Current:
			res.Current++
		case anchorstatus.Stale:
			res.Stale++
		default:
			res.Unknown++
		}
		if werr := o.line(statusDoc{Msg: "RECORD_ANCHOR_STATUS", TenantID: id, State: string(st.State), Reason: string(st.Reason), LastResult: string(st.LastResult),
			LastAnchorAt: stamp(st.LastAnchorAt), LastAnchorSeq: st.LastAnchorSeq, LastVerifiedAt: stamp(st.LastVerifiedAt)}); werr != nil {
			failed = true
		}
	}
	code := exitOK
	switch {
	case failed || res.Unknown > 0:
		res.Result, code = "unknown", exitNotKnown
	case res.Stale > 0:
		res.Result, code = "stale", exitFinding
	default:
		res.Result = "current"
	}
	if err := o.line(res); err != nil && code == exitOK {
		_, _ = fmt.Fprintln(errw, "record-anchor: the result could not be written")
		return exitNotKnown
	}
	return code
}

// ---- store-count ------------------------------------------------------------------------------------------------------------------------------------------------------------------

type storeListingDoc struct {
	Msg     string `json:"msg"`
	Anchors int    `json:"anchors"`
	Tenants int    `json:"tenants"`
}

// storeCount lists the anchors of every tenant in the store with the verifier's read-only identity and prints the count, so that the first publish (which has nothing to verify against)
// can be told from a populated store by a listing and never by a guess (REC-07, ruling 5 of 1 Jan 2027). A store that could not be read, or no tenant to list, prints no count and exits
// as not known: "zero" is said only of a store that was read and held none. It writes nothing and stores no result.
func storeCount(env func(string) string, readFile func(string) ([]byte, error), o out, errw io.Writer, d deps, clk clock.Clock) int {
	dsnValue, err := dsn(env, readFile)
	if err != nil {
		return refuse(errw, err)
	}
	store, err := storeSettings(env, readFile, envVerifierFile)
	if err != nil {
		return refuse(errw, err)
	}
	timeout, err := runTimeout(env)
	if err != nil {
		return refuse(errw, err)
	}
	reader, err := d.reader(store, clk)
	if err != nil {
		_, _ = fmt.Fprintln(errw, "record-anchor: the store client could not be built from the verifier settings")
		return exitNotKnown
	}
	base, stop := d.base()
	defer stop()
	ctx, cancel := context.WithTimeout(base, timeout)
	defer cancel()
	db, closeDB, err := d.open(ctx, dsnValue)
	if err != nil {
		_, _ = fmt.Fprintln(errw, openFailure(err))
		return exitNotKnown
	}
	defer closeDB()
	tenants, err := db.Tenants(ctx)
	if err != nil || len(tenants) == 0 {
		_, _ = fmt.Fprintln(errw, "record-anchor: the tenants could not be listed, or there are none"+sqlState(err))
		return exitNotKnown
	}
	sort.Strings(tenants)
	checker := anchor.Checker{Reader: reader, Clock: clk}
	total := 0
	for _, id := range tenants {
		versions, err := checker.List(ctx, id)
		if err != nil {
			_, _ = fmt.Fprintln(errw, "record-anchor: the store could not be listed")
			return exitNotKnown
		}
		total += len(versions)
	}
	if err := o.line(storeListingDoc{Msg: "RECORD_ANCHOR_STORE_LISTING", Anchors: total, Tenants: len(tenants)}); err != nil {
		_, _ = fmt.Fprintln(errw, "record-anchor: the result could not be written")
		return exitNotKnown
	}
	return exitOK
}
