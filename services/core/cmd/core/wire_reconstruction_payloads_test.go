package main

// REC-19 (A1110, A1114; REQ-AUD-003, REQ-AUD-004, REQ-SEC-003; INV-12): the reconstruction route as the process builds it serves the contract-defined payloads of the events to the audit
// session only, as a reconstruction.v4 body of the SESSION's tenant; each served read writes one RECORD_ACCESSED line first and nothing is served when the line cannot be written. The Record
// is written by the real appender under each tenant's own logins and read back by its record_read login on a real PostgreSQL. SYNTHETIC data only (AGENT-25).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/edgetest"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	payCorr  = "corr_payload01"
	payGrant = "grt_synth0001"
	payIdem  = "idk_v1_cdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcd"
	payNonce = "n_deadbeef0123"
)

// payloadStory appends four events of tenant ten_aa: the spend of a grant (with its single-use nonce), the dispatch (with its logical action) and the receipt (with a signature), each
// stored with members that the contract does not serve.
func (w *reconWorld) payloadStory(t *testing.T) {
	t.Helper()
	for _, e := range []struct {
		by, group, typ, ref string
		payload             map[string]any
	}{
		{"core-trust", "trust_rw", "GRANT_ISSUED", payGrant, map[string]any{"grant_id": payGrant, "capability_id": "test.cap.create_case", "expires_at": "2026-11-02T10:00:00Z"}},
		{"core-execution", "execution_rw", "GRANT_SPENT", payGrant, map[string]any{"grant_id": payGrant, "attempt": 1, "idempotency_key": payIdem, "nonce": payNonce}},
		{"core-execution", "execution_rw", "DISPATCH_ATTEMPTED", payGrant, map[string]any{"attempt": 1, "capability": "test.cap.create_case", "idempotency_key": payIdem,
			"params_hash": "sha256:abababababababababababababababababababababababababababababababab", "target_ref": "test.transaction:TX0001", "logical_action": "test.cap.create_case"}},
		{"core-execution", "execution_rw", "RECEIPT", payGrant, map[string]any{"receipt_id": "rcp_synth0001", "grant_id": payGrant, "attempt": 1, "idempotency_key": payIdem,
			"execution_state": "OUTCOME_UNKNOWN", "transport_result": "TIMEOUT", "receipt_signature": "sigval"}},
	} {
		key := "ten_aa/" + e.group
		if w.writers[key] == nil {
			w.writers[key] = testpg.TenantLogin(t, w.admin, w.admin.Config().ConnString(), e.group, "ten_aa")
		}
		w.clk.Advance(time.Second)
		tx, err := w.writers[key].Begin(deadline(t))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.app.Append(deadline(t), tx, chain.Event{TenantID: "ten_aa", CorrelationID: payCorr, WrittenBy: e.by, Actor: e.by, EventType: e.typ, ObjectRef: e.ref, Payload: e.payload}); err != nil {
			_ = tx.Rollback(deadline(t))
			t.Fatalf("append %s: %v", e.typ, err)
		}
		if err := tx.Commit(deadline(t)); err != nil {
			t.Fatal(err)
		}
	}
}

func decodeV4(t *testing.T, raw []byte) contracts.ReconstructionV4 {
	t.Helper()
	var got contracts.ReconstructionV4
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&got); err != nil {
		t.Fatalf("the served body is not a reconstruction.v4 body: %v: %s", err, raw)
	}
	return got
}

// A1110: the audit session reads the payloads of the spend, the dispatch and the receipt, as a reconstruction.v4 body of its own tenant, with the members the contract lists and none it does not;
// the same read as the other tenant's audit session names none of them; and the read writes one RECORD_ACCESSED line with the same keys as ever.
func TestTheAuditSessionIsServedThePayloadsOfItsOwnTenantAsReconstructionV4(t *testing.T) {
	w := newReconWorld(t)
	w.payloadStory(t)
	iss := edgetest.NewIssuer(t)
	var logBuf bytes.Buffer
	h := w.prodLogged(t, iss, slog.New(slog.NewJSONHandler(&logBuf, nil)))
	rec := recon(h, bearerAs(iss, session.RoleAudit, "ten_aa", "prn_9"), payCorr, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	got := decodeV4(t, rec.Body.Bytes())
	if got.Payloads == nil || string(got.TenantId) != "ten_aa" || len(got.Events) != 4 || len(*got.Payloads) != 3 {
		t.Fatalf("tenant %s, %d events, payloads %v: %s", got.TenantId, len(got.Events), got.Payloads, rec.Body.String())
	}
	var served struct {
		Payloads []struct {
			EventType string         `json:"event_type"`
			Payload   map[string]any `json:"payload"`
		} `json:"payloads"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &served); err != nil {
		t.Fatal(err)
	}
	wantTypes := []string{"GRANT_SPENT", "DISPATCH_ATTEMPTED", "RECEIPT"}
	for i, p := range served.Payloads {
		if p.EventType != wantTypes[i] {
			t.Errorf("payload %d is of %s, want %s (chain order)", i, p.EventType, wantTypes[i])
		}
		if p.Payload["idempotency_key"] != payIdem || p.Payload["attempt"] != float64(1) {
			t.Errorf("%s: payload %v", p.EventType, p.Payload)
		}
	}
	for _, never := range []string{payNonce, "logical_action", "sigval", "transport_result", "receipt_signature", "nonce"} {
		if strings.Contains(rec.Body.String(), never) {
			t.Errorf("the body carries %q, which the contract does not define as a served member", never)
		}
	}
	lines := accessLines(t, &logBuf)
	if len(lines) != 1 || lines[0]["outcome"] != "SERVED" || lines[0]["principal"] != "auditor:prn_9" || lines[0]["tenant_id"] != "ten_aa" || lines[0]["correlation_id"] != payCorr {
		t.Errorf("access lines %v", lines)
	}
	if strings.Contains(logBuf.String(), payIdem) {
		t.Errorf("the log carries a payload value: %s", logBuf.String())
	}
	other := recon(h, bearerAs(iss, session.RoleAudit, "ten_bb", "prn_9"), payCorr, nil)
	if code, _ := errBody(t, other); other.Code != http.StatusNotFound || code != "NOT_FOUND_OR_NOT_AUTHORIZED" || strings.Contains(other.Body.String(), payIdem) {
		t.Errorf("another tenant's session: %d %s", other.Code, other.Body.String())
	}
}

// A110: the ops role has no path to the reconstruction, with or without payloads: the same not-found, no line written, nothing of the Record.
func TestTheOpsSessionIsRefusedAndNeverServedAPayload(t *testing.T) {
	w := newReconWorld(t)
	w.payloadStory(t)
	iss := edgetest.NewIssuer(t)
	var logBuf bytes.Buffer
	h := w.prodLogged(t, iss, slog.New(slog.NewJSONHandler(&logBuf, nil)))
	rec := recon(h, bearerAs(iss, session.RoleOps, "ten_aa", "prn_3"), payCorr, nil)
	if code, _ := errBody(t, rec); rec.Code != http.StatusNotFound || code != "NOT_FOUND_OR_NOT_AUTHORIZED" || strings.Contains(rec.Body.String(), payIdem) || strings.Contains(rec.Body.String(), "payloads") {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
	if n := len(accessLines(t, &logBuf)); n != 0 {
		t.Errorf("%d access lines for a request the role gate refused", n)
	}
}

// failingHandler is a log handler whose write fails: the process logger whose output cannot be written.
type failingHandler struct{ slog.Handler }

func (failingHandler) Handle(context.Context, slog.Record) error {
	return errors.New("the log cannot be written")
}

func (f failingHandler) WithAttrs(a []slog.Attr) slog.Handler {
	return failingHandler{f.Handler.WithAttrs(a)}
}

func (f failingHandler) WithGroup(name string) slog.Handler {
	return failingHandler{f.Handler.WithGroup(name)}
}

// SR condition 2 on A1110: when the RECORD_ACCESSED line cannot be written, the production route serves nothing: 503 DEPENDENCY_UNAVAILABLE in the standard envelope, no member of the view.
func TestWhenTheAccessLineCannotBeWrittenTheRouteServesNothing(t *testing.T) {
	w := newReconWorld(t)
	w.payloadStory(t)
	iss := edgetest.NewIssuer(t)
	h := w.prodLogged(t, iss, slog.New(failingHandler{slog.NewJSONHandler(&bytes.Buffer{}, nil)}))
	rec := recon(h, bearerAs(iss, session.RoleAudit, "ten_aa", "prn_9"), payCorr, nil)
	var env struct {
		Error struct {
			Code      string `json:"code"`
			Retryable bool   `json:"retryable"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	if rec.Code != http.StatusServiceUnavailable || env.Error.Code != "DEPENDENCY_UNAVAILABLE" || !env.Error.Retryable {
		t.Fatalf("%d %s, want 503 DEPENDENCY_UNAVAILABLE retryable", rec.Code, rec.Body.String())
	}
	for _, member := range []string{`"payloads"`, `"events"`, `"sections"`, `"timeline"`, `"chain"`, payIdem} {
		if strings.Contains(rec.Body.String(), member) {
			t.Errorf("the answer carries %s: %s", member, rec.Body.String())
		}
	}
}
