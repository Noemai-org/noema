package main

// The write under every fault of the wire and of the target, on the real stack of rcv06_rig_test.go (PostgreSQL, the synthetic ledger target's own binary, the composed Execution side and Outcome
// verifier). STM-04, EVD-07 US-06, RCV-04 A G2 and EXE-05 proved these properties over a case system; the POC has none (A2309), so they are proved here over a governed write of the target of record
// (REQ-EXE-003, REQ-EXE-005, REQ-EXE-006, REQ-RCV-002, REQ-VER-001; INV-03, INV-04, INV-07, AGENT-07, AGENT-08, AGENT-12, AGENT-21). A fault is made on a real connection by the conformance
// suite's proxy, or by the target itself; none is mocked. All data is SYNTHETIC (AGENT-25).

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance/wire"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// rcvEnd is what is stored of one executed grant: its receipt, and the verdict over it.
type rcvEnd struct{ state, raw, verdict, reason string }

func (r *rcvRig) endOf(t *testing.T, grant string) (e rcvEnd) {
	t.Helper()
	if err := r.admin.QueryRow(rcvCtx(t), `SELECT x.execution_state, x.raw_status, v.verdict, v.reason FROM execution_receipt x JOIN outcome_verdict v ON v.receipt_id = x.receipt_id
		WHERE x.tenant_id = $1 AND x.grant_id = $2`, rcvTenant, grant).Scan(&e.state, &e.raw, &e.verdict, &e.reason); err != nil {
		t.Fatalf("the receipt of %s with one verdict: %v (Record %v)", grant, err, r.events())
	}
	return e
}

func (r *rcvRig) armWire(t *testing.T, rule wire.Rule) {
	t.Helper()
	if err := r.px.Arm(rule); err != nil {
		t.Fatal(err)
	}
}

// wantOneWriteEver: one write reached the wire and one dispatch is on the Record. The spent grant is presented again, and a defective Trust issues another for the same subject: neither writes.
func (r *rcvRig) wantOneWriteEver(t *testing.T, grant string, effects int, held string) {
	t.Helper()
	late, _, err := r.rcvIssue(rcvCtx(t), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range []string{grant, late} {
		out, err := r.ctl.Execute(rcvCtx(t), rcvTenant, g)
		if g == late && (err != nil || out.Receipt != nil || out.SlotHeld != held) {
			t.Errorf("another grant of the subject: %+v, %v; want it refused by the held slot, %s", out, err, held)
		}
	}
	sent, _ := r.px.Writes()
	if n := r.tg.effects(t); sent != 1 || n != effects || r.has("DISPATCH_ATTEMPTED", "") != 1 || r.has("GRANT_SPENT", "") != 1 {
		t.Errorf("%d writes were sent, the target holds %d effects, Record %v; want one write, %d effects, one dispatch and one spend", sent, n, r.events(), effects)
	}
	if _, err := chain.Verify(rcvCtx(t), r.admin, rcvTenant); err != nil {
		t.Errorf("the Record does not verify: %v", err)
	}
}

// A lost answer, a 5xx, a refusal, a rejected credential, a 200 that is an error and a write that was applied in part: none says what became of the write. The verdict is made by reading the target by the
// key. ACHIEVED completes the run on that proof; anything else ends in the escalation, with no answer, no new grant and no second write.
func TestEveryFaultOfTheWriteIsSettledByReadingAndTheWriteIsNeverSentAgain(t *testing.T) {
	t.Parallel()
	once := func(e wire.Effect, params map[string]string) *wire.Rule {
		return &wire.Rule{Effect: e, Method: "WRITE", Count: 1, Params: params}
	}
	achieved, handedOver := orchestrator.State("COMPLETED"), orchestrator.State("ESCALATING")
	for name, c := range map[string]struct {
		rule    *wire.Rule
		target  string // the target's own fault, when the rule is nil
		effects int
		state   orchestrator.State
		end     rcvEnd
	}{
		"503 before the target commits":      {once(wire.HTTP5xx, map[string]string{"status": "503", "after_commit": "false"}), "", 0, handedOver, rcvEnd{"OUTCOME_UNKNOWN", "SERVER_5XX", "NOT_ACHIEVED", "VERIFIED_ABSENT"}},
		"503 after the target commits":       {once(wire.HTTP5xx, map[string]string{"status": "503", "after_commit": "true"}), "", 1, achieved, rcvEnd{"OUTCOME_UNKNOWN", "SERVER_5XX", "ACHIEVED", "PREDICATE_TRUE"}},
		"a timeout before the target":        {once(wire.TimeoutBeforeCommit, map[string]string{"delay_ms": "3500"}), "", 0, handedOver, rcvEnd{"OUTCOME_UNKNOWN", "TIMEOUT", "NOT_ACHIEVED", "VERIFIED_ABSENT"}},
		"a timeout after the target commits": {once(wire.TimeoutAfterCommit, map[string]string{"delay_ms": "3500"}), "", 1, achieved, rcvEnd{"OUTCOME_UNKNOWN", "TIMEOUT", "ACHIEVED", "PREDICATE_TRUE"}},
		"the answer is dropped":              {once(wire.DropResponse, nil), "", 1, achieved, rcvEnd{"OUTCOME_UNKNOWN", "CONNECTION_RESET", "ACHIEVED", "PREDICATE_TRUE"}},
		"the connection is refused":          {once(wire.RefuseBeforeCommit, nil), "", 0, handedOver, rcvEnd{"OUTCOME_UNKNOWN", "CONNECTION_RESET", "NOT_ACHIEVED", "VERIFIED_ABSENT"}},
		"the credential is rejected":         {once(wire.AuthRejected, nil), "", 0, handedOver, rcvEnd{"REJECTED_BY_TARGET", "REJECTED_4XX:TARGET_REJECTED", "NOT_ACHIEVED", "VERIFIED_ABSENT"}},
		"429":                                {once(wire.HTTP429, nil), "", 0, handedOver, rcvEnd{"OUTCOME_UNKNOWN", "SERVER_5XX", "NOT_ACHIEVED", "VERIFIED_ABSENT"}},
		"200 and an error in the body":       {once(wire.OKWithErrorBody, nil), "", 0, handedOver, rcvEnd{"OUTCOME_UNKNOWN", "NO_RESPONSE", "NOT_ACHIEVED", "VERIFIED_ABSENT"}},
		"applied in part":                    {nil, "apply_partial", 0, handedOver, rcvEnd{"OUTCOME_UNKNOWN", "SERVER_5XX", "UNKNOWN", "READS_EXHAUSTED"}},
		"the target stops midway":            {nil, "crash_midway", 0, handedOver, rcvEnd{"OUTCOME_UNKNOWN", "SERVER_5XX", "NOT_ACHIEVED", "VERIFIED_ABSENT"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRCVRig(t, rcvOverWire)
			before := r.tg.effects(t)
			if c.rule != nil {
				r.armWire(t, *c.rule)
			} else {
				r.tg.arm(t, "fp-"+c.target+"-1", c.target, r.subject, nil)
			}
			res, err := r.run.RunWrite(rcvCtx(t), rcvSession, rcvTurn)
			if err != nil || res.Investigation.State != c.state || (res.Answer != "") != (c.state == achieved) {
				t.Fatalf("final %+v, %v (states %v, Record %v); want %s", res, err, r.states(), r.events(), c.state)
			}
			if len(r.grants) != 1 {
				t.Fatalf("grants %v; want the one", r.grants)
			}
			if got := r.endOf(t, r.grants[0]); got != c.end {
				t.Errorf("receipt and verdict %+v; want %+v", got, c.end)
			}
			if want := map[bool]int{true: 0, false: 1}[c.state == achieved]; r.has("RECOVERY_REQUESTED", "") != want {
				t.Errorf("Record %v; want %d RECOVERY_REQUESTED", r.events(), want)
			}
			held := map[int]string{0: "VERIFY_BY_KEY", 1: "ALREADY_CORRECTED"}[c.effects]
			r.wantOneWriteEver(t, r.grants[0], before+c.effects, held)
		})
	}
}

// EXE-05 (REQ-EXE-003, REQ-VER-001; INV-14, AGENT-21): each of the governed writes of the shipped pack is ACHIEVED in a clean case and NOT_ACHIEVED when the target fails before it commits. A verdict is
// stored once; one that is not ACHIEVED raises one recovery request and an ACHIEVED one none.
func TestEachOfTheThreeGovernedWritesIsAchievedWhenCleanAndNotAchievedWhenTheTargetFails(t *testing.T) {
	t.Parallel()
	writes := map[string]func(*rcvRig){
		firstPackID("cap.reverse_failed_debit"):    rcvWriting(firstPackID("cap.reverse_failed_debit"), "ENT-1001", 125000),
		firstPackID("cap.refund_unmatched_charge"): rcvWriting(firstPackID("cap.refund_unmatched_charge"), "ENT-1003", 7500),
		firstPackID("cap.place_dispute_hold"):      rcvWriting(firstPackID("cap.place_dispute_hold"), "ENT-1002", 0),
	}
	governed := governedCapabilities(t)
	if len(governed) != len(writes) {
		t.Fatalf("the pack governs %v; this test writes with %d", governed, len(writes))
	}
	for _, capability := range governed {
		for name, c := range map[string]struct {
			fails      bool
			end        rcvEnd
			recoveries int
		}{"clean": {false, rcvEnd{"ACKNOWLEDGED", "ACK_2XX", "ACHIEVED", "PREDICATE_TRUE"}, 0}, "503 before commit": {true, rcvEnd{"OUTCOME_UNKNOWN", "SERVER_5XX", "NOT_ACHIEVED", "VERIFIED_ABSENT"}, 1}} {
			t.Run(capability+"/"+name, func(t *testing.T) {
				r := newRCVRig(t, rcvOverWire, writes[capability])
				if r.cap != capability {
					t.Fatalf("the rig writes with %s", r.cap)
				}
				if c.fails {
					r.armWire(t, wire.Rule{Effect: wire.ServiceUnavailable, Method: "WRITE", Count: 1})
				}
				grant, _, err := r.rcvIssue(rcvCtx(t), time.Hour)
				if err != nil {
					t.Fatal(err)
				}
				if out, err := r.ctl.Execute(rcvCtx(t), rcvTenant, grant); err != nil || out.Void != "" || out.Receipt == nil {
					t.Fatalf("%+v, %v; want a receipt (Record %v)", out, err, r.events())
				}
				if v := r.verdictOf(t, grant); v != c.end.verdict {
					t.Errorf("verdict %s; want %s", v, c.end.verdict)
				}
				if got := r.endOf(t, grant); got != c.end {
					t.Errorf("receipt and verdict %+v; want %+v", got, c.end)
				}
				if n := r.has("RECOVERY_REQUESTED", ""); n != c.recoveries {
					t.Errorf("%d recovery requests; want %d", n, c.recoveries)
				}
				if sent, _ := r.px.Writes(); sent != 1 {
					t.Errorf("%d writes were sent; want 1", sent)
				}
				if _, err := chain.Verify(rcvCtx(t), r.admin, rcvTenant); err != nil {
					t.Errorf("the Record does not verify: %v", err)
				}
			})
		}
	}
}

// REQ-EXE-004, INV-11, INV-12, INV-17, A1313: at E7 the target is read as the grant names it. A version that moved since the grant (another client of the target wrote) is a changed state, and a grant
// whose tenant, subject or version is not the one the target holds passes nothing. Nothing is spent and nothing is written.
func TestAMovedVersionOrAnotherOwnersSubjectStopsTheWriteBeforeItIsSpent(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		as   func(r *rcvRig) func(*controller.Grant)
		then func(t *testing.T, r *rcvRig)
		void []controller.VoidReason
	}{
		"another client wrote after the grant": {then: func(t *testing.T, r *rcvRig) { r.tg.arm(t, "fp-outside_writer-1", "outside_writer", r.subject, nil) }, void: []controller.VoidReason{controller.VoidStateChanged}},
		"a version the target never had": {as: func(*rcvRig) func(*controller.Grant) {
			return func(g *controller.Grant) { g.TargetVersions[0].VersionToken = "v999" }
		}, void: []controller.VoidReason{controller.VoidStateChanged}},
		"no version of its target": {as: func(r *rcvRig) func(*controller.Grant) {
			return func(g *controller.Grant) { g.TargetVersions[0].ResourceRef = r.kind + ":ENT-1002" }
		}, void: []controller.VoidReason{controller.VoidRevalidationFailed}},
		"a subject the target does not hold": {as: func(r *rcvRig) func(*controller.Grant) {
			return func(g *controller.Grant) {
				g.TargetRef = r.kind + ":ENT-9999"
				g.TargetVersions[0].ResourceRef = g.TargetRef
			}
		}, void: []controller.VoidReason{controller.VoidRevalidationFailed, controller.VoidBindingMismatch}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRCVRig(t, rcvOverWire)
			before := r.tg.effects(t)
			if c.as != nil {
				r.grantAs = c.as(r)
			}
			grant, _, err := r.rcvIssue(rcvCtx(t), time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			if c.then != nil {
				c.then(t, r)
				before = r.tg.effects(t)
			}
			out, err := r.ctl.Execute(rcvCtx(t), rcvTenant, grant)
			if err != nil || out.Receipt != nil || !slices.Contains(c.void, out.Void) {
				t.Errorf("%+v, %v; want the grant void as %v and no receipt", out, err, c.void)
			}
			if sent, _ := r.px.Writes(); sent != 0 || r.tg.effects(t) != before || r.has("GRANT_SPENT", "") != 0 || r.has("DISPATCH_ATTEMPTED", "") != 0 {
				t.Errorf("%d writes sent, Record %v; want nothing spent and nothing sent", sent, r.events())
			}
		})
	}
}

// US-08 (INV-17; REQ-EXE-002): a policy published after the grant supersedes it. The old grant is void and never spent; a grant under the new policy writes, once; and a second publication voids again.
func TestAGrantWhosePolicyWasSupersededIsNeverSpentAndTheNextIsMadeUnderTheNewPolicy(t *testing.T) {
	t.Parallel()
	r := newRCVRig(t, rcvOverWire)
	ctx, before := rcvCtx(t), r.tg.effects(t)
	publish := func(version string, hash int) {
		h := rcvHash(hash)
		if err := testpg.PublishPolicyAt(t, r.admin, rcvTenant, rcvPolicy, version, &h, clock.System{}.Now().Add(-time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	issue := func() string {
		g, _, err := r.rcvIssue(ctx, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	superseded := func(grant string) {
		t.Helper()
		sent, _ := r.px.Writes()
		out, err := r.ctl.Execute(ctx, rcvTenant, grant)
		if err != nil || out.Void != controller.VoidPolicySuperseded || out.Receipt != nil {
			t.Errorf("%s: %+v, %v; want the grant void as POLICY_SUPERSEDED", grant, out, err)
		}
		if now, _ := r.px.Writes(); now != sent || r.has("GRANT_SPENT", grant) != 0 || r.has("DISPATCH_ATTEMPTED", grant) != 0 || r.has("GRANT_VOIDED", grant) != 1 {
			t.Errorf("%s: %d more writes, Record %v; want one GRANT_VOIDED, nothing spent and nothing sent", grant, now-sent, r.events())
		}
	}

	first := issue()
	publish("2.0", 5)
	superseded(first)
	stillOld := issue() // Trust has not read the new policy yet
	superseded(stillOld)
	r.policyVersion = "2.0"
	if out, err := r.ctl.Execute(ctx, rcvTenant, issue()); err != nil || out.Receipt == nil || out.Receipt.State != controller.StateAcknowledged {
		t.Errorf("under the new policy: %+v, %v; want the write", out, err)
	}
	r.another()
	late := issue()
	publish("3.0", 6)
	superseded(late)
	if sent, _ := r.px.Writes(); sent != 1 || r.tg.effects(t) != before+1 {
		t.Errorf("%d writes, %d new effects; want one of each", sent, r.tg.effects(t)-before)
	}
}

// otherClient makes the correction of the rig's subject as another client of the target would: with its own idempotency key, on the version it reads. It gives the target's result, or its status when it refuses.
func (r *rcvRig) otherClient(t *testing.T) string {
	t.Helper()
	version, err := r.conn.VersionToken(rcvCtx(t), rcvTenant, r.subject)
	if err != nil {
		t.Fatal(err)
	}
	credential, err := os.ReadFile(r.tg.WriteFile)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]any{"schema_version": "1.0", "operation": "apply", "kind": "request", "tenant_id": rcvTenant, "subject_ref": r.subject, "command": r.cap,
		"params": map[string]any{"subject": r.recordID, "amount_minor": r.amount}, "idempotency_key": "idk_v1_" + strings.Repeat("0f", 32), "expected_version": version,
		"slot_key": r.family + ":" + r.subject})
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(rcvCtx(t), http.MethodPost, r.tg.URL+"/v1/apply", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(credential)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Result string `json:"result"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(raw, &out) != nil {
		return resp.Status
	}
	return out.Result
}

// INV-04, INV-19, AGENT-21, REQ-VER-001: the verdict is about this write alone and is never guessed. Another client's correction of the same subject is not taken for ours when ours never landed, and the target
// refuses it when ours did. When the target contradicts itself about our key (its own verification_flaps fault), the verdict is UNKNOWN: never ACHIEVED on an effect that does not exist, and never
// "absent" for one that does. (On the case system these were a reference of another client or epoch and a list that was split.)
func TestAnotherClientsCorrectionIsNeverTakenForOursAndAContradictingTargetIsUnknown(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		lost    bool   // ours never reached the target
		other   string // the target's answer to another client's correction; empty: the target contradicts itself instead
		effects int
		end     rcvEnd
	}{
		"ours landed, another client's is refused":            {false, "REFUSED", 1, rcvEnd{"ACKNOWLEDGED", "ACK_2XX", "ACHIEVED", "PREDICATE_TRUE"}},
		"ours never landed, another client's is applied":      {true, "APPLIED", 1, rcvEnd{"OUTCOME_UNKNOWN", "SERVER_5XX", "NOT_ACHIEVED", "VERIFIED_ABSENT"}},
		"ours landed, the target contradicts itself":          {false, "", 1, rcvEnd{"ACKNOWLEDGED", "ACK_2XX", "UNKNOWN", "INCONSISTENT_EVIDENCE"}},
		"ours never landed, the target names an effect of it": {true, "", 0, rcvEnd{"OUTCOME_UNKNOWN", "SERVER_5XX", "UNKNOWN", "MALFORMED_READ"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRCVRig(t, rcvOverWire)
			if c.lost {
				r.armWire(t, wire.Rule{Effect: wire.ServiceUnavailable, Method: "WRITE", Count: 1})
			}
			grant, _, err := r.rcvIssue(rcvCtx(t), time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			if out, err := r.ctl.Execute(rcvCtx(t), rcvTenant, grant); err != nil || out.Void != "" || out.Receipt == nil {
				t.Fatalf("%+v, %v; want a receipt (Record %v)", out, err, r.events())
			}
			if c.other == "" {
				r.tg.arm(t, "fp-verification_flaps-1", "verification_flaps", r.subject, map[string]int64{"count": 2})
			} else if got := r.otherClient(t); got != c.other {
				t.Fatalf("the target answered another client %q; want %q", got, c.other)
			}
			if v := r.verdictOf(t, grant); v != c.end.verdict {
				t.Errorf("verdict %s; want %s", v, c.end.verdict)
			}
			if got := r.endOf(t, grant); got != c.end {
				t.Errorf("receipt and verdict %+v; want %+v", got, c.end)
			}
			if n := r.tg.effects(t); n != c.effects {
				t.Errorf("the target holds %d effects; want %d", n, c.effects)
			}
			if sent, _ := r.px.Writes(); sent != 1 {
				t.Errorf("%d writes were sent; want 1", sent)
			}
		})
	}
}
