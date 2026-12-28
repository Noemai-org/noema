package outcomee2e_test

// PLT-12 slice 4 (REQ-OPS-002, REQ-TST-007, REQ-EXE-008; INV-03, INV-07, INV-11, AGENT-08): the OPS-03 drills that were not tests before this slice, as short deterministic tests on the
// real stack: the kill switch turned on and off while writes are in flight, the rollback of a release (a policy release rolled forward, and an older program refused by the migrated
// schema), and a soak of many writes over two simulated hours. Time is the simulated clock; no drill waits in real time for anything but the target's own faults. Each drill
// logs one DRILL_RESULT line with what it measured. The measured times are the sandbox's for a SYNTHETIC dataset: they are not an RTO (none is set, D-19) and the real two-hour soak is
// not run here. SYNTHETIC.

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/execution/signing/signingtest"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// oneTenantLogin gives the control plane the admin emitter login of the stack's tenant, and no other.
type oneTenantLogin struct{ pool *pgxpool.Pool }

func (l oneTenantLogin) For(tenantID string) (controlplane.Beginner, error) {
	if tenantID != tenant {
		return nil, fmt.Errorf("no admin login for %s", tenantID)
	}
	return l.pool, nil
}

var (
	drillAdmin    = controlplane.Caller{Role: controlplane.RoleAdmin, PrincipalID: "usr_admin1"}
	drillVerifier = controlplane.Caller{Role: controlplane.RoleVerify, PrincipalID: "usr_verify1"}
	drillPerson   = controlplane.Caller{Role: controlplane.RoleAdmin, PrincipalID: "usr_admin1", Person: &controlplane.Person{TokenID: "tok_drill1", MayClear: true, FreshSignIn: true}} // a clear needs a person (A2268)
)

// controlPlane is the real kill switch of the stack's tenant: the same Switch the operations listener calls, on the tenant's own admin emitter login.
func (s *stack) controlPlane(t *testing.T) *controlplane.Switch {
	t.Helper()
	signers := recordsig.All(t, s.admin, "outcome-e2e", map[string]chain.Signer{"core-execution": signingtest.Ring(t, 1)})
	return &controlplane.Switch{Logins: oneTenantLogin{pool: testpg.EmitterLogin(t, s.admin, s.dsn, tenant, "admin")},
		Appender: &chain.Appender{Clock: s.clk, IDs: ids.New(s.clk, nil), Signers: signers}, Timeout: 10 * time.Second, Clock: s.clk}
}

// killSwitchSeqs are the chain positions of the tenant's KILL_SWITCH_CHANGED events, in order, with the value each set.
func (s *stack) killSwitchSeqs(t *testing.T) (seqs []int64, on []bool) {
	t.Helper()
	rows, err := s.admin.Query(bg(t), `SELECT seq, (payload->>'kill_switch')::boolean FROM record_event WHERE tenant_id = $1 AND event_type = 'KILL_SWITCH_CHANGED' ORDER BY seq`, tenant)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var seq int64
		var v bool
		if err := rows.Scan(&seq, &v); err != nil {
			t.Fatal(err)
		}
		seqs, on = append(seqs, seq), append(on, v)
	}
	return seqs, on
}

// present executes a grant and, when the database refuses the spend and says so (ErrSpendRetryable, the retryable DEPENDENCY_UNAVAILABLE: nothing was spent or dispatched), presents
// the same grant again, as the edge's caller does, a bounded number of times. The spend is serializable, so under load the database may refuse it.
func present(t *testing.T, ctl *controller.Controller, grant string, retried *atomic.Int32) (controller.Outcome, error) {
	t.Helper()
	var out controller.Outcome
	var err error
	for try := 0; try < 8; try++ {
		if out, err = ctl.Execute(within(t, time.Minute), tenant, grant); !errors.Is(err, controller.ErrSpendRetryable) {
			break
		}
		retried.Add(1)
	}
	return out, err
}

type drillResult struct {
	grant string
	out   controller.Outcome
	err   error
}

// REQ-OPS-002, REQ-EXE-008, INV-03, INV-11 (OPS-03: the kill switch on and off under load): six writes finish, six more have passed the kill-switch check of E6 and are held at E7
// by a barrier when the person turns the switch on, and twelve have not started. With the switch on, no write is spent after it in the Record, whatever stage it was at: the six
// that had read "enabled" are stopped by the second read inside the spend, the rest at E6. A person who is not an administrator cannot clear it and the refusal is recorded.
// The administrator clears it, with the two events the PERD asks for, and new grants write again.
func TestTheKillSwitchOnAndOffUnderLoadSpendsNothingAfterItIsOnAndWritesResumeWhenItIsCleared(t *testing.T) {
	const total, free, workers = 24, 6, 6
	s := newStack(t, startMockCase(t))
	sw := s.controlPlane(t)
	grants := make([]string, total)
	for i := range grants {
		g, err := s.trust.issueCreateFor(bg(t), fmt.Sprintf("TXK%02d", i))
		if err != nil {
			t.Fatal(err)
		}
		grants[i] = g
	}

	var reached, retried atomic.Int32
	held := make(chan struct{}, total)
	release := make(chan struct{})
	ctl := *s.ctl
	ctl.Boundary = func(p controller.Point) error {
		if p == controller.PointAfterE7 && reached.Add(1) > free {
			held <- struct{}{}
			<-release
		}
		return nil
	}
	next := make(chan string, total)
	for _, g := range grants {
		next <- g
	}
	close(next)
	results := make(chan drillResult, total)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for g := range next {
				out, err := present(t, &ctl, g, &retried)
				results <- drillResult{g, out, err}
			}
		}()
	}
	for i := 0; i < workers; i++ { // every worker is held at E7, having read "enabled" at E6
		select {
		case <-held:
		case <-time.After(time.Minute):
			t.Fatalf("only %d of %d workers reached the barrier", i, workers)
		}
	}
	onAt := wallNow()
	if err := sw.Set(within(t, 30*time.Second), tenant, "corr_killdrill", drillAdmin); err != nil {
		t.Fatalf("the switch could not be turned on under load: %v", err)
	}
	setLatency := wallSince(onAt)
	close(release)
	wg.Wait()
	close(results)

	executed, disabled, other := 0, 0, 0
	for r := range results {
		switch {
		case r.err == nil && r.out.Receipt != nil:
			executed++
		case r.err == nil && r.out.Void == controller.VoidWritesDisabled:
			disabled++
		default:
			other++
			t.Errorf("grant %s ended %+v, %v; want a receipt (before the switch) or the void WRITES_DISABLED", r.grant, r.out, r.err)
		}
	}
	// Every write ends one of two ways, and the ones held at E7 ended the second: executed before the switch, or refused by it. A presentation that the database asked to be made
	// again counts as the same write (retried).
	if executed < 1 || executed > free || executed+disabled != total || disabled < workers || other != 0 {
		t.Fatalf("executed %d, disabled %d, other %d of %d; want at least one executed before the switch (at most %d), the %d held writes among those refused, and nothing else", executed, disabled, other, total, free, workers)
	}
	seqs, on := s.killSwitchSeqs(t)
	if len(seqs) != 1 || !on[0] {
		t.Fatalf("KILL_SWITCH_CHANGED events %v %v; want one, turning the switch on", seqs, on)
	}
	var lastSpend, lastAttempt int64
	if err := s.admin.QueryRow(bg(t), `SELECT coalesce(max(seq) FILTER (WHERE event_type = 'GRANT_SPENT'), 0), coalesce(max(seq) FILTER (WHERE event_type = 'DISPATCH_ATTEMPTED'), 0) FROM record_event WHERE tenant_id = $1`, tenant).Scan(&lastSpend, &lastAttempt); err != nil {
		t.Fatal(err)
	}
	if lastSpend > seqs[0] || lastAttempt > seqs[0] {
		t.Fatalf("a spend (seq %d) or a dispatch (seq %d) follows the switch being turned on (seq %d) in the Record", lastSpend, lastAttempt, seqs[0])
	}
	wantEvents(t, "with the switch on", s.eventCounts(t), map[string]int{"GRANT_SPENT": executed, "DISPATCH_ATTEMPTED": executed, "RECEIPT": executed, "GRANT_VOIDED": disabled})
	if r, c := s.totalCreates(t); r != executed || c != executed {
		t.Fatalf("the target received %d creates and committed %d, want %d of each: none after the switch", r, c, executed)
	}

	// A caller that may only set the switch cannot clear it; the refusal is on the Record and the switch stays on.
	if err := sw.Clear(within(t, 30*time.Second), tenant, "corr_killdrill", drillVerifier); err == nil {
		t.Fatal("the verification login cleared the kill switch")
	}
	probe, err := s.trust.issueCreateFor(bg(t), "TXKPROBE")
	if err != nil {
		t.Fatal(err)
	}
	if out, err := ctl.Execute(bg(t), tenant, probe); err != nil || out.Void != controller.VoidWritesDisabled {
		t.Fatalf("with the clear refused the probe returned %+v, %v; want WRITES_DISABLED", out, err)
	}
	if n := s.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'SECURITY_EVENT' AND body->>'kind' = 'KILL_SWITCH_CLEAR_REFUSED'`, tenant); n != 1 {
		t.Fatalf("KILL_SWITCH_CLEAR_REFUSED events %d, want 1", n)
	}

	clearAt := wallNow()
	if err := sw.Clear(within(t, 30*time.Second), tenant, "corr_killdrill", drillPerson); err != nil {
		t.Fatalf("the administrator could not clear the switch: %v", err)
	}
	const after = 6
	fresh := make([]string, after)
	for i := range fresh {
		if fresh[i], err = s.trust.issueCreateFor(bg(t), fmt.Sprintf("TXR%02d", i)); err != nil {
			t.Fatal(err)
		}
	}
	var wg2 sync.WaitGroup
	var resumed atomic.Int32
	for _, g := range fresh {
		wg2.Add(1)
		go func() {
			defer wg2.Done()
			if out, err := present(t, &ctl, g, &retried); err == nil && out.Receipt != nil && out.Void == "" {
				resumed.Add(1)
			}
		}()
	}
	wg2.Wait()
	resumeTime := wallSince(clearAt)
	if int(resumed.Load()) != after {
		t.Fatalf("%d of %d writes completed after the switch was cleared", resumed.Load(), after)
	}
	seqs, on = s.killSwitchSeqs(t)
	if len(seqs) != 2 || !on[0] || on[1] {
		t.Fatalf("KILL_SWITCH_CHANGED events %v %v; want on, then off", seqs, on)
	}
	if n := s.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'SECURITY_EVENT' AND body->>'kind' = 'KILL_SWITCH_CLEARED'`, tenant); n != 1 {
		t.Fatalf("KILL_SWITCH_CLEARED events %d, want 1", n)
	}
	if r, c := s.totalCreates(t); r != executed+after || c != executed+after {
		t.Fatalf("the target received %d creates and committed %d, want %d of each", r, c, executed+after)
	}
	wantEvents(t, "after the switch is cleared", s.eventCounts(t), map[string]int{"GRANT_SPENT": executed + after, "DISPATCH_ATTEMPTED": executed + after, "RECEIPT": executed + after})
	s.chainClean(t)
	t.Logf("DRILL_RESULT drill=kill_switch_under_load set_ms=%d resume_ms=%d (from the clear to %d writes complete) in_flight_at_set=%d executed_before=%d refused_by_switch=%d retried_presentations=%d clock=wall dataset=SYNTHETIC-sandbox", setLatency.Milliseconds(), resumeTime.Milliseconds(), after, workers, executed, disabled, retried.Load())
}

// REQ-OPS-002, REQ-TRU-005, INV-03 (OPS-03: the rollback of a release, policy side): a bad policy release 2.0 is live and a grant decided under it is waiting. The release is rolled
// back by publishing the previous document again as a new version, 3.0, never by moving the version back: the downgrade is refused. The grant of the bad release is voided at E4
// before any write, a grant decided under the rolled-back release writes once, and the Record shows every publication.
func TestARolledBackPolicyReleaseVoidsTheBadReleasesGrantsAndTheRolledBackReleaseWrites(t *testing.T) {
	s := newStack(t, startMockCase(t))
	s.useStoreBinder(t)
	for _, v := range []string{"1.0", "2.0"} {
		if err := s.publish(t, v); err != nil {
			t.Fatal(err)
		}
	}
	bad, err := s.trust.issueCreateAt(bg(t), "2.0")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.publish(t, "1.0"); err == nil {
		t.Fatal("the rollback was done by moving the version back: the downgrade was published")
	}
	began := wallNow()
	if err := s.publish(t, "3.0"); err != nil { // the previous document, published again as the next version
		t.Fatalf("the rollback publication was refused: %v", err)
	}
	out, err := s.ctl.Execute(bg(t), tenant, bad)
	if err != nil || out.Void != controller.VoidPolicySuperseded || out.Receipt != nil {
		t.Fatalf("the grant of the bad release returned %+v, %v; want POLICY_SUPERSEDED and no write", out, err)
	}
	if r, _ := s.totalCreates(t); r != 0 {
		t.Fatalf("the bad release's grant reached the target: %d creates", r)
	}
	good, err := s.trust.issueCreateAt(bg(t), "3.0")
	if err != nil {
		t.Fatal(err)
	}
	if out, err = s.ctl.Execute(bg(t), tenant, good); err != nil || out.Receipt == nil || out.Void != "" {
		t.Fatalf("a grant decided under the rolled-back release returned %+v, %v; want one write", out, err)
	}
	rolledBack := wallSince(began)
	if r, c := s.totalCreates(t); r != 1 || c != 1 {
		t.Fatalf("the target received %d creates and committed %d, want 1 and 1", r, c)
	}
	wantEvents(t, "after the rollback", s.eventCounts(t), map[string]int{"POLICY_PUBLISHED": 3, "GRANT_VOIDED": 1, "GRANT_SPENT": 1, "RECEIPT": 1})
	s.chainClean(t)
	t.Logf("DRILL_RESULT drill=release_rollback_policy rollback_ms=%d (from the rollback publication to the first write under it) clock=wall dataset=SYNTHETIC-sandbox", rolledBack.Milliseconds())
}

// REQ-OPS-002, REQ-DATA-001 (OPS-03: the rollback of a release, program side): the schema is forward-only, so a program rolled back to an older image meets a database that has
// applied migrations the old image does not carry. The migration runner refuses that and changes nothing: the old image must not run against a schema it does not know, and the
// way back is a restore or a new forward migration, never an edit. The drill uses the real migrations: the older image is the same migrations without the newest two.
func TestAnOlderProgramAgainstTheNewerMigratedSchemaIsRefusedAndTheDatabaseIsUnchanged(t *testing.T) {
	admin, _ := testpg.NewDatabase(t)
	if _, err := db.Migrate(bg(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	newest := latestTwoMigrations(t)
	older := fstest.MapFS{}
	entries, err := migrations.FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() || e.Name() == newest[0] || e.Name() == newest[1] {
			continue
		}
		raw, err := migrations.FS.ReadFile(e.Name())
		if err != nil {
			t.Fatal(err)
		}
		older[e.Name()] = &fstest.MapFile{Data: raw}
	}
	before := fingerprint(t, admin)
	began := wallNow()
	applied, refusal := db.Migrate(bg(t), admin, older)
	if refusal == nil {
		t.Fatalf("the older image migrated the newer schema (applied %v): it must be refused", applied)
	}
	refused := wallSince(began)
	t.Logf("the older image's migration is refused with: %v", refusal)
	if onlySrc, onlyDst := diffLines(before, fingerprint(t, admin)); len(onlySrc)+len(onlyDst) > 0 {
		t.Fatalf("the refused migration changed the database: %d lines gone (first %q), %d new (first %q)", len(onlySrc), first(onlySrc), len(onlyDst), first(onlyDst))
	}
	// The current image still migrates it, as a no-op.
	if applied, err := db.Migrate(bg(t), admin, migrations.FS); err != nil || len(applied) != 0 {
		t.Fatalf("the current image after the refusal: applied %v, %v; want nothing to apply", applied, err)
	}
	t.Logf("DRILL_RESULT drill=release_rollback_program refused_ms=%d older_image_lacks=%v clock=wall dataset=SYNTHETIC-sandbox", refused.Milliseconds(), newest)
}

// verifyFor is verify for a write on another transaction: the bindings of the request name that transaction.
func (s *stack) verifyFor(t *testing.T, receiptID, ref string) (verifier.Result, error) {
	t.Helper()
	s.clk.jump(time.Duration(s.def.SettleWindowSecs+1) * time.Second)
	req := s.request
	req.TransactionRef = ref
	req.Bindings = map[string]string{"subject_resource": ref, "intent_id": intentRef}
	req.ReceiptID = receiptID
	req.VerificationID = "obx_" + receiptID[len("rcp_"):]
	return s.v.Verify(bg(t), req)
}

func latestTwoMigrations(t *testing.T) [2]string {
	t.Helper()
	entries, err := migrations.FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && len(e.Name()) > 4 && e.Name()[len(e.Name())-4:] == ".sql" {
			names = append(names, e.Name())
		}
	}
	if len(names) < 3 {
		t.Fatalf("only %d migrations", len(names))
	}
	return [2]string{names[len(names)-1], names[len(names)-2]}
}

// REQ-TST-007, REQ-OPS-002, INV-03, INV-07, AGENT-07, AGENT-08 (OPS-03: restart mid-workflow and soak, in a short form): one hundred and twenty independent writes, one a simulated minute
// apart, so two simulated hours, through the real stack with the target's own faults (a lost reply, a 503, a write that never commits, a dropped response), the kill switch on for a
// few writes, a process death after a dispatch and a restart that recovers from the Record. At the end, over the whole run: the target never holds two cases for one write; every
// spend has exactly one dispatch attempt and, after recovery, exactly one receipt; every dispatch the target received is on the Record; every unknown outcome is verified by key and
// agrees with the target's own state; the chain verifies; and the database holds no more connections than the pool allows. The real two-hour soak is not run here.
func TestAShortSoakOverTwoSimulatedHoursKeepsEveryInvariantOfTheWritePath(t *testing.T) {
	const writes = 120
	s := newStack(t, startMockCase(t))
	sw := s.controlPlane(t)
	s.bench.loadPlan(t, planWith(t, "fp_plt12_soak_v1",
		faultAt("create_case", "TIMEOUT_AFTER_COMMIT", 10, map[string]any{"delay_ms": 1100}),
		faultAt("create_case", "HTTP_5XX", 30, map[string]any{"status": 503}),
		faultAt("create_case", "TIMEOUT_BEFORE_COMMIT", 60, map[string]any{"delay_ms": 1100}),
		faultAt("create_case", "DROP_RESPONSE", 90, map[string]any{})))
	startedAt := s.clk.Now()
	type write struct {
		ref, grant string
		out        controller.Outcome
		crashed    bool
	}
	var done []write
	crashAt, killOn, killOff := 50, 20, 24
	for i := 0; i < writes; i++ {
		s.clk.jump(time.Minute)
		switch i {
		case killOn:
			if err := sw.Set(bg(t), tenant, "corr_soak", drillAdmin); err != nil {
				t.Fatal(err)
			}
		case killOff:
			if err := sw.Clear(bg(t), tenant, "corr_soak", drillPerson); err != nil {
				t.Fatal(err)
			}
		}
		ref := fmt.Sprintf("TXS%03d", i)
		g, err := s.trust.issueCreateFor(bg(t), ref)
		if err != nil {
			t.Fatal(err)
		}
		w := write{ref: ref, grant: g}
		ctl := *s.ctl
		if i == crashAt {
			ctl.Boundary = func(p controller.Point) error {
				if p == controller.PointAfterDispatch {
					return controller.ErrCrash
				}
				return nil
			}
		}
		out, err := ctl.Execute(bg(t), tenant, g)
		switch {
		case i == crashAt:
			if err != controller.ErrCrash {
				t.Fatalf("write %d: %v, want the injected crash", i, err)
			}
			w.crashed = true
			fresh := *s.ctl // the restart: a new controller that remembers nothing
			if n, err := fresh.Recover(bg(t), tenant); err != nil || n != 1 {
				t.Fatalf("the restart's Recover wrote %d receipts (%v), want 1", n, err)
			}
		case err != nil:
			t.Fatalf("write %d: %v", i, err)
		}
		w.out = out
		done = append(done, w)
		if i%10 == 9 {
			if _, err := s.ctl.Recover(bg(t), tenant); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := s.ctl.Recover(bg(t), tenant); err != nil {
		t.Fatal(err)
	}
	writeSpan := s.clk.Now().Sub(startedAt)
	if writeSpan < 2*time.Hour {
		t.Fatalf("the writes covered %s of simulated time, want at least 2h", writeSpan)
	}

	// Every receipt is verified by key, and the verdict must agree with what the target holds for that write.
	committedByKey := map[string]int{}
	received := 0
	for _, c := range s.bench.commands(t) {
		if c.Operation == "create_case" && c.IdempotencyKey != nil {
			received++
			if c.Committed {
				committedByKey[*c.IdempotencyKey]++
			}
		}
	}
	for key, n := range committedByKey {
		if n != 1 {
			t.Fatalf("the target committed %d creates under the key %s: a write was made twice", n, key)
		}
	}
	targetCases := map[string]bool{}
	for _, c := range s.bench.cases(t) {
		targetCases[c.TransactionRef] = true
	}
	achieved, absent, disabled := 0, 0, 0
	for _, w := range done {
		if w.out.Void == controller.VoidWritesDisabled {
			disabled++
			if targetCases[w.ref] {
				t.Fatalf("%s was refused by the kill switch and the target holds its case", w.ref)
			}
			continue
		}
		rid := s.receiptID(t, w.grant)
		res, err := s.verifyFor(t, rid, w.ref)
		if err != nil {
			t.Fatalf("verify %s: %v", w.ref, err)
		}
		switch res.Verdict {
		case verifier.Achieved:
			achieved++
			if !targetCases[w.ref] {
				t.Fatalf("%s: ACHIEVED and the target holds no case for it", w.ref)
			}
		case verifier.NotAchieved:
			absent++
			if targetCases[w.ref] {
				t.Fatalf("%s: NOT_ACHIEVED and the target holds its case", w.ref)
			}
		default:
			t.Fatalf("%s: verdict %s/%s; the target was reachable and the answer must be decisive", w.ref, res.Verdict, res.Reason)
		}
	}
	if achieved+absent+disabled != writes || absent != 2 || disabled != killOff-killOn || achieved != writes-2-(killOff-killOn) {
		t.Fatalf("achieved %d, absent %d, disabled %d of %d; want %d, 2 (the 503 and the write that never committed), %d", achieved, absent, disabled, writes, writes-2-(killOff-killOn), killOff-killOn)
	}
	if len(targetCases) != achieved {
		t.Fatalf("the target holds %d cases, want %d (one per ACHIEVED write)", len(targetCases), achieved)
	}
	spent := writes - disabled
	wantEvents(t, "after the soak", s.eventCounts(t), map[string]int{"GRANT_SPENT": spent, "DISPATCH_ATTEMPTED": spent, "RECEIPT": spent, "VERDICT": spent, "GRANT_VOIDED": disabled})
	if received != spent {
		t.Fatalf("the target received %d creates and the Record holds %d dispatches", received, spent)
	}
	if n := s.count(t, `SELECT count(*) FROM grant_spend gs LEFT JOIN execution_receipt r ON r.grant_id = gs.grant_id WHERE r.grant_id IS NULL`); n != 0 {
		t.Fatalf("%d spent grants have no receipt after recovery", n)
	}
	var conns int
	if err := s.admin.QueryRow(bg(t), `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND pid <> pg_backend_pid()`).Scan(&conns); err != nil {
		t.Fatal(err)
	}
	var maxConns int
	for _, p := range s.pools {
		maxConns += int(p.Config().MaxConns)
	}
	maxConns += int(s.admin.Config().MaxConns) + 8 // the stack's pools, the test's own and the control plane's, the verifier's and the reader's
	if conns > maxConns {
		t.Fatalf("the database holds %d connections after the soak, more than the pools allow (%d): a leak", conns, maxConns)
	}
	s.chainClean(t)
	t.Logf("DRILL_RESULT drill=soak_short writes=%d write_phase_simulated_hours=%.1f achieved=%d absent=%d disabled=%d crashes=1 connections=%d clock=SYNTHETIC wall_dataset=SYNTHETIC-sandbox", writes, writeSpan.Hours(), achieved, absent, disabled, conns)
}
