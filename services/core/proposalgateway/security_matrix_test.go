package proposalgateway

// BEN-39 P7b, the A1510 matrix row by row (A1510 items 2 and 5; A1515 item 1: every agent route is signed, status reads included; A1497 item 1 as A1510
// narrows it; A1518; A1683; record-event.v6 SecurityKind; REQ-SEC-001, REQ-SEC-003, REQ-AUD-001; INV-12, AGENT-13; SYNTHETIC data throughout, AGENT-25).
// A1510 item 2: "a SECURITY_EVENT is written after a valid agent session, rate-limited per agent; nothing per request before authentication". Each row below
// is one refusal of an agent route: its trigger, the kind it records (or none), and, for a recorded one, the event the Record is given: the kind, the version
// that kind is written at, the actor (the represented principal), the tenant, the correlation of the request and the agent as the object, and none of the
// request's data (the token, the signature, the key id, the nonce, the body, the params or the stated reasoning). The Record-backed rows are in
// journal_security_db_test.go.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// status reads one proposal's status through the gateway on the test's correlation.
func (w *world) status(in Inbound, id string) (contracts.ProposalReplyV1, *Refusal) {
	return w.g.Status(context.Background(), in, id, "corr_SYNTH01")
}

// leaksNothing requires the Record event of e to hold only the contract's members for its kind, version, actor, tenant, correlation and agent, and none of the
// request's data (AGENT-13).
func (w *world) leaksNothing(t *testing.T, in Inbound, e SecurityEvent) {
	t.Helper()
	ev, err := securityEvent(e)
	if err != nil {
		t.Fatalf("the event %+v is not one the contract holds: %v", e, err)
	}
	version, _ := contracts.EventMinor("SECURITY_EVENT")
	actorKind := chain.StoredKind(w.agent.PrincipalType)
	if e.Kind == "DELEGATION_INVALID" || e.Kind == "CREDENTIAL_REVOKED" || e.Kind == "PROPOSAL_REPLAYED" {
		version, actorKind = chain.SchemaVersionV6, w.agent.PrincipalType
	}
	if ev.EventType != "SECURITY_EVENT" || ev.Kind != e.Kind || ev.SchemaVersion != version || ev.Actor != actorKind+":usr_SYNTH01" || ev.TenantID != tTenant ||
		ev.CorrelationID != "corr_SYNTH01" || ev.ObjectRef != "agt_SYNTH01" || ev.WrittenBy != "core-edge" || ev.Reason != "" {
		t.Fatalf("the Record event %+v; want kind %s at %s, actor %s:usr_SYNTH01, tenant %s, correlation corr_SYNTH01, object agt_SYNTH01", ev, e.Kind, version, actorKind, tTenant)
	}
	raw, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	params, err := proposalsig.ParseHeader(in.Header.Values(proposalsig.Header))
	secrets := []string{w.token, "IT-7", "REVIEW", "SYNTHETIC reasoning", "0b1c2d3e", "agk_SYNTH", "dlg_SYNTH", "bm9uY2Utc3ludGgtMDE", "usr_SYNTH09", "ten_SYNTH02"}
	if err == nil {
		secrets = append(secrets, string(params.Signature))
	}
	if sig := in.Header.Get(proposalsig.Header); sig != "" {
		secrets = append(secrets, sig)
	}
	for _, s := range secrets {
		if s != "" && strings.Contains(string(raw), s) {
			t.Fatalf("the Record event carries request data %q: %s", s, raw)
		}
	}
	// A1518 + AGENTS §3b, BO2 merge decision; replaces P7b-3's {}: the payload is exactly the agent's id, the internal code and the signature's hash (absent
	// when the signature header could not be read).
	want := map[string]any{"agent_id": "agt_SYNTH01", "reason_code": e.Code}
	if e.SignatureSHA256 != "" {
		want["signature_sha256"] = e.SignatureSHA256
	}
	if p, ok := ev.Payload.(map[string]any); !ok || len(p) != len(want) || p["agent_id"] != want["agent_id"] || p["reason_code"] != want["reason_code"] ||
		p["signature_sha256"] != want["signature_sha256"] {
		t.Fatalf("the payload %#v; want exactly %#v", ev.Payload, want)
	}
}

type matrixRow struct {
	route string // RoutePropose or RouteStatus
	mk    func(w *world) Inbound
	kind  string // "" records nothing
	code  string // the internal code the event records (P6's payload; A1518 + AGENTS §3b, BO2 merge decision)
}

func signedStatus(w *world, body []byte) Inbound {
	return w.signed(w.key, "agk_SYNTH01", http.MethodGet, tPath+"/prp_MINE01", body)
}

func withIdentity(field, value string) []byte {
	return []byte(strings.Replace(tBody, `"params"`, `"`+field+`":"`+value+`","params"`, 1))
}

// The rows after a valid agent session. Every credential fault reads the same to the agent (SESSION_INVALID), whatever its kind.
var a1510Rows = map[string]matrixRow{
	"POST: no signature header": {RoutePropose, func(w *world) Inbound { in := w.good(); in.Header.Del(proposalsig.SignatureHeader); return in }, "SIGNATURE_INVALID", "SESSION_INVALID"},
	"POST: a signature that does not verify": {RoutePropose, func(w *world) Inbound {
		in := w.good()
		in.Body = []byte(strings.Replace(tBody, "IT-7", "IT-8", 1))
		return in
	}, "SIGNATURE_INVALID", "SESSION_INVALID"},
	"POST: the key of another agent": {RoutePropose, func(w *world) Inbound { return w.signed(w.other, "agk_SYNTH02", http.MethodPost, tPath, []byte(tBody)) }, "SIGNATURE_INVALID", "SESSION_INVALID"},
	"POST: a key absent from the list": {RoutePropose, func(w *world) Inbound {
		w.list(func(keys, dlgs []map[string]any) { keys[0]["kid"] = "agk_SYNTH09"; dlgs[0]["kid"] = "agk_SYNTH09" })
		return w.good()
	}, "CREDENTIAL_REVOKED", "SESSION_INVALID"},
	"POST: an INVALID list": {RoutePropose, func(w *world) Inbound { w.write("not a list"); return w.good() }, "CREDENTIAL_REVOKED", "SESSION_INVALID"},
	"POST: a revoked delegation, signed": {RoutePropose, func(w *world) Inbound {
		w.list(func(_, dlgs []map[string]any) { dlgs[0]["delegation_id"] = "dlg_SYNTH09" })
		return w.good()
	}, "DELEGATION_INVALID", "SESSION_INVALID"},
	// A1683: a request the agent's key did not sign is SIGNATURE_INVALID whatever else is wrong with it, so a stolen token alone never records a kind of the
	// signed class (DELEGATION_INVALID and after) against the agent.
	"POST: a revoked delegation, not signed by the agent's key": {RoutePropose, func(w *world) Inbound {
		w.list(func(_, dlgs []map[string]any) { dlgs[0]["delegation_id"] = "dlg_SYNTH09" })
		return w.signed(w.other, "agk_SYNTH01", http.MethodPost, tPath, []byte(tBody))
	}, "SIGNATURE_INVALID", "SESSION_INVALID"},
	"POST: an expired delegation, no signature header": {RoutePropose, func(w *world) Inbound {
		w.list(func(_, dlgs []map[string]any) { dlgs[0]["expires_at"] = "2026-06-01T12:00:00Z" })
		in := w.good()
		in.Header.Del(proposalsig.SignatureHeader)
		return in
	}, "SIGNATURE_INVALID", "SESSION_INVALID"},
	"GET: a delegation of another principal, not signed by the agent's key": {RouteStatus, func(w *world) Inbound {
		w.list(func(_, dlgs []map[string]any) { dlgs[0]["principal_id"] = "usr_SYNTH09" })
		return w.signed(w.other, "agk_SYNTH01", http.MethodGet, tPath+"/prp_MINE01", nil)
	}, "SIGNATURE_INVALID", "SESSION_INVALID"},
	"POST: a capability outside the delegation": {RoutePropose, func(w *world) Inbound {
		return w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, []byte(strings.Replace(tBody, "work.cap.move_item", "work.cap.close_item", 1)))
	}, "DELEGATION_INVALID", "OUT_OF_SCOPE"},
	"POST: a body naming an identity": {RoutePropose, func(w *world) Inbound {
		return w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, withIdentity("principal_id", "usr_SYNTH09"))
	}, "PRINCIPAL_OVERRIDE_ATTEMPT", "SCHEMA_INVALID"},
	"POST: data after a body naming an identity": {RoutePropose, func(w *world) Inbound {
		return w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, append(withIdentity("tenant_id", "ten_SYNTH02"), []byte(`{}`)...))
	}, "PRINCIPAL_OVERRIDE_ATTEMPT", "SCHEMA_INVALID"},
	"POST: a request id used for another body":      {RoutePropose, func(w *world) Inbound { w.j.err = ErrConflict; return w.good() }, "REQUEST_ID_REUSED", "IDEMPOTENCY_CONFLICT"},
	"POST: a recorded signature on another request": {RoutePropose, func(w *world) Inbound { w.j.err = ErrReplayed; return w.good() }, "PROPOSAL_REPLAYED", "REQUEST_ID_REUSED"},
	"POST: another body fault":                      {RoutePropose, func(w *world) Inbound { return w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, []byte(`{}`)) }, "", ""},
	"POST: in flight":                               {RoutePropose, func(w *world) Inbound { w.j.err = ErrInFlight; return w.good() }, "IDEMPOTENCY_COLLISION", "PROPOSAL_IN_FLIGHT"},
	"POST: over the agent's rate":                   {RoutePropose, func(w *world) Inbound { w.j.err = ErrRateLimited; return w.good() }, "", ""},
	// A1725: the agent's rate is asked first, before settle; at the limit nothing is appended, whatever else is wrong with the request (A1510 allows not writing).
	"POST: the agent's rate asked first, a body fault": {RoutePropose, func(w *world) Inbound {
		w.j.rate = func() error { return ErrRateLimited }
		return w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, withIdentity("principal_id", "usr_SYNTH09"))
	}, "", ""},
	"POST: the agent's rate asked first, another agent's key": {RoutePropose, func(w *world) Inbound {
		w.j.rate = func() error { return ErrRateLimited }
		return w.signed(w.other, "agk_SYNTH02", http.MethodPost, tPath, []byte(tBody))
	}, "", ""},
	"GET: the agent's rate asked first": {RouteStatus, func(w *world) Inbound { w.j.rate = func() error { return ErrRateLimited }; return signedStatus(w, nil) }, "", ""},
	"POST: the denial throttle":         {RoutePropose, func(w *world) Inbound { w.j.err = ErrThrottled; return w.good() }, "", ""},
	"POST: no limits":                   {RoutePropose, func(w *world) Inbound { w.j.err = ErrLimitsNotSet; return w.good() }, "", ""},
	"POST: a Record failure": {RoutePropose, func(w *world) Inbound {
		w.j.err = errors.New("SYNTHETIC: the Record is unavailable")
		return w.good()
	}, "", ""},
	"GET: no signature header": {RouteStatus, func(w *world) Inbound { in := signedStatus(w, nil); in.Header.Del(proposalsig.Header); return in }, "SIGNATURE_INVALID", "SESSION_INVALID"},
	"GET: the key of another agent": {RouteStatus, func(w *world) Inbound {
		return w.signed(w.other, "agk_SYNTH02", http.MethodGet, tPath+"/prp_MINE01", nil)
	}, "SIGNATURE_INVALID", "SESSION_INVALID"},
	"GET: a key absent from the list": {RouteStatus, func(w *world) Inbound {
		w.list(func(keys, dlgs []map[string]any) { keys[0]["kid"] = "agk_SYNTH09"; dlgs[0]["kid"] = "agk_SYNTH09" })
		return signedStatus(w, nil)
	}, "CREDENTIAL_REVOKED", "SESSION_INVALID"},
	"GET: a revoked delegation, signed": {RouteStatus, func(w *world) Inbound {
		w.list(func(_, dlgs []map[string]any) { dlgs[0]["delegation_id"] = "dlg_SYNTH09" })
		return signedStatus(w, nil)
	}, "DELEGATION_INVALID", "SESSION_INVALID"},
	"GET: a body naming an identity": {RouteStatus, func(w *world) Inbound { return signedStatus(w, []byte(`{"principal_id":"usr_SYNTH09"}`)) }, "PRINCIPAL_OVERRIDE_ATTEMPT", "INPUT_INVALID"},
	"GET: another body":              {RouteStatus, func(w *world) Inbound { return signedStatus(w, []byte(`{}`)) }, "", ""},
	// P6 (A1679, case 31; A1490 (h)): an unknown handle is recorded as CROSS_SCOPE_ATTEMPT, in the signed class (AGENTS §3b, BO2 merge decision 3).
	"GET: a proposal not found": {RouteStatus, func(w *world) Inbound { return signedStatus(w, nil) }, "CROSS_SCOPE_ATTEMPT", "NOT_FOUND_OR_NOT_AUTHORIZED"},
}

func TestEveryA1510RowRecordsItsKindVersionActorTenantAndCorrelationAndNoRequestData(t *testing.T) {
	for name, row := range a1510Rows {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, true)
			in := row.mk(w)
			var r *Refusal
			if row.route == RoutePropose {
				_, r = w.propose(in)
			} else {
				_, r = w.status(in, "prp_MINE01")
			}
			if r == nil {
				t.Fatal("the request was not refused")
			}
			if row.kind == "" {
				w.noEvent(t)
				return
			}
			w.oneEvent(t, in, row.kind, row.code)
			w.leaksNothing(t, in, w.audit.got[0])
			if len(w.j.got) > 0 && row.kind != "REQUEST_ID_REUSED" && row.kind != "PROPOSAL_REPLAYED" && row.kind != kindInFlight { // the Journal's own refusals
				t.Fatal("a refusal before the receipt reached the Record-first receipt")
			}
		})
	}
	// Mode 2 off: no route is open, on either route, and nothing is recorded.
	w := newWorld(t, false)
	if _, r := w.status(signedStatus(w, nil), "prp_MINE01"); r == nil || r.Code != "MODE_NOT_ENABLED" {
		t.Fatalf("mode off: %+v", r)
	}
	w.noEvent(t)
}

// The status route through the edge: a refusal after the session is audited on the correlation the edge minted (A1510 item 2, A1515 item 1); one before the
// session (no token, a token that does not verify, two Authorization headers, a scheme that is not Bearer) writes nothing (A1510: nothing per request before
// authentication).
func TestTheStatusRouteAuditsAfterTheSessionOnTheEdgesCorrelation(t *testing.T) {
	s := serve(t, 4096)
	for name, auth := range map[string][]string{"no token": nil, "two headers": {"Bearer a.b.c", "Bearer a.b.c"}, "not a token": {"Bearer not-a-token"}, "not bearer": {"Basic eA=="}} {
		req, err := http.NewRequest(http.MethodGet, s.srv.URL+tPath+"/prp_MINE01", nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range auth {
			req.Header.Add("Authorization", a)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s: %d", name, resp.StatusCode)
		}
	}
	if len(s.audit.got) != 0 {
		t.Fatalf("a status read refused before the session wrote %d SECURITY_EVENTs", len(s.audit.got))
	}
	s.list(func(_, dlgs []map[string]any) { dlgs[0]["delegation_id"] = "dlg_SYNTH09" })
	resp, out := s.send(t, http.MethodGet, tPath+"/prp_MINE01", nil, tPath+"/prp_MINE01")
	if resp.StatusCode != http.StatusUnauthorized || strings.Contains(string(out), "DELEGATION_INVALID") {
		t.Fatalf("%d %s", resp.StatusCode, out)
	}
	if len(s.audit.got) != 1 || s.audit.got[0].Kind != "DELEGATION_INVALID" || s.audit.got[0].CorrelationID == "" ||
		s.audit.got[0].CorrelationID != resp.Header.Get(session.CorrelationHeader) || s.audit.got[0].TenantID != tTenant || s.audit.got[0].AgentID != "agt_SYNTH01" {
		t.Fatalf("the SECURITY_EVENTs %+v; want one DELEGATION_INVALID of the session's agent on the edge's correlation", s.audit.got)
	}
}
