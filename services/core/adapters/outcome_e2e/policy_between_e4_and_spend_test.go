package outcomee2e_test

// TRU-08 (A297, D8; US-08, US-20; REQ-TRU-005, REQ-EXE-001; INV-26): a policy published AFTER E4 passed and BEFORE the spend voids the grant (POLICY_SUPERSEDED): the spend transaction reads the
// publication itself, so no grant runs under a superseded version. The Record then shows both versions: the publication events of 1.0 and 2.0, and the voided grant's own 1.0. The stack is real
// PostgreSQL, the real publication store, Execution's own binder and Ledger; the Trust side is the stack's stand-in. All data is SYNTHETIC.

import (
	"encoding/json"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

func TestAPolicyPublishedBetweenE4AndTheSpendVoidsTheGrantAndTheRecordShowsBothVersions(t *testing.T) {
	s := newStack(t, startMockCase(t))
	s.useStoreBinder(t)
	if err := s.publish(t, "1.0"); err != nil {
		t.Fatal(err)
	}
	g, err := s.trust.issueCreateAt(bg(t), "1.0")
	if err != nil {
		t.Fatal(err)
	}
	published := false
	s.ctl.Boundary = func(p controller.Point) error {
		if p == controller.PointAfterE4 && !published {
			published = true
			return s.publish(t, "2.0") // E4 has just read 1.0 as active; the publication commits before the spend starts
		}
		return nil
	}
	out, err := s.ctl.Execute(bg(t), tenant, g)
	if err != nil || out.Void != controller.VoidPolicySuperseded || out.Receipt != nil {
		t.Fatalf("outcome %+v, %v; want POLICY_SUPERSEDED and no receipt", out, err)
	}
	if n := s.count(t, `SELECT count(*) FROM grant_spend WHERE grant_id = $1`, g); n != 0 {
		t.Errorf("the voided grant was spent %d times", n)
	}
	if n := s.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'DISPATCH_ATTEMPTED' AND object_ref = $1`, g); n != 0 {
		t.Errorf("DISPATCH_ATTEMPTED events = %d, want 0 (nothing was dispatched)", n)
	}
	versions := map[string]bool{}
	rows, err := s.admin.Query(bg(t), `SELECT payload FROM record_event WHERE event_type = 'POLICY_PUBLISHED' ORDER BY seq`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var p struct {
			Version string `json:"version"`
		}
		if err := rows.Scan(&raw); err != nil || json.Unmarshal(raw, &p) != nil {
			t.Fatal(err)
		}
		versions[p.Version] = true
	}
	if !versions["1.0"] || !versions["2.0"] {
		t.Errorf("POLICY_PUBLISHED versions in the Record %v; want both 1.0 and 2.0", versions)
	}
	var raw []byte
	if err := s.admin.QueryRow(bg(t), `SELECT payload FROM record_event WHERE event_type = 'GRANT_VOIDED' AND object_ref = $1`, g).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(raw, &v); err != nil || v["policy_version"] != policyScope+"@1.0" || v["reason"] != "POLICY_SUPERSEDED" {
		t.Errorf("GRANT_VOIDED payload %v (%v); want the grant's own version %s@1.0 and reason POLICY_SUPERSEDED", v, err, policyScope)
	}
}

// The other side of the same line (US-20, REQ-EXE-001; INV-07): a policy published once the grant is spent does not call back a write that has left. The write finishes with its receipt, nothing
// says it was prevented, and a second presentation of the grant sends nothing more.
func TestAPolicyPublishedAfterTheSpendDoesNotUndoTheWriteAndNothingIsSentAgain(t *testing.T) {
	for _, at := range []controller.Point{controller.PointAfterSpend, controller.PointAfterDispatch} {
		s := newStack(t, startMockCase(t))
		s.useStoreBinder(t)
		if err := s.publish(t, "1.0"); err != nil {
			t.Fatal(err)
		}
		g, err := s.trust.issueCreateAt(bg(t), "1.0")
		if err != nil {
			t.Fatal(err)
		}
		s.ctl.Boundary = func(p controller.Point) error {
			if p == at {
				return s.publish(t, "2.0")
			}
			return nil
		}
		out, err := s.ctl.Execute(bg(t), tenant, g)
		if err != nil || out.Void != "" || out.Receipt == nil {
			t.Fatalf("published at %v: outcome %+v, %v; want the write to finish with its receipt", at, out, err)
		}
		s.ctl.Boundary = nil
		if again, err := s.ctl.Execute(bg(t), tenant, g); err != nil || again.Receipt != nil {
			t.Errorf("published at %v: a second presentation gave %+v, %v; want nothing sent", at, again, err)
		}
		if n := s.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'DISPATCH_ATTEMPTED' AND object_ref = $1`, g); n != 1 {
			t.Errorf("published at %v: DISPATCH_ATTEMPTED events = %d, want 1", at, n)
		}
		if n := s.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'GRANT_VOIDED' AND object_ref = $1`, g); n != 0 {
			t.Errorf("published at %v: GRANT_VOIDED events = %d, want 0 (the write was not prevented)", at, n)
		}
		if received, committed := s.totalCreates(t); received != 1 || committed != 1 {
			t.Errorf("published at %v: the target received %d creates and committed %d, want 1 and 1", at, received, committed)
		}
	}
}

// US-08 and US-20 (A297): a decision made under v2 whose admission rule keeps v1 records BOTH versions, each against its own rule; the grant it issued is bound to the newest, and a v3 published
// before the spend voids it (POLICY_SUPERSEDED) with the Record naming the grant's own version. The Decision Record is written by the real writer; the publication is the real store's.
func TestADecisionRecordsBothPolicyVersionsPerRuleAndAV3PublicationVoidsTheGrant(t *testing.T) {
	rw := newRealGrantWorldWith(t,
		decide.PolicyRuleVersion{RuleID: "r_admission", PolicyID: policyScope, Version: "1.0"},
		decide.PolicyRuleVersion{RuleID: "r_permit", PolicyID: policyScope, Version: "2.0"})
	rw.useStoreBinder(t)
	for _, v := range []string{"1.0", "2.0"} {
		if err := rw.publish(t, v); err != nil {
			t.Fatal(err)
		}
	}
	res := rw.write(t)
	id := string(res.Grants[0].GrantId)

	var raw []byte
	if err := rw.admin.QueryRow(bg(t), `SELECT policy_versions_json FROM decision_record WHERE decision_id = $1`, string(res.Record.DecisionId)).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var rules []struct {
		RuleID   string `json:"rule_id"`
		PolicyID string `json:"policy_id"`
		Version  string `json:"version"`
	}
	if err := json.Unmarshal(raw, &rules); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range rules {
		got[r.RuleID] = r.PolicyID + "@" + r.Version
	}
	if len(got) != 2 || got["r_admission"] != policyScope+"@1.0" || got["r_permit"] != policyScope+"@2.0" {
		t.Fatalf("the Decision Record's rules %v; want r_admission at 1.0 and r_permit at 2.0 (both versions, each against its rule)", got)
	}

	if err := rw.publish(t, "3.0"); err != nil { // the policy moves on before the grant is spent (US-20)
		t.Fatal(err)
	}
	out, err := rw.ctl.Execute(bg(t), tenant, id)
	if err != nil || out.Void != controller.VoidPolicySuperseded || out.Receipt != nil {
		t.Fatalf("outcome %+v, %v; want POLICY_SUPERSEDED and no receipt", out, err)
	}
	var vraw []byte
	if err := rw.admin.QueryRow(bg(t), `SELECT payload FROM record_event WHERE event_type = 'GRANT_VOIDED' AND object_ref = $1`, id).Scan(&vraw); err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(vraw, &v); err != nil || v["policy_version"] != policyScope+"@2.0" {
		t.Errorf("GRANT_VOIDED payload %v (%v); want the grant's own version %s@2.0", v, err, policyScope)
	}
}
