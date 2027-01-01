package read_test

// UI-08 slice 4 (REQ-UI-003, REQ-SEC-004, REQ-AUD-001, REQ-TRU-017; INV-04, INV-12, AGENT-13, AGENT-21; A1901 items 4 and 6, A1903, A2028): what the console reads of its own tenant's approvals and
// actions, on a real PostgreSQL with every migration, through the read-only console login (migration 0234). Facts only: the words and the states are worked out in console/derive. SYNTHETIC data.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/console/read"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// acWorld adds what an approval and an action are made of: an investigation, a confirmation request with its packet and answer, and the Record's events of the correlation.
type acWorld struct {
	*world
	trustT map[string]*pgxpool.Pool
}

func newACWorld(t *testing.T) *acWorld {
	t.Helper()
	return &acWorld{world: newWorld(t), trustT: map[string]*pgxpool.Pool{}}
}

const insertRequest = `INSERT INTO confirmation_request (tenant_id, confirmation_request_id, correlation_id, intent_id, intent_version, principal_id, intent_hash, capability_id, target_ref,
	params_hash, evidence_set_hash, plan_hash, policy_version, binding_hash, requirement, requester_id, expires_at, supersedes_request_id)
	VALUES ($1, $2, $3, 'int_1', 1, 'prn_1', 'sha256:i1', $4, $5, 'sha256:p1', 'sha256:e1', 'sha256:l1', 'pol_v1', $6, 'SELF', 'prn_1', now() + make_interval(secs => $7::float8), NULLIF($8, ''))`

func bindingHash(capability, target string) string {
	s := `{"capability_id":"` + capability + `","evidence_set_hash":"sha256:e1","intent_hash":"sha256:i1","params_hash":"sha256:p1","plan_hash":"sha256:l1","policy_version":"pol_v1","principal_id":"prn_1","target_ref":"` + target + `"}`
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func (w *acWorld) investigation(tenant, id, corr string, steps ...string) {
	w.t.Helper()
	c := ctx(w.t)
	if _, err := w.admin.Exec(c, `INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, principal_ref, principal_role, authn_ref) VALUES ($1, $2, $3, $4, 'RECEIVED', 0, 'prn_1', 'ops', 'ses_synth01')`,
		tenant, id, "recev_"+id[4:], corr); err != nil {
		w.t.Fatal(err)
	}
	for i, s := range steps {
		if _, err := w.admin.Exec(c, `UPDATE investigation SET state = $3, state_version = $4, updated_at = now() WHERE tenant_id = $1 AND investigation_id = $2`, tenant, id, s, i+1); err != nil {
			w.t.Fatal(err)
		}
	}
}

func (w *acWorld) request(tenant, id, corr, capability, target string, ttl time.Duration, supersedes string) {
	w.t.Helper()
	if _, err := w.admin.Exec(ctx(w.t), insertRequest, tenant, id, corr, capability, target, bindingHash(capability, target), ttl.Seconds(), supersedes); err != nil {
		w.t.Fatal(err)
	}
}

func (w *acWorld) packet(tenant, id string) {
	w.t.Helper()
	if err := testpg.StorePacket(ctx(w.t), w.admin, w.packetLogin(tenant), tenant, id); err != nil {
		w.t.Fatal(err)
	}
}

func (w *acWorld) packetLogin(tenant string) *pgxpool.Pool {
	if p, ok := w.trustT[tenant]; ok {
		return p
	}
	w.t.Helper()
	p := testpg.TenantLogin(w.t, w.admin, w.dsn, "trust_rw", tenant)
	w.trustT[tenant] = p
	return p
}

func (w *acWorld) answer(tenant, event, id, response string) {
	w.t.Helper()
	if _, err := w.admin.Exec(ctx(w.t), `INSERT INTO confirmation_answer (tenant_id, confirmation_event_id, confirmation_request_id, response, approver_id, approver_roles) VALUES ($1, $2, $3, $4, 'prn_2', ARRAY['approver'])`,
		tenant, event, id, response); err != nil {
		w.t.Fatal(err)
	}
}

// event puts one event of a correlation on the Record, as Trust does.
func (w *acWorld) event(tenant, corr, typ string, payload map[string]any) {
	w.t.Helper()
	version, _ := contracts.EventMinor(typ)
	w.n++
	w.tx(w.trust[tenant], func(tx pgx.Tx) error {
		_, err := w.rec.Append(ctx(w.t), tx, chain.Event{TenantID: tenant, CorrelationID: corr, WrittenBy: "core-trust", Actor: "core-trust", EventType: typ, ObjectRef: "obj_" + strings.ToLower(typ[:3]) + itoa(w.n), SchemaVersion: version, Payload: payload})
		return err
	})
}

func itoa(n int) string { return string(rune('a'+n%26)) + string(rune('a'+(n/26)%26)) }

// REQ-SEC-004, INV-12: each login sees only its own tenant's approvals; the page's backend can check the packet against its hash.
func TestApprovalsAreReadForTheLoginsOwnTenantOnly(t *testing.T) {
	w := newACWorld(t)
	w.investigation(tenantA, "inv_a1", "corr_a1", "EVALUATING", "AWAITING_CONFIRMATION")
	w.request(tenantA, "cfr_a1", "corr_a1", "syn.cap.one", "tgt_a1", time.Hour, "")
	w.packet(tenantA, "cfr_a1")
	w.request(tenantB, "cfr_b1", "corr_b1", "syn.cap.one", "tgt_b1", time.Hour, "")
	w.packet(tenantB, "cfr_b1")

	pg, err := w.console[tenantA].Approvals(ctx(t), "WAITING", nil, 10)
	if err != nil || len(pg.Rows) != 1 || pg.Rows[0].RequestID != "cfr_a1" {
		t.Fatalf("tenant A reads %+v, %v", pg.Rows, err)
	}
	r := pg.Rows[0]
	sum := sha256.Sum256([]byte(r.PacketJSON))
	if r.PacketHash != "sha256:"+hex.EncodeToString(sum[:]) || r.InvestigationID != "inv_a1" || r.InvestigationState != "AWAITING_CONFIRMATION" || r.Capability != "syn.cap.one" {
		t.Errorf("the row is %+v", r)
	}
	if r.BindingHash != bindingHash("syn.cap.one", "tgt_a1") { // A2305: the binding hash the identity provider is told, from the request's own stored column, never computed here
		t.Errorf("the binding hash is %q", r.BindingHash)
	}
	pb, err := w.console[tenantB].Approvals(ctx(t), "ALL", nil, 10)
	if err != nil || len(pb.Rows) != 1 || pb.Rows[0].RequestID != "cfr_b1" {
		t.Fatalf("tenant B reads %+v, %v", pb.Rows, err)
	}
	if _, _, found, err := w.console[tenantB].Approval(ctx(t), "cfr_a1"); err != nil || found {
		t.Errorf("B reads A's request by its ID: found=%v err=%v", found, err)
	}
	if _, _, found, err := w.console[tenantA].Approval(ctx(t), "cfr_a1"); err != nil || !found {
		t.Errorf("A does not read its own request by its ID: found=%v err=%v", found, err)
	}
}

// A1901 item 4: soonest expiry first for the waiting; answered, declined and replaced requests are not waiting; a replaced request is left out; ALL is newest first; paging has no gap or repeat.
func TestWaitingApprovalsComeSoonestExpiryFirstAndRepliedOnesAreNotWaiting(t *testing.T) {
	w := newACWorld(t)
	for i, c := range []struct {
		id  string
		ttl time.Duration
	}{{"cfr_c1", 3 * time.Hour}, {"cfr_c2", time.Hour}, {"cfr_c3", 2 * time.Hour}, {"cfr_c4", 4 * time.Hour}, {"cfr_c5", 5 * time.Hour}} {
		corr := "corr_c" + string(rune('1'+i))
		w.investigation(tenantA, "inv_c"+string(rune('1'+i)), corr, "EVALUATING", "AWAITING_CONFIRMATION")
		w.request(tenantA, c.id, corr, "syn.cap.one", "tgt_"+c.id, c.ttl, "")
		w.packet(tenantA, c.id)
	}
	w.answer(tenantA, "cfe_c4", "cfr_c4", "DECLINE")
	w.answer(tenantA, "cfe_c5", "cfr_c5", "ACCEPT")
	w.request(tenantA, "cfr_c6", "corr_c5", "syn.cap.one", "tgt_cfr_c5", 6*time.Hour, "cfr_c5") // replaces c5: c5 is left out
	w.packet(tenantA, "cfr_c6")

	var got []string
	var after *read.Cursor
	for i := 0; i < 5; i++ {
		pg, err := w.console[tenantA].Approvals(ctx(t), "WAITING", after, 2)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range pg.Rows {
			got = append(got, r.RequestID)
		}
		if pg.Next == nil {
			break
		}
		after = pg.Next
	}
	if strings.Join(got, ",") != "cfr_c2,cfr_c3,cfr_c1,cfr_c6" {
		t.Errorf("waiting, in order: %v", got)
	}
	all, err := w.console[tenantA].Approvals(ctx(t), "ALL", nil, 50)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, r := range all.Rows {
		ids[r.RequestID] = true
	}
	if ids["cfr_c5"] || !ids["cfr_c4"] || len(all.Rows) != 5 {
		t.Errorf("all: %v (the replaced request must be left out, the declined one shown)", ids)
	}
	for _, r := range all.Rows {
		if r.RequestID == "cfr_c4" && (r.Response != "DECLINE" || r.AnsweredAt == nil) {
			t.Errorf("the declined request reads %+v", r)
		}
	}
}

// AGENT-21: the facts of what happened after an approval come from the Record (verdict, dispatch, unknown slot), never from a state alone.
func TestAnApprovalCarriesWhatTheRecordSaysHappenedAfterIt(t *testing.T) {
	w := newACWorld(t)
	w.investigation(tenantA, "inv_d1", "corr_d1", "EVALUATING", "AWAITING_CONFIRMATION", "PLANNED", "EXECUTING", "AWAITING_VERIFICATION")
	w.request(tenantA, "cfr_d1", "corr_d1", "syn.cap.one", "tgt_d1", time.Hour, "")
	w.packet(tenantA, "cfr_d1")
	w.answer(tenantA, "cfe_d1", "cfr_d1", "ACCEPT")
	one, _, found, err := w.console[tenantA].Approval(ctx(t), "cfr_d1")
	if err != nil || !found || one.Response != "ACCEPT" || one.Dispatched || one.Verdict != "" || one.SlotUnknown {
		t.Fatalf("before anything was sent: %+v found=%v err=%v", one, found, err)
	}
	w.event(tenantA, "corr_d1", "DISPATCH_ATTEMPTED", map[string]any{"attempt": 1, "capability_id": "syn.cap.one"})
	w.event(tenantA, "corr_d1", "VERDICT", map[string]any{"reason": "PREDICATE_TRUE", "verification_id": "vrf_1", "verdict": map[string]any{"verdict": "ACHIEVED", "verdict_id": "ver_1", "receipt_id": "rcp_1", "predicate_result": true, "evidence_reads": []string{"evr_1"}, "verified_at": "2026-12-25T09:00:00Z"}})
	one, _, _, err = w.console[tenantA].Approval(ctx(t), "cfr_d1")
	if err != nil || !one.Dispatched || one.Verdict != "ACHIEVED" {
		t.Errorf("after a dispatch and a verdict: %+v %v", one, err)
	}
	other, _, _, _ := w.console[tenantB].Approval(ctx(t), "cfr_d1")
	if other.Verdict != "" || other.RequestID != "" {
		t.Errorf("tenant B reads facts of A's request: %+v", other)
	}
}

func TestAActionIsReadFromTheRecordAsScalarsForTheLoginsOwnTenant(t *testing.T) {
	w := newACWorld(t)
	w.investigation(tenantA, "inv_e1", "corr_e1", "EVALUATING", "AWAITING_CONFIRMATION", "PLANNED", "EXECUTING", "AWAITING_VERIFICATION", "COMPLETED")
	w.event(tenantA, "corr_e1", "INPUT_RECEIVED", map[string]any{"channel": "text"})
	w.event(tenantA, "corr_e1", "INTENT_ADMITTED", map[string]any{"intent_node": "syn.cap.one"})
	w.event(tenantA, "corr_e1", "EVIDENCE_READ", map[string]any{"capability_id": "syn.cap.one"})
	w.event(tenantA, "corr_e1", "DECISION_MADE", map[string]any{"decision_id": "dec_e1", "decision_outcome": "CONFIRM", "mode": "GOVERNED", "reason_codes": []string{"demo.reason.stale"}})
	w.request(tenantA, "cfr_e1", "corr_e1", "syn.cap.one", "tgt_e1", time.Hour, "")
	w.packet(tenantA, "cfr_e1")
	w.answer(tenantA, "cfe_e1", "cfr_e1", "ACCEPT")
	w.event(tenantA, "corr_e1", "CONFIRMATION_REQUESTED", map[string]any{"confirmation_request_id": "cfr_e1"})
	w.event(tenantA, "corr_e1", "GRANT_ISSUED", map[string]any{"grant_id": "grt_e1"})
	w.event(tenantA, "corr_e1", "DISPATCH_ATTEMPTED", map[string]any{"attempt": 1, "capability_id": "syn.cap.one"})
	w.event(tenantA, "corr_e1", "VERDICT", map[string]any{"reason": "PREDICATE_TRUE", "verification_id": "vrf_2", "verdict": map[string]any{"verdict": "ACHIEVED", "verdict_id": "ver_2", "receipt_id": "rcp_2", "predicate_result": true, "evidence_reads": []string{"evr_1"}, "verified_at": "2026-12-25T09:00:00Z"}})
	w.investigation(tenantB, "inv_f1", "corr_f1", "EVALUATING")

	c, _, found, err := w.console[tenantA].Action(ctx(t), "inv_e1")
	if err != nil || !found {
		t.Fatalf("the action: found=%v err=%v", found, err)
	}
	if c.Ref != "inv_e1" || c.State != "COMPLETED" || c.Capability != "syn.cap.one" || c.DecisionOutcome != "CONFIRM" || c.DecisionMode != "GOVERNED" || c.DecisionReason != "demo.reason.stale" ||
		c.Verdict != "ACHIEVED" || c.StartedAt == nil || c.UnderstoodAt == nil || c.EvidenceAt == nil || c.DecisionAt == nil || c.ApprovalRequestedAt == nil || c.ApprovalResponse != "ACCEPT" ||
		c.GrantAt == nil || c.DispatchAt == nil || c.VerdictAt == nil || c.ApprovalExpired || c.TargetMasked == "" {
		t.Errorf("the action reads %+v", c)
	}
	if _, _, found, err := w.console[tenantB].Action(ctx(t), "inv_e1"); err != nil || found {
		t.Errorf("tenant B reads A's action: found=%v err=%v", found, err)
	}
	if _, _, found, _ := w.console[tenantA].Action(ctx(t), "inv_f1"); found {
		t.Error("tenant A reads B's action")
	}
	pg, err := w.console[tenantA].Actions(ctx(t), nil, 10)
	if err != nil || len(pg.Rows) != 1 || pg.Rows[0].Ref != "inv_e1" {
		t.Errorf("A's actions: %+v %v", pg.Rows, err)
	}
	if _, _, found, err := w.console[tenantA].Action(ctx(t), "inv_x'; DROP TABLE tenant;--"); err == nil || found || !errors.Is(err, read.ErrUnavailable) {
		t.Errorf("an action reference that is not one: found=%v err=%v", found, err)
	}
}

func TestActionsPageNewestChangeFirstWithoutGapOrRepeat(t *testing.T) {
	w := newACWorld(t)
	for i := 1; i <= 5; i++ {
		w.investigation(tenantA, "inv_p"+string(rune('0'+i)), "corr_p"+string(rune('0'+i)), "EVALUATING")
		time.Sleep(15 * time.Millisecond)
	}
	var got []string
	var after *read.Cursor
	for i := 0; i < 6; i++ {
		pg, err := w.console[tenantA].Actions(ctx(t), after, 2)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range pg.Rows {
			got = append(got, r.Ref)
		}
		if pg.Next == nil {
			break
		}
		after = pg.Next
	}
	if strings.Join(got, ",") != "inv_p5,inv_p4,inv_p3,inv_p2,inv_p1" {
		t.Errorf("actions, newest change first: %v", got)
	}
}

// AGENT-21: the verdict that counts is the LATEST one of the Record, never the first: an unknown outcome that a later check resolved is resolved, and one that was achieved and later found otherwise is not.
// Both verdicts are checks of the ONE receipt (a later check of the same receipt is a new verification with its own ID): a later check of a different receipt is another step, which TestAMultiStep... holds to.
func TestTheLatestVerdictOfTheRecordIsTheOneThatCounts(t *testing.T) {
	w := newACWorld(t)
	w.investigation(tenantA, "inv_g1", "corr_g1", "EVALUATING", "AWAITING_CONFIRMATION", "PLANNED", "EXECUTING", "AWAITING_VERIFICATION")
	w.request(tenantA, "cfr_g1", "corr_g1", "syn.cap.one", "tgt_g1", time.Hour, "")
	w.packet(tenantA, "cfr_g1")
	w.answer(tenantA, "cfe_g1", "cfr_g1", "ACCEPT")
	verdict := func(id, v string) map[string]any {
		return map[string]any{"reason": "PREDICATE_TRUE", "verification_id": "vrf_" + id, "verdict": map[string]any{"verdict": v, "verdict_id": "ver_" + id, "receipt_id": "rcp_g1", "predicate_result": v == "ACHIEVED", "evidence_reads": []string{"evr_1"}, "verified_at": "2026-12-25T09:00:00Z"}}
	}
	w.event(tenantA, "corr_g1", "VERDICT", verdict("1", "UNKNOWN"))
	w.event(tenantA, "corr_g1", "VERDICT", verdict("2", "ACHIEVED"))
	a, _, _, err := w.console[tenantA].Approval(ctx(t), "cfr_g1")
	c, _, _, err2 := w.console[tenantA].Action(ctx(t), "inv_g1")
	if err != nil || err2 != nil || a.Verdict != "ACHIEVED" || c.Verdict != "ACHIEVED" {
		t.Errorf("approval %q (%v), action %q (%v): the later verdict is the one that counts", a.Verdict, err, c.Verdict, err2)
	}
}

// AGENT-21, INV-04 (SR and SR2 on noema#1904, blocking): an action of two steps is verified only when EVERY dispatched step has a latest verdict ACHIEVED. A first step that was achieved does not
// make an action verified while a second step was sent and not yet checked, has a receipt with no verdict, or was found otherwise. A missing verdict is not achieved.
func TestAMultiStepActionIsVerifiedOnlyWhenEveryDispatchedStepIs(t *testing.T) {
	w := newACWorld(t)
	verdict := func(rcp, v string) map[string]any {
		return map[string]any{"reason": "PREDICATE_TRUE", "verification_id": "vrf_" + rcp + v[:3], "verdict": map[string]any{"verdict": v, "verdict_id": "ver_" + rcp + v[:3], "receipt_id": rcp, "predicate_result": v == "ACHIEVED", "evidence_reads": []string{"evr_1"}, "verified_at": "2026-12-25T09:00:00Z"}}
	}
	step := func(corr, rcp string, attempt int) {
		w.event(tenantA, corr, "DISPATCH_ATTEMPTED", map[string]any{"attempt": attempt, "capability_id": "syn.cap.one"})
		w.event(tenantA, corr, "RECEIPT", map[string]any{"receipt_id": rcp, "execution_state": "ACKNOWLEDGED"})
	}
	cases := []struct {
		name string
		play func(corr string)
		want string // the verdict the console reads: ACHIEVED only when every step is
	}{
		{"step two sent and not yet received", func(c string) {
			step(c, "rcp_a1", 1)
			w.event(tenantA, c, "VERDICT", verdict("rcp_a1", "ACHIEVED"))
			w.event(tenantA, c, "DISPATCH_ATTEMPTED", map[string]any{"attempt": 2, "capability_id": "syn.cap.one"})
		}, ""},
		{"step two has a receipt and no verdict", func(c string) {
			step(c, "rcp_b1", 1)
			w.event(tenantA, c, "VERDICT", verdict("rcp_b1", "ACHIEVED"))
			step(c, "rcp_b2", 2)
		}, ""},
		{"step two is found not achieved", func(c string) {
			step(c, "rcp_c1", 1)
			w.event(tenantA, c, "VERDICT", verdict("rcp_c1", "ACHIEVED"))
			step(c, "rcp_c2", 2)
			w.event(tenantA, c, "VERDICT", verdict("rcp_c2", "NOT_ACHIEVED"))
		}, "NOT_ACHIEVED"},
		{"step one is later found not achieved", func(c string) {
			step(c, "rcp_d1", 1)
			w.event(tenantA, c, "VERDICT", verdict("rcp_d1", "ACHIEVED"))
			step(c, "rcp_d2", 2)
			w.event(tenantA, c, "VERDICT", verdict("rcp_d2", "ACHIEVED"))
			w.event(tenantA, c, "VERDICT", verdict("rcp_d1", "NOT_ACHIEVED"))
		}, "NOT_ACHIEVED"},
		{"step two's grant was issued and nothing was sent", func(c string) {
			step(c, "rcp_e1", 1)
			w.event(tenantA, c, "VERDICT", verdict("rcp_e1", "ACHIEVED"))
			w.event(tenantA, c, "GRANT_ISSUED", map[string]any{"grant_id": "grt_e2"})
		}, "ACHIEVED"},
		{"both steps achieved", func(c string) {
			step(c, "rcp_f1", 1)
			w.event(tenantA, c, "VERDICT", verdict("rcp_f1", "ACHIEVED"))
			step(c, "rcp_f2", 2)
			w.event(tenantA, c, "VERDICT", verdict("rcp_f2", "ACHIEVED"))
		}, "ACHIEVED"},
	}
	for i, tc := range cases {
		corr, inv, req := "corr_m"+itoa(i), "inv_m"+itoa(i), "cfr_m"+itoa(i)
		w.investigation(tenantA, inv, corr, "EVALUATING", "AWAITING_CONFIRMATION", "PLANNED", "EXECUTING", "AWAITING_VERIFICATION")
		w.request(tenantA, req, corr, "syn.cap.one", "tgt_"+itoa(i), time.Hour, "")
		w.packet(tenantA, req)
		w.answer(tenantA, "cfe_m"+itoa(i), req, "ACCEPT")
		tc.play(corr)
		a, _, _, err := w.console[tenantA].Approval(ctx(t), req)
		c, _, _, err2 := w.console[tenantA].Action(ctx(t), inv)
		if err != nil || err2 != nil || a.Verdict != tc.want || c.Verdict != tc.want {
			t.Errorf("%s: approval %q (%v), action %q (%v), want %q", tc.name, a.Verdict, err, c.Verdict, err2, tc.want)
		}
	}
}
