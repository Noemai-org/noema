package read_test

// UI-08 console rates (REQ-UI-003, REQ-AUD-003, REQ-SEC-004; INV-04, INV-12, AGENT-21; A1903, A2306): the four rates of the analytics, read through the console's read-only login from the stored
// DECISION_MADE members and counted by console/metrics, equal a different query by the administrator over the stored tables, and an action of another tenant is never in them. SYNTHETIC throughout.

import (
	"strconv"
	"testing"

	"github.com/Noemai-org/noema/services/core/console/metrics"
	"github.com/Noemai-org/noema/services/core/internal/testpg/consoleseed"
)

func (s *seeded) saysWrite(t *testing.T, tenant, corr string, seq int, payload string) {
	t.Helper()
	conn, err := s.admin.Acquire(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	for _, q := range []string{`SET session_replication_role = replica`, `ALTER TABLE record_event DISABLE TRIGGER record_event_verify`} {
		if _, err := conn.Exec(ctx(t), q); err != nil {
			t.Fatal(err)
		}
	}
	defer func() {
		_, _ = conn.Exec(ctx(t), `ALTER TABLE record_event ENABLE ALWAYS TRIGGER record_event_verify`)
		_, _ = conn.Exec(ctx(t), `SET session_replication_role = origin`)
	}()
	if _, err := conn.Exec(ctx(t), `INSERT INTO record_event (event_id, tenant_id, seq, prev_hash, hash, written_by, event_type, object_ref, payload_hash, correlation_id, at, schema_version, actor, body, payload, sig_key_id, sig_value, signed_jcs)
		VALUES ($1, $2, $3::bigint, 'p', $4, 'core-trust', 'DECISION_MADE', 'dec_x', 'ph', $5, $6::timestamptz, '4.16', 'core-trust', '{}', $7::jsonb, 'k', 'v', '\x00'::bytea)`,
		"evt_dm_"+corr+"_"+strconv.Itoa(seq), tenant, strconv.Itoa(seq), "h_dm_"+corr+"_"+strconv.Itoa(seq), corr, consoleseed.At(26, 8, 0), payload); err != nil {
		t.Fatal(err)
	}
}

func rate(t *testing.T, m map[string]any, path ...string) (num, den int64) {
	t.Helper()
	x := get(m, path...)
	if x["status"] != "VALUE" {
		t.Fatalf("%v: %v", path, x)
	}
	return x["numerator"].(int64), x["denominator"].(int64)
}

func TestTheRatesEqualAnIndependentQueryOverTheStoredRequirementsAndNeverReadAnotherTenant(t *testing.T) { // A1903, INV-12, AGENT-21
	s := newSeeded(t)
	A, B := consoleseed.TenantA, consoleseed.TenantB
	yes := func(mode string) string {
		if mode == "" {
			return `{"decision_id":"dec_x","decision_outcome":"ALLOW","write_needed":true}`
		}
		return `{"decision_id":"dec_x","decision_outcome":"ALLOW","write_needed":true,"mode":"` + mode + `"}`
	}
	s.saysWrite(t, A, "corr_c1", 1001, yes("GOVERNED"))
	s.saysWrite(t, A, "corr_c2", 1002, yes("ASSISTED"))
	s.saysWrite(t, A, "corr_c3", 1003, yes(""))
	s.saysWrite(t, A, "corr_c4", 1004, `{"decision_id":"dec_x","decision_outcome":"ESCALATE","write_needed":false}`)
	s.saysWrite(t, A, "corr_c8", 1005, yes(""))
	s.saysWrite(t, A, "corr_c9", 1006, yes("GOVERNED"))
	s.saysWrite(t, B, "corr_c10", 2001, yes("GOVERNED")) // another tenant's action, which needed a write and was verified
	a := s.analytics(t, s.a, metrics.Last7, metrics.Filter{})
	// the ended actions of A in the seven days that needed a write: c1, c2, c3, c8, c9 (c4 needed none, c7 does not say, c5 and c6 are open)
	independent := func(extra string) int64 {
		return s.one(t, `SELECT count(*) FROM investigation i WHERE i.tenant_id = $1 AND i.state IN ('COMPLETED','REJECTED','ESCALATED','EXPIRED') AND i.updated_at >= $2 AND i.updated_at < $3
			AND EXISTS (SELECT 1 FROM record_event e WHERE e.tenant_id = i.tenant_id AND e.correlation_id = i.correlation_id AND e.event_type = 'DECISION_MADE' AND e.payload ->> 'write_needed' = 'true')`+extra, A, week, day27)
	}
	num, den := rate(t, a, "resolution", "verified_resolution_rate")
	if want := independent(``); den != want || want != 5 {
		t.Errorf("denominator: the page %d, the query %d (5 by hand)", den, want)
	}
	if want := independent(` AND i.state = 'COMPLETED' AND EXISTS (SELECT 1 FROM outcome_verdict v WHERE v.tenant_id = i.tenant_id AND v.correlation_id = i.correlation_id AND v.verdict = 'ACHIEVED')`); num != want || want != 3 {
		t.Errorf("verified: the page %d, the query %d (3 by hand: c1, c2, c9)", num, want)
	}
	if n, d := rate(t, a, "resolution", "refusal_rate"); n != independent(` AND i.state = 'REJECTED'`) || n != 1 || d != 5 {
		t.Errorf("refusal %d of %d, want 1 of 5", n, d)
	}
	if n, d := rate(t, a, "resolution", "unknown_rate"); n != 0 || d != 5 {
		t.Errorf("unknown %d of %d, want 0 of 5", n, d)
	}
	if n, d := rate(t, a, "autonomy", "autonomy_rate"); n != 2 || d != 2 { // c1 and c9 were decided in GOVERNED, verified, with no approval and no handoff
		t.Errorf("autonomy %d of %d, want 2 of 2", n, d)
	}
	b := s.analytics(t, s.b, metrics.Last7, metrics.Filter{})
	if n, d := rate(t, b, "resolution", "verified_resolution_rate"); n != 1 || d != 1 {
		t.Errorf("B reads %d of %d, want only its own 1 of 1", n, d)
	}
	// a verifier whose clock is wrong: an UNKNOWN verdict with the later id and the earlier stamp makes the verdicts of c1 differ, so it is no longer achieved
	conn, err := s.admin.Acquire(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx(t), `SET session_replication_role = replica`); err != nil { // the verdict's recovery request is Outcome's to make; the read looks only at the verdict
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx(t), `INSERT INTO outcome_verdict (verdict_id, tenant_id, correlation_id, receipt_id, verification_id, outcome_definition, verdict, reason, predicate_result, evidence_reads, verified_at, json, sig_key_id, sig_value)
		VALUES ('ver_d1', $1, 'corr_c1', 'rcp_1', 'vrf_d1', 'od', 'UNKNOWN', 'synthetic', NULL, ARRAY['evr_x'], $2::timestamptz, '{}', 'k', 'v')`, A, consoleseed.At(26, 8, 10)); err != nil {
		t.Fatal(err)
	}
	a = s.analytics(t, s.a, metrics.Last7, metrics.Filter{})
	if n, d := rate(t, a, "resolution", "verified_resolution_rate"); n != 2 || d != 5 {
		t.Errorf("after the verdict that differs: %d of %d, want 2 of 5", n, d)
	}
	if n, d := rate(t, a, "autonomy", "autonomy_rate"); n != 1 || d != 2 {
		t.Errorf("after the verdict that differs the autonomy rate is %d of %d, want 1 of 2", n, d)
	}
}
