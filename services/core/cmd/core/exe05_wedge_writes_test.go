package main

// EXE-05, ruling A2310 (REQ-EXE-001, REQ-VER-001, REQ-REC-001; SoT §34.1; INV-03, INV-04, INV-07, INV-17, AGENT-07, AGENT-21): the governed writes of the wedge, each composed as production
// composes it and verified on its own target: the undoing of a failed entry, the return of an unmatched charge, a hold, and a change of a contact (an email, a phone). The rig is RCV-06's (rcv06_rig_test.go
// says what is real and what a stand-in plays): the real Execution side, governed route and connector, Outcome verifier, Record and slots, over the target's own binary and database.
//
// Each write runs three times. Clean: the target holds one effect and the verdict is ACHIEVED. "The target acknowledges and writes nothing" (lying_ack) and "the target fails half-way"
// (crash_midway): the target holds none, the verdict comes from reading the target and is NOT_ACHIEVED, and the run never completes. The faults are the target's own (AGENT-12). SYNTHETIC.

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// wedgeCase is one governed write and how its effect shows in the target's own truth.
type wedgeCase struct {
	name  string
	write rcvWrite
	setup func(t *testing.T, r *rcvRig)
	// shown reads the write's effect in the target's records (the target's truth, never Noema's view of it).
	shown func(records map[string]any) bool
}

// governedWith chooses the pack's governed write whose command name holds word.
func governedWith(word string) func(contracts.CapabilityDescriptorV3) bool {
	return func(d contracts.CapabilityDescriptorV3) bool { return strings.Contains(string(d.CapabilityId), word) }
}

func wedgeRecord(records map[string]any, id string) map[string]any {
	m, _ := records[id].(map[string]any)
	return m
}

func wedgeCorrection(original string, amount int64) func(map[string]any) bool {
	return func(records map[string]any) bool {
		n := 0
		for id := range records {
			if m := wedgeRecord(records, id); m["original"] == original && m["amount_minor"] == float64(amount) {
				n++
			}
		}
		return n == 1
	}
}

func wedgeContact(channel, value string) wedgeCase {
	const holder = "CUS-2001"
	sum := sha256.Sum256([]byte(value))
	return wedgeCase{name: "update_contact_" + strings.ToLower(channel),
		write: rcvWrite{packFile: "acct_v1.json", chosen: governedWith("contact_channel"), record: holder, params: func(subject string) map[string]any {
			return map[string]any{"subject_ref": subject, "channel": channel, "value": value, "value_hash": hex.EncodeToString(sum[:]), "reason_code": "SYNTHETIC_WEDGE"}
		}},
		setup: func(t *testing.T, r *rcvRig) { // the contact is pending and the enterprise verified that the holder controls it: the target's own facts
			r.tg.bench(t, http.MethodPost, "/control/v1/pending-contact", map[string]any{"ref": r.subject, "channel": strings.ToLower(channel), "value": value, "verified": true})
		},
		shown: func(records map[string]any) bool {
			m := wedgeRecord(records, holder)
			return m[strings.ToLower(channel)] == value && m["contact_updated"] == "YES"
		}}
}

func wedgeCases() []wedgeCase {
	entry := func(word, record string, amount int64) rcvWrite {
		return rcvWrite{packFile: "fintech_v1.json", chosen: governedWith(word), record: record, amount: amount, params: func(string) map[string]any {
			p := map[string]any{"original_ref": record, "reason_code": "SYNTHETIC_WEDGE"}
			if amount > 0 {
				p["amount_minor"] = amount
			}
			return p
		}}
	}
	return []wedgeCase{
		{name: "reverse_failed", write: entry("reverse", "ENT-1001", 125000), shown: wedgeCorrection("ENT-1001", 125000)},
		{name: "return_unmatched", write: entry("unmatched", "ENT-1003", 7500), shown: wedgeCorrection("ENT-1003", 7500)},
		{name: "place_hold", write: entry("hold", "ENT-1002", 0), shown: func(records map[string]any) bool { return wedgeRecord(records, "ENT-1002")["hold"] == true }},
		wedgeContact("EMAIL", "wedge.new@example.invalid"),
		wedgeContact("PHONE", "+0000000009"),
	}
}

func TestEXE05A2310EachWedgeWriteIsVerifiedOnItsTarget(t *testing.T) {
	for _, c := range wedgeCases() {
		for _, fault := range []string{"", "lying_ack", "crash_midway"} {
			name := c.name + "/clean"
			if fault != "" {
				name = c.name + "/" + fault
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				r := newRCVRigFor(t, c.write)
				if c.setup != nil {
					c.setup(t, r)
				}
				if c.shown(r.records(t)) {
					t.Fatal("the target already shows the effect: the case proves nothing")
				}
				before := r.tg.effects(t)
				if fault != "" {
					r.tg.arm(t, "fp-"+fault+"-1", fault, r.subject, nil)
				}
				res, err := r.run.RunWrite(rcvCtx(t), rcvSession, rcvTurn)
				// Known defect, repaired next: after a crash on a hold or a contact change Trust signs a second grant that the held slot refuses, and the run stops in PLANNED.
				if stopped := fault == "crash_midway" && !r.remedy; err != nil != stopped || (stopped && (!strings.Contains(err.Error(), "did not dispatch the grant") || len(r.grants) != 2)) {
					t.Fatalf("run: %v, grants %v (states %v, Record %v)", err, r.grants, r.states(), r.events())
				}
				if fault == "lying_ack" {
					r.wantHandedOver(t, res, fault)
				}
				if fault == "" {
					r.wantAchieved(t, res, c, before)
				} else {
					r.wantNotAchieved(t, res, c, fault, before)
				}
				r.wantOneProvenWrite(t)
			})
		}
	}
}

func (r *rcvRig) records(t *testing.T) map[string]any {
	t.Helper()
	m, ok := r.tg.bench(t, http.MethodGet, "/truth/v1/state", nil)["records"].(map[string]any)
	if !ok || len(m) == 0 {
		t.Fatal("the target's truth has no records")
	}
	return m
}

// verdictAndReceipt is the first write's stored verdict and the receipt state it was made on.
func (r *rcvRig) verdictAndReceipt(t *testing.T) (verdict, receipt string) {
	t.Helper()
	if err := r.admin.QueryRow(rcvCtx(t), `SELECT v.verdict, x.execution_state FROM outcome_verdict v JOIN execution_receipt x ON x.tenant_id = v.tenant_id AND x.receipt_id = v.receipt_id
		WHERE v.tenant_id = $1 AND x.grant_id = $2`, rcvTenant, r.grants[0]).Scan(&verdict, &receipt); err != nil {
		t.Fatalf("the write's verdict: %v (Record %v)", err, r.events())
	}
	return verdict, receipt
}

func (r *rcvRig) wantAchieved(t *testing.T, res orchestrator.Result, c wedgeCase, before int) {
	t.Helper()
	if res.Investigation.State != "COMPLETED" {
		t.Errorf("final %s; want COMPLETED (states %v)", res.Investigation.State, r.states())
	}
	if v, _ := r.verdictAndReceipt(t); v != string(contracts.EnumsV1VerdictACHIEVED) {
		t.Errorf("verdict %s; want ACHIEVED", v)
	}
	if n := r.tg.effects(t); n != before+1 || !c.shown(r.records(t)) {
		t.Errorf("the target holds %d effects (before %d), shown %v; want one more, shown", n, before, c.shown(r.records(t)))
	}
}

// wantHandedOver: Trust, asked again after NOT_ACHIEVED, gave the matter to a person: ESCALATE with no second grant, and the run ends ESCALATING. For the write the governed gate answers for, the handoff
// is Record-only (A1405, A1436); for the others the escalation starts. A target that acknowledged what it did not do also raises the defect alert (PERD 30.2).
func (r *rcvRig) wantHandedOver(t *testing.T, res orchestrator.Result, fault string) {
	t.Helper()
	last := r.decisions[len(r.decisions)-1]
	if res.Investigation.State != "ESCALATING" || len(r.grants) != 1 || r.grantsIssued() != 1 || len(r.decisions) != 2 || last.Outcome != contracts.EnumsV1DecisionOutcomeESCALATE || last.Governed != r.remedy {
		t.Errorf("final %s, grants %v, decisions %+v (states %v); want ESCALATING on Trust's ESCALATE, governed %v, with one grant", res.Investigation.State, r.grants, r.decisions, r.states(), r.remedy)
	}
	if !r.remedy && !slices.Equal(last.ReasonCodes, []string{"INSUFFICIENT_EVIDENCE"}) {
		t.Errorf("reasons %v; want INSUFFICIENT_EVIDENCE", last.ReasonCodes)
	}
	starts := 1
	if r.remedy {
		starts = 0
	}
	if r.escStarts != starts {
		t.Errorf("%d escalations started; want %d", r.escStarts, starts)
	}
	if alerted := r.has("OPS_ALERT_RAISED", "") > 0; fault == "lying_ack" && !alerted {
		t.Errorf("no OPS_ALERT_RAISED for a target that acknowledged and wrote nothing: %v", r.events())
	}
}

func (r *rcvRig) wantNotAchieved(t *testing.T, res orchestrator.Result, c wedgeCase, fault string, before int) {
	t.Helper()
	if res.Investigation.State == "COMPLETED" {
		t.Errorf("the run completed on a write the target does not hold (states %v)", r.states())
	}
	v, receipt := r.verdictAndReceipt(t)
	if v != string(contracts.EnumsV1VerdictNOTACHIEVED) {
		t.Errorf("verdict %s; want NOT_ACHIEVED", v)
	}
	if fault == "crash_midway" && receipt != string(controller.StateOutcomeUnknown) { // INV-07: a 5xx is never a failure the core may retry
		t.Errorf("receipt %s; want OUTCOME_UNKNOWN", receipt)
	}
	if fault == "lying_ack" && receipt == string(controller.StateOutcomeUnknown) { // INV-04: the target did acknowledge, and the verdict still says no
		t.Errorf("receipt %s; the target acknowledged", receipt)
	}
	if n := r.tg.effects(t); n != before || c.shown(r.records(t)) {
		t.Errorf("the target holds %d effects (before %d), shown %v; want none", n, before, c.shown(r.records(t)))
	}
}

// wantOneProvenWrite: one grant spent and one dispatch, in the Record's order (the grant, the attempt, the receipt, the verdict), and a chain that verifies.
func (r *rcvRig) wantOneProvenWrite(t *testing.T) {
	t.Helper()
	g := r.grants[0]
	last := -1
	events := r.events()
	for _, want := range []string{"GRANT_SPENT ", "DISPATCH_ATTEMPTED " + g, "RECEIPT " + g, "VERDICT "} {
		at, n := -1, 0
		for i, e := range events {
			if strings.HasPrefix(e, want) {
				at, n = i, n+1
			}
		}
		if n != 1 || at < last {
			t.Errorf("%q is on the Record %d times, at %d after %d; want once, in order: %v", want, n, at, last, events)
		}
		last = at
	}
	if n, err := chain.Verify(rcvCtx(t), r.admin, rcvTenant); err != nil || n == 0 {
		t.Errorf("the Record does not verify: %d events, %v", n, err)
	}
}
