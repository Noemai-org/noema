package main

// EXE-18 (A2121 (a); REQ-TRU-017, REQ-AUD-001; INV-12; SoT §39 "No silent downgrade"; SYNTHETIC): a stored GOVERNED with nobody to hand over to runs in ASSISTED, and the Record says so, once. Trust's decision with
// the recorder's composed configuration and the tenant's own mode.

import (
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// holds are the payloads of the alerts on the tenant's Record, with the emitter of each.
func (w *endWorld) holds(t *testing.T) (out []map[string]any) {
	t.Helper()
	rows, err := w.admin.Query(endCtx(t), `SELECT written_by, payload FROM record_event WHERE tenant_id = $1 AND event_type = 'OPS_ALERT_RAISED' ORDER BY seq`, endTenant)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var by string
		var raw []byte
		if err := rows.Scan(&by, &raw); err != nil {
			t.Fatal(err)
		}
		p := map[string]any{}
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatal(err)
		}
		p["written_by"] = by
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func (w *endWorld) decidedIn(t *testing.T, handoffRef string) (mode string) {
	t.Helper()
	if err := w.admin.QueryRow(endCtx(t), `SELECT payload ->> 'mode' FROM record_event WHERE tenant_id = $1 AND event_type = 'DECISION_MADE' AND object_ref = 'dec_' || substr($2, 5)`, endTenant, handoffRef).Scan(&mode); err != nil {
		t.Fatal(err)
	}
	return mode
}

func TestA2121AStoredGovernedWithNoDestinationRunsInAssistedAndTheRecordSaysSoOnce(t *testing.T) {
	w := newEndWorld(t)
	tierA(t, w.adm, endTenant, r4Governed(t))
	if _, err := w.adm.Exec(endCtx(t), `SELECT capability_mode_apply_t($1, '', 0, true, 'GOVERNED', NULL, NULL, 'operator:op_synthetic_1', now())`, r4Governed(t)); err != nil {
		t.Fatal(err)
	}
	quiet := &unopenableHandoffs{log: redactedLog(nil)}
	for range 2 {
		if got := w.decidedIn(t, w.escalatedAbout(t, r4Governed(t), quiet)); got != "ASSISTED" {
			t.Errorf("decided in %s; nobody can be handed anything, so want ASSISTED", got)
		}
	}
	want := map[string]any{"written_by": "core-trust", "schema_version": "1.0", "alert": "GOVERNED_HELD_AT_ASSISTED", "capability_id": r4Governed(t), "config_version": 1.0, "requested_mode": "GOVERNED", "effective_mode": "ASSISTED",
		"reason": "NO_HANDOFF_DESTINATION"}
	got := w.holds(t)
	if len(got) != 1 {
		t.Fatalf("%d alerts on the Record, want one for two decisions: %v", len(got), got)
	}
	if ref, ok := got[0]["pack_version"].(string); !ok || !strings.Contains(ref, "@") {
		t.Errorf("the alert does not name the pack: %v", got[0])
	}
	delete(got[0], "pack_version")
	if !reflect.DeepEqual(got[0], want) {
		t.Errorf("the alert: %v\nwant       %v", got[0], want)
	}

	setHandoff(t, w.adm, w.rec, endTenant, endCorrelation, 0, toConsole)
	if got := w.decidedIn(t, w.escalatedAbout(t, r4Governed(t), quiet)); got != "GOVERNED" {
		t.Errorf("a destination is chosen and it is decided in %s, want GOVERNED", got)
	}
	if n := len(w.holds(t)); n != 1 {
		t.Errorf("%d alerts, want the one", n)
	}
}

// C1's note on 0108 (A2123): the first lookup of handoff_one is by the type and the object, so the index of 0067 serves it whatever the size of the Record.
func TestTheHandoffOfAReferenceIsFoundThroughTheIndexOfTypeAndObject(t *testing.T) {
	w := newEndWorld(t)
	tx, err := w.admin.Begin(endCtx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(endCtx(t)) //nolint:errcheck // a read
	// a copy of the Record's table and indexes with rows in it: the plan of an empty table shows nothing, and the Record itself takes only signed events
	for _, q := range []string{`CREATE TABLE public.synthetic_event (LIKE public.record_event INCLUDING DEFAULTS INCLUDING CONSTRAINTS INCLUDING INDEXES)`,
		`INSERT INTO public.synthetic_event (event_id, tenant_id, seq, prev_hash, hash, written_by, event_type, object_ref, payload_hash, correlation_id, at, schema_version, actor, body, payload, sig_key_id, sig_value, signed_jcs)
		 SELECT 'evt_' || n, '` + endTenant + `', n, 'p' || n, 'h' || n, 'core-trust', CASE n % 5 WHEN 0 THEN 'DECISION_MADE' ELSE 'GRANT_ISSUED' END, 'dec_' || (n - n % 5), 'x', 'corr_' || (n / 10), now(), '3.0', 'core-trust', '{}',
		        '{}', 'k', 's', '' FROM generate_series(1, 5000) n`,
		`ANALYZE public.synthetic_event`} {
		if _, err := tx.Exec(endCtx(t), q); err != nil {
			t.Fatal(err)
		}
	}
	var body string
	if err := tx.QueryRow(endCtx(t), `SELECT prosrc FROM pg_proc WHERE proname = 'handoff_one'`).Scan(&body); err != nil {
		t.Fatal(err)
	}
	body = strings.NewReplacer("p_tenant", "'"+endTenant+"'", "p_handoff_ref", "'hof_2500'", "public.record_event e", "public.synthetic_event e").Replace(body)
	rows, err := tx.Query(endCtx(t), `EXPLAIN (COSTS OFF) `+body)
	if err != nil {
		t.Fatal(err)
	}
	var plan []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	said := strings.Join(plan, "\n")
	if !regexp.MustCompile(`on synthetic_event e\n\s+Index Cond: .*event_type = 'DECISION_MADE'.*object_ref = 'dec_2500'`).MatchString(said) {
		t.Errorf("the reference is not looked up through the index:\n%s", said)
	}
}
