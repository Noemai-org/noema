package main

// RCV-06, ruling A1438: the recovery gaps on the real stack of rcv06_rig_test.go. Each test names the ruling it proves; the faults are the target's own (AGENT-12); all data is SYNTHETIC.

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

func rcvStatesWant(t *testing.T, r *rcvRig, want ...orchestrator.State) {
	t.Helper()
	if got := r.states(); !reflect.DeepEqual(got, want) {
		t.Fatalf("states %v; want %v (Record: %v)", got, want, r.events())
	}
}

func (r *rcvRig) grantsIssued() int {
	return r.count(`SELECT count(*) FROM decision_grant WHERE tenant_id = $1`, rcvTenant)
}

// The end of A1437's path: the run is ESCALATING on a governed ESCALATE; no new grant, no second write; the write's RECEIPT and its UNKNOWN verdict are on the Record.
func (r *rcvRig) wantGovernedHandoff(t *testing.T, res orchestrator.Result, err error, grantsBefore, effectsBefore int, first string) {
	t.Helper()
	if err != nil || res.Investigation.State != "ESCALATING" {
		t.Fatalf("final %+v, %v (states %v, Record %v); want ESCALATING", res.Investigation, err, r.states(), r.events())
	}
	// The Architect's verdict on the stop in EVALUATING (defence only): the normal governed flow never reaches that guard. Every decision after the first write is the gate's
	// governed ESCALATE, which the runner takes after UNKNOWN; none is one the guard would stop.
	for i, d := range r.decisions[1:] {
		if d.Outcome != contracts.EnumsV1DecisionOutcomeESCALATE || len(d.GrantIDs) != 0 {
			t.Errorf("decision %d after the write %+v; the guard would stop it, so the governed flow reached the guard", i+1, d)
		}
	}
	last := r.decisions[len(r.decisions)-1]
	if last.Outcome != contracts.EnumsV1DecisionOutcomeESCALATE || len(last.GrantIDs) != 0 {
		t.Errorf("the last decision %+v; want a governed ESCALATE with no grant", last)
	}
	if n := r.grantsIssued(); n != grantsBefore {
		t.Errorf("decision_grant rows %d; want %d: no new grant", n, grantsBefore)
	}
	if n := r.tg.effects(t); n != effectsBefore {
		t.Errorf("the target holds %d effects; want %d: no second write", n, effectsBefore)
	}
	if r.has("DISPATCH_ATTEMPTED", "") != 1 || r.has("DISPATCH_ATTEMPTED", first) != 1 {
		t.Errorf("DISPATCH_ATTEMPTED: Record %v; want one, of %s", r.events(), first)
	}
	if r.has("RECEIPT", first) != 1 || r.has("VERDICT", "") < 1 {
		t.Errorf("Record %v; want the write's RECEIPT and its VERDICT", r.events())
	}
	if n := r.count(`SELECT count(*) FROM outcome_verdict v JOIN execution_receipt x ON x.receipt_id = v.receipt_id WHERE v.tenant_id = $1 AND x.grant_id = $2 AND v.verdict = 'UNKNOWN'`, rcvTenant, first); n < 1 {
		t.Errorf("no UNKNOWN verdict is stored for %s", first)
	}
	if n := r.count(`SELECT count(*) FROM outcome_verdict v JOIN execution_receipt x ON x.receipt_id = v.receipt_id WHERE v.tenant_id = $1 AND x.grant_id = $2 AND v.verdict <> 'UNKNOWN'`, rcvTenant, first); n != 0 {
		t.Errorf("%d verdicts of %s are not UNKNOWN", n, first)
	}
}

// A1437: the target commits the write and drops the reply (commit_then_drop). The receipt is unknown; verification by key finds the effect: ACHIEVED, COMPLETED. One effect, one
// DISPATCH_ATTEMPTED, one grant spent.
func TestRCV06A1437ACommittedWriteWhoseReplyIsLostIsFoundByKeyAndCompletes(t *testing.T) {
	t.Parallel()
	r := newRCVRig(t)
	before := r.tg.effects(t)
	r.tg.arm(t, "fp-commit_then_drop-1", "commit_then_drop", r.subject, nil)
	res, err := r.run.RunWrite(rcvCtx(t), rcvSession, rcvTurn)
	if err != nil || res.Investigation.State != "COMPLETED" {
		t.Fatalf("final %+v, %v (states %v, Record %v)", res.Investigation, err, r.states(), r.events())
	}
	g := r.grants[0]
	var state string
	if err := r.admin.QueryRow(rcvCtx(t), `SELECT execution_state FROM execution_receipt WHERE tenant_id = $1 AND grant_id = $2`, rcvTenant, g).Scan(&state); err != nil || state != string(controller.StateOutcomeUnknown) {
		t.Errorf("receipt %q, %v; want OUTCOME_UNKNOWN (the reply was really lost)", state, err)
	}
	if n := r.tg.effects(t); n != before+1 {
		t.Errorf("the target holds %d effects; want %d", n, before+1)
	}
	if len(r.grants) != 1 || r.has("DISPATCH_ATTEMPTED", g) != 1 || r.has("GRANT_SPENT", "") != 1 {
		t.Errorf("grants %v, Record %v; want one grant, one dispatch, one spend", r.grants, r.events())
	}
}

// A1437 with A1432: the target is unavailable while the write is verified, so the verdict is UNKNOWN. The run goes RECOVERING, EVALUATING, and the gate reads the DISPATCHED slot: a governed
// ESCALATE. No new grant, no second write.
func TestRCV06A1437AnUnknownVerdictGoesBackToTheGateWhichReadsTheHeldSlot(t *testing.T) {
	t.Parallel()
	r := newRCVRig(t)
	before := r.tg.effects(t)
	r.outageBeforeVerify("fp-target_db_unavailable-1")
	res, err := r.run.RunWrite(rcvCtx(t), rcvSession, rcvTurn)
	r.wantGovernedHandoff(t, res, err, 1, before+1, r.grants[0])
	rcvStatesWant(t, r, "INTERPRETING", "EVALUATING", "PLANNED", "EXECUTING", "AWAITING_VERIFICATION", "RECOVERING", "EVALUATING", "ESCALATING")
}

// A1436: an ESCALATE of a governed write for a spent dispatch budget is Record-only. The count is the real T12 count from the Record (trustpg behind trustport.Dispatches). The rig cannot reach
// the limit on a governed write: the slot refuses a second dispatch while the first is unresolved (A1437), so the count stays below it. It asserts the real count, and that an ESCALATE, the first or
// the one a resumed run gets, issues no grant and makes no write (A2309: nothing is started by a handoff; it is on the Record).
func TestRCV06A1436TheRealDispatchCountAndAnEscalateIssuesNoGrantAndMakesNoWrite(t *testing.T) {
	t.Parallel()
	r := newRCVRig(t)
	before := r.tg.effects(t)
	r.outageBeforeVerify("fp-target_db_unavailable-1")
	res, err := r.run.RunWrite(rcvCtx(t), rcvSession, rcvTurn)
	if err != nil || res.Investigation.State != "ESCALATING" {
		t.Fatalf("final %+v, %v", res.Investigation, err)
	}
	// The gate of T11 ends the second evaluation before T12 asks, so the count after the write is read here, from the same port and key.
	after, err := r.dispatches.Count(rcvCtx(t), intake.DispatchKey{TenantID: rcvTenant, CorrelationID: rcvCorr, CapabilityID: r.cap, TargetRef: r.subject})
	if err != nil || len(r.counts) != 1 || r.counts[0].Used != 0 || after.Used != 1 || after.Limit != orchestrator.PERDMaxDispatchesPerKey {
		t.Fatalf("the T12 counts %+v, then %+v, %v; want 0 then 1 of %d", r.counts, after, err, orchestrator.PERDMaxDispatchesPerKey)
	}
	nothingMore := func(what string) {
		t.Helper()
		if last := r.decisions[len(r.decisions)-1]; last.Outcome != contracts.EnumsV1DecisionOutcomeESCALATE || len(last.GrantIDs) != 0 {
			t.Fatalf("%s: the last decision %+v; want an ESCALATE with no grant", what, last)
		}
		if g, e, d := r.grantsIssued(), r.tg.effects(t), r.has("DISPATCH_ATTEMPTED", ""); g != 1 || e != before+1 || d != 1 {
			t.Fatalf("%s: %d grants, %d effects, %d dispatches; want 1, %d and 1", what, g, e, d, before+1)
		}
	}
	nothingMore("the first run")
	r.changes = nil
	inv := orchestrator.Investigation{ID: rcvTurn.InvestigationID, State: "EVALUATING", Version: res.Investigation.Version - 1}
	again, err := r.run.ResumeWrite(rcvCtx(t), rcvSession, rcvTurn, inv, orchestrator.Decision{ID: "dec_rcvb", Outcome: contracts.EnumsV1DecisionOutcomeALLOW, GrantIDs: []string{r.grants[0]}, IntentRef: rcvIntent})
	if err != nil || again.Investigation.State != "ESCALATING" {
		t.Fatalf("resume: %+v, %v; want ESCALATING", again.Investigation, err)
	}
	nothingMore("the resumed run")
}

// A1434 gap 3: a restart in RECOVERING or in EVALUATING after the unknown verdict reaches the same end as the uninterrupted run; a restart in AWAITING_VERIFICATION after the verdict was stored
// verifies again by key, then reaches it too. The recorded grant is never executed again.
func TestRCV06A1434ARestartAfterTheUnknownVerdictReachesTheSameEnd(t *testing.T) {
	t.Parallel()
	for _, from := range []orchestrator.State{"RECOVERING", "EVALUATING", "AWAITING_VERIFICATION"} {
		t.Run(string(from), func(t *testing.T) {
			r := newRCVRig(t)
			before := r.tg.effects(t)
			r.outageBeforeVerify("fp-target_db_unavailable-1")
			first, err := r.run.RunWrite(rcvCtx(t), rcvSession, rcvTurn)
			if err != nil || first.Investigation.State != "ESCALATING" {
				t.Fatalf("the first run: %+v, %v", first.Investigation, err)
			}
			g, dec := r.grants[0], r.decisions[0]
			r.changes, r.decisions = nil, []orchestrator.Decision{dec}
			r.outageBeforeVerify("fp-target_db_unavailable-2") // the target is still unavailable when the restarted run verifies
			res, err := r.run.ResumeWrite(rcvCtx(t), rcvSession, rcvTurn, orchestrator.Investigation{ID: rcvTurn.InvestigationID, State: from, Version: 6}, dec)
			r.wantGovernedHandoff(t, res, err, 1, before+1, g)
			switch from {
			case "EVALUATING":
				rcvStatesWant(t, r, "ESCALATING")
			case "RECOVERING":
				rcvStatesWant(t, r, "EVALUATING", "ESCALATING")
			default: // the stored verdict is read again by key, and the UNKNOWN takes the run where the uninterrupted one went
				rcvStatesWant(t, r, "RECOVERING", "EVALUATING", "ESCALATING")
			}
		})
	}
}

// A1434 grant proof: a new ALLOW after the unknown verdict (a Trust defect the stand-in plays on purpose) is never spent. The runner refuses it (ErrOutcomeUnknown) and the grant stays ISSUED;
// a direct Execute after its TTL is voided GRANT_EXPIRED, with no dispatch.
func TestRCV06A1434AnAllowAfterTheUnknownVerdictIsNeverSpent(t *testing.T) {
	t.Parallel()
	r := newRCVRig(t)
	before := r.tg.effects(t)
	r.forceAllow = true
	r.outageBeforeVerify("fp-target_db_unavailable-1")
	_, err := r.run.RunWrite(rcvCtx(t), rcvSession, rcvTurn)
	if !errors.Is(err, orchestrator.ErrOutcomeUnknown) || len(r.grants) != 2 {
		t.Fatalf("err %v, grants %v (states %v); want ErrOutcomeUnknown with a second grant issued", err, r.grants, r.states())
	}
	late := r.grants[1]
	if n := r.count(`SELECT count(*) FROM decision_grant WHERE tenant_id = $1 AND grant_id = $2 AND status = 'ISSUED'`, rcvTenant, late); n != 1 {
		t.Fatalf("the late grant %s is not ISSUED", late)
	}
	time.Sleep(4 * time.Second) // past the late grant's TTL, in real time (the clock never runs ahead of the database)
	out, err := r.ctl.Execute(rcvCtx(t), rcvTenant, late)
	if err != nil || out.Receipt != nil || out.Void != controller.VoidExpired {
		t.Fatalf("Execute after the TTL: %+v, %v; want voided EXPIRED (GRANT_EXPIRED) and no receipt", out, err)
	}
	if r.has("DISPATCH_ATTEMPTED", late) != 0 || r.tg.effects(t) != before+1 {
		t.Fatalf("Record %v, effects %d; want no dispatch of %s and one effect", r.events(), r.tg.effects(t), late)
	}
}

// A1438: no wording reachable on the ESCALATE and UNKNOWN handoff paths says a case was created or opened without a verified verdict.
func TestRCV06A1438NoHandoffWordingClaimsACaseWasCreated(t *testing.T) {
	t.Parallel()
	re := regexp.MustCompile(`(?i)case\s+(has\s+been\s+|was\s+|is\s+)?(created|opened)`)
	files, _ := filepath.Glob(filepath.Join(psrcPacks(), "*", "explanation", "*"))
	packs, _ := filepath.Glob(filepath.Join(psrcPacks(), "*_v1.json")) // the explanation advice and the handoff routes are pack data
	esc, _ := filepath.Glob(filepath.Join("..", "..", "orchestrator", "*handoff*.go"))
	if len(files) == 0 || len(packs) == 0 || len(esc) == 0 {
		t.Fatalf("scanned nothing: %d explanation files, %d packs, %d handoff files", len(files), len(packs), len(esc))
	}
	found := 0
	for _, f := range append(append(files, packs...), esc...) {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(raw), "\n") {
			if re.MatchString(line) {
				found++
				t.Errorf("A1438: %s:%d claims a case was created: %s", f, i+1, strings.TrimSpace(line))
			}
		}
	}
	if found == 0 {
		t.Logf("A1438: no case-created or case-opened wording in %d files", len(files)+len(packs)+len(esc))
	}
}
