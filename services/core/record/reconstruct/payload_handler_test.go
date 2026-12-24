package reconstruct_test

// REC-19 (A1110, A1114; REQ-AUD-003, REQ-AUD-004, REQ-SEC-003, REQ-SEC-004; INV-12, INV-14): the reconstruction view serves each event's contract-defined payload to the audit principal and to
// nobody else; every read writes one RECORD_ACCESSED line, and nothing is served when that write fails. Every test runs the handler over a real Record written by the real appender under the
// tenants' own logins and read back by their record_read logins; no failure is mocked except the sink's own, which has no other way to fail on demand. SYNTHETIC data only (AGENT-25).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

const (
	pgrant   = "grt_synth0001"
	pcap     = "test.cap.create_case"
	pidem    = "idk_v1_cdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcd"
	pdigest  = "sha256:abababababababababababababababababababababababababababababababab"
	pcorr    = "corr_payload01"
	ptarget  = "test.transaction:TX0001"
	pat      = "2026-11-02T09:00:05Z"
	pat2     = "2026-11-02T09:30:00Z"
	psecret1 = "n_deadbeef0123"
)

// payloadStory is a correlation whose seven event types have a contract-defined payload in the record-event.v3 enum (the writer is still v3), each stored with the members the contract
// serves and with more that it never serves: the nonce of the spend, the logical action, the query and items of a read, the signature of the verdict, the triggers of the watch.
func payloadStory() []ev {
	return []ev{
		{writtenBy: "core-trust", eventType: "GRANT_ISSUED", objectRef: pgrant, payload: map[string]any{"grant_id": pgrant, "capability_id": pcap, "expires_at": "2026-11-02T10:00:00Z"}},
		{writtenBy: "core-execution", eventType: "GRANT_SPENT", objectRef: pgrant, payload: map[string]any{"grant_id": pgrant, "attempt": 1, "idempotency_key": pidem, "nonce": psecret1}},
		{writtenBy: "core-execution", eventType: "DISPATCH_ATTEMPTED", objectRef: pgrant, payload: map[string]any{"attempt": 1, "capability": pcap, "idempotency_key": pidem, "params_hash": pdigest,
			"target_ref": ptarget, "logical_action": pcap}},
		{writtenBy: "core-execution", eventType: "RECEIPT", objectRef: pgrant, payload: map[string]any{"receipt_id": "rcp_synth0001", "grant_id": pgrant, "attempt": 1, "idempotency_key": pidem,
			"execution_state": "OUTCOME_UNKNOWN", "transport_result": "TIMEOUT", "receipt_signature": "sigval"}},
		{writtenBy: "core-outcome", eventType: "VERIFICATION_READ", objectRef: "ver_synth0001", payload: map[string]any{"receipt_id": "rcp_synth0001", "verdict_id": "ver_synth0001", "attempt": 1,
			"page": 1, "status": "OK", "read_at": pat, "query": map[string]any{"by": "key"}, "items": []any{map[string]any{"k": "v"}}}},
		{writtenBy: "core-outcome", eventType: "VERDICT", objectRef: "ver_synth0001", payload: map[string]any{"reason": "PREDICATE_TRUE", "verification_id": "vrf_synth0001", "verdict": map[string]any{
			"verdict": "ACHIEVED", "verdict_id": "ver_synth0001", "receipt_id": "rcp_synth0001", "evidence_reads": []any{"evr_synth0001"}, "predicate_result": true, "verified_at": pat,
			"signature": map[string]any{"value": "sigval"}, "tenant_id": tenant}}},
		{writtenBy: "core-outcome", eventType: "WATCH_CREATED", objectRef: "wat_synth0001", payload: map[string]any{"watch_id": "wat_synth0001", "verdict_id": "ver_synth0001",
			"next_check_at": pat2, "deadline_at": pat2, "triggers": []any{"t1"}}},
		{writtenBy: "core-outcome", eventType: "RECOVERY_REQUESTED", objectRef: "rrq_synth0001", payload: map[string]any{"recovery_request_id": "rrq_synth0001", "verdict_id": "ver_synth0001",
			"reason": "PREDICATE_FALSE", "note": "x"}},
		{writtenBy: "core-trust", eventType: "DECISION_MADE", objectRef: "dec_synth0001", payload: map[string]any{"decision_outcome": "ALLOW", "decision_id": "dec_synth0001"}},
	}
}

// servedPayloads is what the view serves for payloadStory, by event type (numbers as JSON decoding gives them).
func servedPayloads() map[string]map[string]any {
	return map[string]map[string]any{
		"GRANT_SPENT":        {"grant_id": pgrant, "attempt": json.Number("1"), "idempotency_key": pidem},
		"DISPATCH_ATTEMPTED": {"attempt": json.Number("1"), "capability": pcap, "idempotency_key": pidem, "params_hash": pdigest, "target_ref": ptarget},
		"RECEIPT":            {"receipt_id": "rcp_synth0001", "grant_id": pgrant, "attempt": json.Number("1"), "idempotency_key": pidem},
		"VERIFICATION_READ":  {"receipt_id": "rcp_synth0001", "verdict_id": "ver_synth0001", "attempt": json.Number("1"), "page": json.Number("1"), "status": "OK", "read_at": pat},
		"VERDICT": {"reason": "PREDICATE_TRUE", "verification_id": "vrf_synth0001", "verdict": map[string]any{"verdict": "ACHIEVED", "verdict_id": "ver_synth0001", "receipt_id": "rcp_synth0001",
			"evidence_reads": []any{"evr_synth0001"}, "predicate_result": true, "verified_at": pat}},
		"WATCH_CREATED":      {"watch_id": "wat_synth0001", "verdict_id": "ver_synth0001", "next_check_at": pat2, "deadline_at": pat2},
		"RECOVERY_REQUESTED": {"recovery_request_id": "rrq_synth0001", "verdict_id": "ver_synth0001", "reason": "PREDICATE_FALSE"},
		"DECISION_MADE":      {"decision_outcome": "ALLOW", "decision_id": "dec_synth0001"}, // minor 4.15 (A2026) defines it
	}
}

// sink is an access sink that records what it is given, and fails when it is told to.
type sink struct {
	mu  sync.Mutex
	got []reconstruct.AccessEntry
	err error
}

func (s *sink) LogAccess(_ context.Context, e reconstruct.AccessEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.got = append(s.got, e)
	return s.err
}

// decodeNumbers decodes JSON with its numbers kept as json.Number: the Record holds integers only, and a float is no part of the tests.
func decodeNumbers(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	return dec.Decode(v)
}

type payloadEntry struct {
	RecordEventID string         `json:"record_event_id"`
	EventType     string         `json:"event_type"`
	Payload       map[string]any `json:"payload"`
}

func payloadsOf(t *testing.T, out map[string]any) []payloadEntry {
	t.Helper()
	raw, ok := out["payloads"]
	if !ok {
		return nil
	}
	b, _ := json.Marshal(raw)
	var list []payloadEntry
	if err := decodeNumbers(b, &list); err != nil {
		t.Fatalf("payloads: %v", err)
	}
	return list
}

func auditor(tenantID string) Caller {
	return Caller{TenantID: tenantID, Principal: "auditor:usr_synth_900", Roles: []string{"audit"}}
}

func newHandler(w *world, c Caller, s reconstruct.AccessSink) *reconstruct.Handler {
	return &reconstruct.Handler{DBs: w.dbs(), Auth: fixedAuth{c}, IDs: ids.New(clock.NewManual(time.Unix(0, 0)), zeros{}), Access: s}
}

// A1110, REQ-AUD-004: the audit principal is served the contract-defined payload of each event that has one, built from the contract's members and nothing else, and each entry cites the event
// it belongs to. An event whose type has no payload in the contract (the decision, the grant) has no entry.
func TestTheAuditPrincipalIsServedTheContractPayloadOfEachEventAndOnlyThose(t *testing.T) {
	w := newWorld(t)
	stored := w.append(t, tenant, pcorr, payloadStory()...)
	s := &sink{}
	rec, out := serve(t, newHandler(w, auditor(tenant), s), pcorr)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	list := payloadsOf(t, out)
	want := servedPayloads()
	if len(list) != len(want) {
		t.Fatalf("%d payloads, want %d: %s", len(list), len(want), rec.Body.String())
	}
	byType := map[string]string{}
	for i, e := range payloadStory() {
		byType[e.eventType] = stored[i].EventID
	}
	for _, p := range list {
		w, ok := want[p.EventType]
		if !ok {
			t.Errorf("a payload of %s, which has none in the contract", p.EventType)
			continue
		}
		if !reflect.DeepEqual(p.Payload, w) {
			t.Errorf("%s: served %v, want %v", p.EventType, p.Payload, w)
		}
		if p.RecordEventID != byType[p.EventType] {
			t.Errorf("%s cites %s, the event is %s", p.EventType, p.RecordEventID, byType[p.EventType])
		}
	}
	for _, secret := range []string{psecret1, "sigval", "transport_result", "logical_action", "triggers", "receipt_signature"} {
		if strings.Contains(rec.Body.String(), secret) {
			// the events array carries the hashed bodies, never the payloads: a stored member that the contract does not list appears nowhere in the body
			t.Errorf("the body carries %q, a stored member that the contract does not define", secret)
		}
	}
	if len(s.got) != 1 || s.got[0].Outcome != "SERVED" {
		t.Errorf("access entries %+v, want one SERVED", s.got)
	}
}

// A1110: only the audit principal reads the payloads. Another principal that can read the view today (an audit session of another staff kind, which only a custom authoriser can make) keeps
// the view without payloads, and the ops role is refused as before: access is not widened.
func TestOnlyTheAuditPrincipalReadsThePayloads(t *testing.T) {
	w := newWorld(t)
	w.append(t, tenant, pcorr, payloadStory()...)
	for _, c := range []struct {
		name     string
		caller   Caller
		status   int
		payloads bool
	}{
		{"the audit principal", auditor(tenant), 200, true},
		{"a regulator with the audit role", Caller{TenantID: tenant, Principal: "regulator:usr_synth_1", Roles: []string{"audit"}}, 200, false},
		{"an admin with the audit role", Caller{TenantID: tenant, Principal: "admin:usr_synth_2", Roles: []string{"audit"}}, 200, false},
		{"an operator with the audit role", Caller{TenantID: tenant, Principal: "operator:usr_synth_3", Roles: []string{"audit"}}, 200, false},
		{"the ops role", Caller{TenantID: tenant, Principal: "operator:usr_synth_3", Roles: []string{"ops"}}, 404, false},
		{"an auditor without the audit role", Caller{TenantID: tenant, Principal: "auditor:usr_synth_4", Roles: []string{"viewer"}}, 404, false},
		{"an approver with the audit role", Caller{TenantID: tenant, Principal: "approver:usr_synth_5", Roles: []string{"audit"}}, 404, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			rec, out := serve(t, newHandler(w, c.caller, &sink{}), pcorr)
			if rec.Code != c.status {
				t.Fatalf("%d %s, want %d", rec.Code, rec.Body.String(), c.status)
			}
			if got := len(payloadsOf(t, out)) > 0; got != c.payloads {
				t.Errorf("payloads served %v, want %v", got, c.payloads)
			}
			if _, has := out["payloads"]; has != c.payloads {
				t.Errorf("the payloads member is present %v, want %v", has, c.payloads)
			}
			if c.status == 200 && out["events"] == nil {
				t.Errorf("the view itself is gone: %s", rec.Body.String())
			}
		})
	}
}

// INV-12, REQ-SEC-004: the tenant is the session's. The same correlation exists in two tenants with different content; each auditor reads only its own tenant's payloads, and a correlation
// that only the other tenant holds is unknown (the same answer as an absent one), whatever the request names.
func TestThePayloadsAreOfTheSessionsTenantAndAnotherTenantsCorrelationIsUnknown(t *testing.T) {
	w := newWorld(t)
	w.append(t, tenant, pcorr, payloadStory()...)
	other2 := payloadStory()
	other2[1].payload["attempt"] = 2
	other2[1].payload["idempotency_key"] = strings.Replace(pidem, "cdcd", "efef", 1)
	w.append(t, other, pcorr, other2...)
	w.append(t, other, "corr_onlyother1", other2...)
	get := func(c Caller, corr string) (int, []payloadEntry) {
		rec, out := serve(t, newHandler(w, c, &sink{}), corr)
		return rec.Code, payloadsOf(t, out)
	}
	code, mine := get(auditor(tenant), pcorr)
	code2, theirs := get(auditor(other), pcorr)
	if code != 200 || code2 != 200 {
		t.Fatalf("%d, %d", code, code2)
	}
	spent := func(l []payloadEntry) any {
		for _, p := range l {
			if p.EventType == "GRANT_SPENT" {
				return p.Payload["attempt"]
			}
		}
		return nil
	}
	if spent(mine) != json.Number("1") || spent(theirs) != json.Number("2") {
		t.Errorf("tenant %v saw attempt %v, tenant %v saw %v", tenant, spent(mine), other, spent(theirs))
	}
	if code, l := get(auditor(tenant), "corr_onlyother1"); code != http.StatusNotFound || l != nil {
		t.Errorf("another tenant's correlation: %d with %d payloads, want the unknown-correlation answer", code, len(l))
	}
	rec1, _ := serve(t, newHandler(w, auditor(tenant), &sink{}), "corr_onlyother1")
	rec2, _ := serve(t, newHandler(w, auditor(tenant), &sink{}), "corr_nothing99")
	if rec1.Code != rec2.Code || rec1.Header().Get("Content-Type") != rec2.Header().Get("Content-Type") {
		t.Errorf("another tenant's correlation is told apart from an absent one: %d and %d", rec1.Code, rec2.Code)
	}
}

// SR condition 2 on A1110: nothing is served when the RECORD_ACCESSED write fails. The sink that fails: 503 DEPENDENCY_UNAVAILABLE in the standard envelope, no member of the view.
func TestAFailingAccessSinkServesNothing(t *testing.T) {
	w := newWorld(t)
	w.append(t, tenant, pcorr, payloadStory()...)
	s := &sink{err: errors.New("the log is full")}
	rec, out := serve(t, newHandler(w, auditor(tenant), s), pcorr)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("%d %s, want 503", rec.Code, rec.Body.String())
	}
	if code, retry := errorCode(t, out); code != "DEPENDENCY_UNAVAILABLE" || !retry {
		t.Errorf("code %s retryable %v", code, retry)
	}
	for _, member := range []string{"events", "sections", "timeline", "payloads", "chain", "tenant_id", "correlation_id"} {
		if _, ok := out[member]; ok {
			t.Errorf("the answer carries %q", member)
		}
	}
	if strings.Contains(rec.Body.String(), pidem) || strings.Contains(rec.Body.String(), "log is full") {
		t.Errorf("the answer carries Record content or the sink's error: %s", rec.Body.String())
	}
	if len(s.got) != 1 {
		t.Errorf("%d access writes, want one", len(s.got))
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

// The sink the running core uses is the slog access log, and a logger can fail too: a handler whose write fails, and a logger whose level drops the line, both mean the line was not written,
// so nothing is served (a read nobody can see in the log is not a read the log can show).
func TestTheLogSinkFailsWhenTheLineIsNotWritten(t *testing.T) {
	w := newWorld(t)
	w.append(t, tenant, pcorr, payloadStory()...)
	var quiet bytes.Buffer
	for name, log := range map[string]*slog.Logger{
		"a handler whose write fails": slog.New(slog.NewJSONHandler(failWriter{}, nil)),
		"a logger above the line":     slog.New(slog.NewJSONHandler(&quiet, &slog.HandlerOptions{Level: slog.LevelError})),
	} {
		t.Run(name, func(t *testing.T) {
			h := &reconstruct.Handler{DBs: w.dbs(), Auth: fixedAuth{auditor(tenant)}, IDs: ids.New(clock.NewManual(time.Unix(0, 0)), zeros{}), Log: log}
			rec, out := serve(t, h, pcorr)
			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("%d %s, want 503", rec.Code, rec.Body.String())
			}
			if code, _ := errorCode(t, out); code != "DEPENDENCY_UNAVAILABLE" {
				t.Errorf("code %s", code)
			}
			if _, ok := out["payloads"]; ok || out["events"] != nil {
				t.Errorf("the answer carries members of the view")
			}
		})
	}
	if quiet.Len() != 0 {
		t.Errorf("a line was written below the level: %s", quiet.String())
	}
}

// REQ-AUD-003: one RECORD_ACCESSED line per request that reaches the handler, written once, with the same keys as before (the G1 stack counts them against the runner's request log), and no
// payload value in it or in anything else the handler logs.
func TestOneAccessLinePerReadAndItCarriesNoPayloadValue(t *testing.T) {
	w := newWorld(t)
	w.append(t, tenant, pcorr, payloadStory()...)
	for _, c := range []struct {
		name    string
		caller  Caller
		corr    string
		outcome string
	}{
		{"a read that is served with payloads", auditor(tenant), pcorr, "SERVED"},
		{"a read that is served without payloads", Caller{TenantID: tenant, Principal: "regulator:usr_synth_1", Roles: []string{"audit"}}, pcorr, "SERVED"},
		{"an unknown correlation", auditor(tenant), "corr_nothing99", "NOT_FOUND_OR_NOT_AUTHORIZED"},
		{"another tenant's correlation", auditor(other), pcorr, "NOT_FOUND_OR_NOT_AUTHORIZED"},
		{"a refused principal", Caller{TenantID: tenant, Principal: "operator:usr_synth_3", Roles: []string{"ops"}}, pcorr, "NOT_FOUND_OR_NOT_AUTHORIZED"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var log bytes.Buffer
			h := &reconstruct.Handler{DBs: w.dbs(), Auth: fixedAuth{c.caller}, IDs: ids.New(clock.NewManual(time.Unix(0, 0)), zeros{}), Log: slog.New(slog.NewJSONHandler(&log, nil))}
			serve(t, h, c.corr)
			if n := strings.Count(log.String(), "RECORD_ACCESSED"); n != 1 {
				t.Fatalf("%d RECORD_ACCESSED lines, want 1: %s", n, log.String())
			}
			var line map[string]any
			for _, l := range strings.Split(strings.TrimSpace(log.String()), "\n") {
				var m map[string]any
				if json.Unmarshal([]byte(l), &m) == nil && m["msg"] == "RECORD_ACCESSED" {
					line = m
				}
			}
			keys := map[string]bool{}
			for k := range line {
				keys[k] = true
			}
			want := map[string]bool{"time": true, "level": true, "msg": true, "tenant_id": true, "principal": true, "role": true, "correlation_id": true, "outcome": true}
			if !reflect.DeepEqual(keys, want) || line["outcome"] != c.outcome {
				t.Errorf("the line is %v; want the keys %v and the outcome %s", line, want, c.outcome)
			}
			for _, v := range []string{pidem, pdigest, ptarget, "rcp_synth0001", "ver_synth0001", psecret1, "PREDICATE"} {
				if strings.Contains(log.String(), v) {
					t.Errorf("the log carries the payload value %q: %s", v, log.String())
				}
			}
		})
	}
}

// A1110: the hash of the payload is checked against the stored payload before anything is served. A payload edited after it was hashed breaks the chain at that event, so the answer is 409
// RECORD_INTEGRITY_FAILURE with no member of the view, and Build returns the typed error.
func TestAPayloadThatDoesNotMatchItsHashServesNothing(t *testing.T) {
	w := newWorld(t)
	w.append(t, tenant, pcorr, payloadStory()...)
	tamper(t, w, `UPDATE record_event SET payload = jsonb_set(payload, '{attempt}', '9') WHERE event_type = 'GRANT_SPENT'`)
	rec, out := serve(t, newHandler(w, auditor(tenant), &sink{}), pcorr)
	if code, retry := errorCode(t, out); rec.Code != http.StatusConflict || code != "RECORD_INTEGRITY_FAILURE" || retry {
		t.Fatalf("%d %s retryable %v, want 409 RECORD_INTEGRITY_FAILURE", rec.Code, code, retry)
	}
	for _, member := range []string{"payloads", "events", "sections"} {
		if _, ok := out[member]; ok {
			t.Errorf("the answer carries %q", member)
		}
	}
	if _, err := reconstruct.BuildWith(ctx(t), w.readers[tenant], tenant, pcorr, reconstruct.Options{Payloads: true}); !errors.Is(err, reconstruct.ErrIntegrity) {
		t.Errorf("BuildWith: %v, want ErrIntegrity", err)
	}
}

// Without an access sink there is nothing to withhold the payloads on, so none is served (the view keeps its body, byte for byte); Build never serves payloads.
func TestWithNoAccessSinkThereAreNoPayloadsAndBuildNeverServesThem(t *testing.T) {
	w := newWorld(t)
	w.append(t, tenant, pcorr, payloadStory()...)
	rec, out := serve(t, &reconstruct.Handler{DBs: w.dbs(), Auth: fixedAuth{auditor(tenant)}, IDs: ids.New(clock.NewManual(time.Unix(0, 0)), zeros{})}, pcorr)
	if _, has := out["payloads"]; rec.Code != 200 || has {
		t.Fatalf("%d, payloads present %v", rec.Code, has)
	}
	plain, err := build(t, w, tenant, pcorr)
	if err != nil || !bytes.Equal(rec.Body.Bytes(), plain) {
		t.Errorf("the body differs from Build's: %v", err)
	}
	res, err := reconstruct.BuildWith(ctx(t), w.readers[tenant], tenant, pcorr, reconstruct.Options{})
	if err != nil || !bytes.Equal(res.Body, plain) || res.Dropped != 0 || res.Omitted != 0 {
		t.Errorf("BuildWith without payloads: %v %+v", err, res)
	}
}

// A1110: a stored member of the wrong shape is dropped, counted in the log without its value, and never served masked. Here a reference with sixteen digits is stored on purpose (the append
// guard would refuse it, so it is written unguarded); the dispatch cannot be served under its contract and is omitted, and the answer still carries the other payloads.
func TestADroppedMemberIsCountedInTheLogWithoutItsValue(t *testing.T) {
	w := newWorld(t)
	story := payloadStory()
	story[2].payload["target_ref"] = "test.transaction:0123456789012345"
	story[2].unguarded = true
	testpg.AllowUnguardedRecord(t, w.dsn)
	w.append(t, tenant, pcorr, story...)
	var log bytes.Buffer
	h := &reconstruct.Handler{DBs: w.dbs(), Auth: fixedAuth{auditor(tenant)}, IDs: ids.New(clock.NewManual(time.Unix(0, 0)), zeros{}), Log: slog.New(slog.NewJSONHandler(&log, nil))}
	rec, out := serve(t, h, pcorr)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	for _, p := range payloadsOf(t, out) {
		if p.EventType == "DISPATCH_ATTEMPTED" {
			t.Errorf("the dispatch was served though its target reference holds sixteen digits: %v", p.Payload)
		}
	}
	if got := len(payloadsOf(t, out)); got != len(servedPayloads())-1 {
		t.Errorf("%d payloads, want the other %d", got, len(servedPayloads())-1)
	}
	for _, digits := range []string{"0123456789012345", "89012345"} {
		if strings.Contains(rec.Body.String(), digits) {
			t.Errorf("the body carries %q", digits)
		}
		if strings.Contains(log.String(), digits) {
			t.Errorf("the log carries %q", digits)
		}
	}
	var drop map[string]any
	for _, l := range strings.Split(strings.TrimSpace(log.String()), "\n") {
		var m map[string]any
		if decodeNumbers([]byte(l), &m) == nil && m["msg"] == "RECONSTRUCTION_PAYLOAD_DROPPED" {
			drop = m
		}
	}
	if drop == nil || drop["dropped_members"] != json.Number("1") || drop["omitted_payloads"] != json.Number("1") || drop["correlation_id"] != pcorr || drop["tenant_id"] != tenant {
		t.Fatalf("the drop line is %v in %s", drop, log.String())
	}
	if n := strings.Count(log.String(), "RECORD_ACCESSED"); n != 1 {
		t.Errorf("%d access lines: %s", n, log.String())
	}
}
