package proposalgateway

// BEN-39 P7b (A1510 items 2 and 5; A1497 item 1 as A1510 narrows it; A1518; record-event.v6 SecurityKind; REQ-SEC-001, REQ-SEC-003, REQ-AUD-001; INV-12,
// INV-21, AGENT-13, AGENT-16; SYNTHETIC data throughout, AGENT-25): a refusal of POST /v1/proposals after the agent session is valid writes one SECURITY_EVENT of the
// contract's kind for that refusal; a refusal no kind covers writes none. The event never changes the reply, and a failed or suppressed event never turns a
// refusal into an acceptance. The kind, the version and the actor are decided here without a database; the Record-backed count is in journal_security_db_test.go.

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/agentkeys"
	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	platformids "github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// audit is the SECURITY_EVENT writer as the test sees it: what the gateway gave the Journal's Security, and what it answers first (the Journal is the one
// writer since the BO2 merge of P6 and P7b; gateway_test.go's journal forwards to it).
type audit struct {
	mu  sync.Mutex
	got []SecurityEvent
	err error
}

func (a *audit) Refused(_ context.Context, e SecurityEvent) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.got = append(a.got, e)
	return a.err
}

// oneEvent requires exactly one SECURITY_EVENT of kind for the world's agent session, on the request's correlation, at the gateway's time, with the internal
// code and the hash of in's signature ("" when its header cannot be read). A1518 + AGENTS §3b, BO2 merge decision; replaces P7b-3's {}: the event carries P6's
// code and signature hash, compared exactly.
func (w *world) oneEvent(t *testing.T, in Inbound, kind, code string) {
	t.Helper()
	if len(w.audit.got) != 1 {
		t.Fatalf("%d SECURITY_EVENTs; want one of kind %s", len(w.audit.got), kind)
	}
	e := w.audit.got[0]
	sig := ""
	if kind != kindInFlight { // PROPOSAL_IN_FLIGHT's event names no signature (P6, A1679), so its identical request is never answered from the Record
		if _, raw, err := proposalsig.Peek(in.Header); err == nil { // a proposal's RFC 9421 profile signature (release 2, A2068)
			sig = sigHash(raw)
		} else if p, err := proposalsig.ParseHeader(in.Header.Values(proposalsig.Header)); err == nil { // a status read's legacy header
			sig = sigHash(p.Signature)
		}
	}
	want := SecurityEvent{TenantID: tTenant, CorrelationID: "corr_SYNTH01", PrincipalKind: w.agent.PrincipalType, PrincipalID: "usr_SYNTH01", AgentID: "agt_SYNTH01",
		Kind: kind, At: w.clk.Now().UTC(), SignatureSHA256: sig, Code: code}
	if e != want {
		t.Fatalf("the SECURITY_EVENT %+v; want %+v", e, want)
	}
}

func (w *world) noEvent(t *testing.T) {
	t.Helper()
	if len(w.audit.got) != 0 {
		t.Fatalf("SECURITY_EVENTs %+v; want none", w.audit.got)
	}
}

// Every credential fault after a valid agent session reads the same to the agent (D13 point 5, D15) and is recorded by the kind record-event.v6 gives it:
// a key absent from the VALID list or an INVALID list is CREDENTIAL_REVOKED; a delegation absent, expired, bound to another key or naming another principal is
// DELEGATION_INVALID; a missing, malformed, stale or mis-signed signature, or one under a key that is not the session's, is SIGNATURE_INVALID. The repeated
// Authorization check is the middleware's own (a request that fails it never has a session) and writes nothing.
func TestEveryCredentialFaultAfterTheSessionIsRecordedByItsKind(t *testing.T) {
	cases := map[string]struct {
		mk   func(w *world) Inbound
		kind string
	}{
		"two Authorization headers": {func(w *world) Inbound { in := w.good(); in.Header.Add("Authorization", "Bearer x"); return in }, ""},
		"no signature header":       {func(w *world) Inbound { in := w.good(); in.Header.Del(proposalsig.SignatureHeader); return in }, "SIGNATURE_INVALID"},
		"two signature headers": {func(w *world) Inbound {
			in := w.good()
			in.Header.Add(proposalsig.SignatureHeader, in.Header.Get(proposalsig.SignatureHeader)) // release 2: a second signature under the profile, not the legacy header
			return in
		}, "SIGNATURE_INVALID"},
		"a signature over another body": {func(w *world) Inbound {
			in := w.good()
			in.Body = []byte(strings.Replace(tBody, "IT-7", "IT-8", 1))
			return in
		}, "SIGNATURE_INVALID"},
		"a signature for another route": {func(w *world) Inbound {
			in := w.signed(w.key, "agk_SYNTH01", http.MethodPost, "/v1/other", []byte(tBody))
			u, err := url.Parse(tPath) // release 2: the request is delivered to the route it was not signed for; the signature still names the key, so the refusal is recorded with it
			if err != nil {
				w.t.Fatal(err)
			}
			in.Request.URL = u
			in.Path = tPath
			return in
		}, "SIGNATURE_INVALID"},
		"another token": {func(w *world) Inbound { in := w.good(); in.Header.Set("Authorization", "Bearer other"); return in }, "SIGNATURE_INVALID"},
		"a stale signature": {func(w *world) Inbound {
			in := w.good()
			w.clk.Advance(window + 2*skew)
			return in
		}, "SIGNATURE_INVALID"},
		"the key of another agent": {func(w *world) Inbound { return w.signed(w.other, "agk_SYNTH02", http.MethodPost, tPath, []byte(tBody)) }, "SIGNATURE_INVALID"},
		"a key listed for another agent": {func(w *world) Inbound {
			w.list(func(_, dlgs []map[string]any) { dlgs[0]["kid"] = "agk_SYNTH02" })
			w.agent.KeyID = "agk_SYNTH02"
			return w.signed(w.other, "agk_SYNTH02", http.MethodPost, tPath, []byte(tBody))
		}, "SIGNATURE_INVALID"},
		"a token bound to another key": {func(w *world) Inbound { w.agent.KeyID = "agk_SYNTH02"; return w.good() }, "SIGNATURE_INVALID"},
		"a key the list does not hold": {func(w *world) Inbound {
			w.list(func(keys, dlgs []map[string]any) { keys[0]["kid"] = "agk_SYNTH09"; dlgs[0]["kid"] = "agk_SYNTH09" })
			return w.good()
		}, "CREDENTIAL_REVOKED"},
		"an INVALID list": {func(w *world) Inbound { w.write("not a list"); return w.good() }, "CREDENTIAL_REVOKED"},
		"another tenant's list": {func(w *world) Inbound {
			w.tenant, w.dir = "ten_SYNTH02", w.t.TempDir()
			w.list(nil)
			rl, err := agentkeys.NewReloader(w.dir, []string{"ten_SYNTH02"}, bounds, noChanges{})
			if err != nil {
				w.t.Fatal(err)
			}
			w.g.v.keys = otherTenant{rl}
			return w.good()
		}, "CREDENTIAL_REVOKED"},
		"a revoked delegation": {func(w *world) Inbound {
			w.list(func(_, dlgs []map[string]any) { dlgs[0]["delegation_id"] = "dlg_SYNTH09" })
			return w.good()
		}, "DELEGATION_INVALID"},
		"a delegation bound to another key": {func(w *world) Inbound {
			w.list(func(_, dlgs []map[string]any) { dlgs[0]["kid"] = "agk_SYNTH02" })
			return w.good()
		}, "DELEGATION_INVALID"},
		"a delegation of another principal": {func(w *world) Inbound {
			w.list(func(_, dlgs []map[string]any) { dlgs[0]["principal_id"] = "usr_SYNTH09" })
			return w.good()
		}, "DELEGATION_INVALID"},
		"an expired delegation": {func(w *world) Inbound {
			w.list(func(_, dlgs []map[string]any) { dlgs[0]["expires_at"] = "2026-06-01T12:00:00Z" })
			return w.good()
		}, "DELEGATION_INVALID"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, true)
			in := tc.mk(w)
			_, r := w.propose(in)
			if r == nil || r.Code != "SESSION_INVALID" || r.Class != contracts.ErrorsV5AgentReasonClassCREDENTIALSREFUSED || r.Status != http.StatusUnauthorized {
				t.Fatalf("refusal %+v; want SESSION_INVALID as CREDENTIALS_REFUSED 401", r)
			}
			if tc.kind == "" {
				w.noEvent(t)
			} else {
				w.oneEvent(t, in, tc.kind, "SESSION_INVALID")
			}
			if len(w.j.got) != 0 || w.a.calls != 0 || w.r.runs != 0 {
				t.Fatal("a refused request reached the Record-first receipt, the gate or Trust")
			}
		})
	}
}

// The contract's DELEGATION_INVALID covers a delegation that "does not cover the capability". The reply is P6's (A1679, SR's oracle finding; AGENTS §3b, BO2
// merge decision): exactly a body refusal, SCHEMA_INVALID as REQUEST_REFUSED 400; the Record keeps the internal code OUT_OF_SCOPE.
func TestACapabilityOutsideTheDelegationIsRecordedAsDelegationInvalid(t *testing.T) {
	w := newWorld(t, true)
	body := []byte(strings.Replace(tBody, "work.cap.move_item", "work.cap.close_item", 1))
	in := w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, body)
	_, r := w.propose(in)
	if r == nil || r.Code != "SCHEMA_INVALID" || r.Class != contracts.ErrorsV5AgentReasonClassREQUESTREFUSED || r.Status != http.StatusBadRequest {
		t.Fatalf("refusal %+v", r)
	}
	w.oneEvent(t, in, "DELEGATION_INVALID", "OUT_OF_SCOPE")
}

// A1497 item 1 as A1510 narrows it: the body-identity refusal comes after authentication, so it is audited (PRINCIPAL_OVERRIDE_ATTEMPT: the body tried to name
// whom the request is for). A body refused for any other reason has no kind of its own in the contract and writes nothing ([OPEN] P7b-2).
func TestTheBodyIdentityRefusalIsAuditedAndOtherBodyFaultsAreNot(t *testing.T) {
	for name, tc := range map[string]struct {
		body string
		kind string
	}{
		"a principal in the body":  {strings.Replace(tBody, `"params"`, `"principal_id":"usr_SYNTH09","params"`, 1), "PRINCIPAL_OVERRIDE_ATTEMPT"},
		"a tenant in the body":     {strings.Replace(tBody, `"params"`, `"tenant_id":"ten_SYNTH02","params"`, 1), "PRINCIPAL_OVERRIDE_ATTEMPT"},
		"a folded identity name":   {strings.Replace(tBody, `"params"`, `"Principal_ID":"usr_SYNTH09","params"`, 1), "PRINCIPAL_OVERRIDE_ATTEMPT"},
		"another unknown member":   {strings.Replace(tBody, `"params"`, `"colour":"blue","params"`, 1), ""},
		"a repeated nested member": {strings.Replace(tBody, `{"queue":"REVIEW"}`, `{"queue":"REVIEW","queue":"OTHER"}`, 1), ""},
		"a request id off pattern": {strings.Replace(tBody, "0b1c2d3e", "0B1C2D3E", 1), ""},
		"data after the object":    {tBody + `{}`, ""},
		// A1683 (SR's finding): trailing JSON after a body naming an identity is still the body-identity refusal, and so is an identity in a trailing document.
		"an identity after the data":                 {tBody + `{"principal_id":"usr_SYNTH09"}`, "PRINCIPAL_OVERRIDE_ATTEMPT"},
		"a document after a body naming an identity": {strings.Replace(tBody, `"params"`, `"principal_id":"usr_SYNTH09","params"`, 1) + `{}`, "PRINCIPAL_OVERRIDE_ATTEMPT"},
		"bytes after a body naming an identity":      {strings.Replace(tBody, `"params"`, `"tenant_id":"ten_SYNTH02","params"`, 1) + ` x`, "PRINCIPAL_OVERRIDE_ATTEMPT"},
		"a nested identity before a second document": {strings.Replace(tBody, `{"queue":"REVIEW"}`, `{"queue":"REVIEW","actor":"usr_SYNTH09"}`, 1) + `[]`, "PRINCIPAL_OVERRIDE_ATTEMPT"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, true)
			in := w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, []byte(tc.body))
			_, r := w.propose(in)
			if r == nil || r.Class != contracts.ErrorsV5AgentReasonClassREQUESTREFUSED || r.Code != "SCHEMA_INVALID" || r.Status != http.StatusBadRequest {
				t.Fatalf("refusal %+v; want SCHEMA_INVALID as REQUEST_REFUSED 400", r)
			}
			if tc.kind == "" {
				w.noEvent(t)
			} else {
				w.oneEvent(t, in, tc.kind, "SCHEMA_INVALID")
			}
			if len(w.j.got) != 0 {
				t.Fatal("a refused body reached the Record-first receipt")
			}
		})
	}
}

// The Journal's refusals: another body under a used request_id is REQUEST_ID_REUSED; a verified signature that arrives again on another request is
// PROPOSAL_REPLAYED (A1518). A key in flight is recorded as IDEMPOTENCY_COLLISION with no signature (P6, EL on noema#1588, A1679). P7's rate and throttle,
// a Record failure and missing limits have no kind of their own in the contract and write nothing ([OPEN] P7b-1, P7b-3). Each reply is the one P6 and P7 give.
func TestTheJournalsRefusalsAreRecordedByTheirKind(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		code string
		kind string
	}{
		"another body":         {ErrConflict, "IDEMPOTENCY_CONFLICT", "REQUEST_ID_REUSED"},
		"a replayed signature": {ErrReplayed, "REQUEST_ID_REUSED", "PROPOSAL_REPLAYED"},
		"in flight":            {ErrInFlight, "PROPOSAL_IN_FLIGHT", "IDEMPOTENCY_COLLISION"},
		"over the agent rate":  {ErrRateLimited, "REQUEST_RATE_LIMITED", ""},
		"throttled":            {ErrThrottled, "RATE_LIMITED", ""},
		"no limits":            {ErrLimitsNotSet, "RECORD_INTEGRITY_FAILURE", ""},
		"the Record fails":     {errors.New("SYNTHETIC: the Record is unavailable"), "RECORD_INTEGRITY_FAILURE", ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, true)
			w.j.err = tc.err
			in := w.good()
			_, r := w.propose(in)
			if r == nil || r.Code != tc.code {
				t.Fatalf("refusal %+v; want %s", r, tc.code)
			}
			if tc.kind == "" {
				w.noEvent(t)
			} else {
				w.oneEvent(t, in, tc.kind, tc.code)
			}
		})
	}
}

// Mode 2 off, an accepted proposal, a repeat and an admission refusal (already in the Record as INTENT_REJECTED_AT_GATE) write no SECURITY_EVENT.
func TestNoSecurityEventWithoutARefusalTheContractNames(t *testing.T) {
	w := newWorld(t, false)
	if _, r := w.propose(w.good()); r == nil || r.Code != "MODE_NOT_ENABLED" {
		t.Fatalf("refusal %+v", r)
	}
	w.noEvent(t)
	w = newWorld(t, true)
	if _, r := w.propose(w.good()); r != nil {
		t.Fatalf("refused: %+v", r)
	}
	w.noEvent(t)
	w = newWorld(t, true)
	// The repeat is under the delegation the original was received under (P6, A1490 (h): under any other it is an unknown handle, CROSS_SCOPE_ATTEMPT).
	w.j.receipt = &Receipt{ProposalID: "prp_ORIG01", CorrelationID: "corr_ORIG01", EventID: "evt_ORIG01", Deduplicated: true, DelegationRef: "dlg_SYNTH01"}
	if _, r := w.propose(w.good()); r != nil {
		t.Fatalf("refused: %+v", r)
	}
	w.noEvent(t)
	w = newWorld(t, true)
	w.a.err = refusedRequest("INTENT_INVALID")
	if _, r := w.propose(w.good()); r == nil {
		t.Fatal("the admission refusal was not answered")
	}
	w.noEvent(t)
}

// An event of the unsigned class suppressed by the agent's limit leaves the refusal exactly as it would be (A1510 item 2); one of the signed class makes the
// answer the agent's rate (REQUEST_RATE_LIMITED), because its evaluated result is not in the Record (A1518; BO2 merge decision 4). An event the Record could
// not take, or a Journal without its limits, makes the answer UNDETERMINED (RECORD_INTEGRITY_FAILURE, 503): never a refusal the Record does not hold (A1679,
// EC-E16; A1518 + AGENTS §3b, BO2 merge decision 1, which replaces P7b's "unchanged" for these two). None is ever an acceptance, and nothing goes on to the
// gate or Trust.
func TestTheSecurityEventNeverChangesTheReply(t *testing.T) {
	refusals := map[string]func(w *world) Inbound{
		"a revoked delegation": func(w *world) Inbound {
			w.list(func(_, dlgs []map[string]any) { dlgs[0]["delegation_id"] = "dlg_SYNTH09" })
			return w.good()
		},
		"a principal in the body": func(w *world) Inbound {
			return w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, []byte(strings.Replace(tBody, `"params"`, `"principal_id":"usr_SYNTH09","params"`, 1)))
		},
		"a replayed signature": func(w *world) Inbound { w.j.err = ErrReplayed; return w.good() },
		// The unsigned class (A1683): a request the agent's key did not sign.
		"a signature over another body": func(w *world) Inbound {
			in := w.good()
			in.Body = []byte(strings.Replace(tBody, "IT-7", "IT-8", 1))
			return in
		},
	}
	for name, mk := range refusals {
		base := newWorld(t, true)
		_, want := base.propose(mk(base))
		if want == nil || len(base.audit.got) != 1 {
			t.Fatalf("%s: the refusal %+v wrote %d events; want a refusal and one event", name, want, len(base.audit.got))
		}
		for _, auditErr := range []error{ErrSecurityEventsLimited, errors.New("SYNTHETIC: the Record is unavailable"), ErrLimitsNotSet} {
			w := newWorld(t, true)
			w.audit.err = auditErr
			got, r := w.propose(mk(w))
			expect := want
			switch {
			case !errors.Is(auditErr, ErrSecurityEventsLimited):
				expect = undetermined("RECORD_INTEGRITY_FAILURE")
			case slices.Contains(signedKinds, base.audit.got[0].Kind):
				expect = refusedAgentRate
			}
			if r == nil || *r != *expect || got.ProposalId != "" {
				t.Fatalf("%s with the event %v: reply %+v %+v; want the refusal %+v", name, auditErr, got, r, expect)
			}
			if w.a.calls != 0 || w.r.runs != 0 {
				t.Fatalf("%s with the event %v: a refusal went on to the gate or Trust", name, auditErr)
			}
		}
	}
}

// The Journal is the gateway's one SECURITY_EVENT writer since the BO2 merge of P6 and P7b (AGENTS §3b): a gateway without it is not built.
func TestNewRefusesAGatewayWithNoSecurityEvents(t *testing.T) {
	w := newWorld(t, true)
	c := w.g.c
	c.Journal = nil
	if _, err := New(c); err == nil {
		t.Fatal("a gateway with no SECURITY_EVENT writer was built")
	}
}

// record-event.v6: the three Mode 2 kinds exist only at major 6, whose actor names the end user's kind as the core does; every other kind is written at the
// version the contract table gives SECURITY_EVENT, with the actor as that version stores it (A1072, chain.StoredKind). The agent is the object. The payload is
// exactly the agent's id, the internal code and the signature's hash (A1518 + AGENTS §3b, BO2 merge decision; replaces P7b-3's {}), never a token, a signature,
// a key, the body or the stated reasoning (AGENT-13).
func TestTheSecurityEventIsTheContractsShapeAtItsVersion(t *testing.T) {
	endUser := principalKindOf(t)
	table, ok := contracts.EventMinor("SECURITY_EVENT")
	if !ok {
		t.Fatal("SECURITY_EVENT has no entry in the contract table")
	}
	const sig = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" // SYNTHETIC
	e := SecurityEvent{TenantID: tTenant, CorrelationID: "corr_SYNTH01", PrincipalKind: endUser, PrincipalID: "usr_SYNTH01", AgentID: "agt_SYNTH01", At: t0,
		SignatureSHA256: sig, Code: "SESSION_INVALID"}
	for kind, want := range map[string][2]string{
		"DELEGATION_INVALID":         {chain.SchemaVersionV6, endUser},
		"CREDENTIAL_REVOKED":         {chain.SchemaVersionV6, endUser},
		"PROPOSAL_REPLAYED":          {chain.SchemaVersionV6, endUser},
		"SIGNATURE_INVALID":          {table, chain.StoredKind(endUser)},
		"PRINCIPAL_OVERRIDE_ATTEMPT": {table, chain.StoredKind(endUser)},
		"REQUEST_ID_REUSED":          {table, chain.StoredKind(endUser)},
	} {
		e.Kind = kind
		ev, err := securityEvent(e)
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if ev.SchemaVersion != want[0] || ev.Actor != want[1]+":usr_SYNTH01" || ev.EventType != "SECURITY_EVENT" || ev.Kind != kind || ev.ObjectRef != "agt_SYNTH01" ||
			ev.WrittenBy != "core-edge" || ev.TenantID != tTenant || ev.CorrelationID != "corr_SYNTH01" || ev.Reason != "" {
			t.Fatalf("%s: %+v; want version %s and actor kind %s", kind, ev, want[0], want[1])
		}
		if p, ok := ev.Payload.(map[string]any); !ok || len(p) != 3 || p["agent_id"] != "agt_SYNTH01" || p["reason_code"] != "SESSION_INVALID" || p["signature_sha256"] != sig {
			t.Fatalf("%s: the payload %#v; want exactly the agent, the code and the signature's hash", kind, ev.Payload)
		}
		// The chain itself accepts the event: with no signer, Append stops after its own checks, before any database.
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		clk := clock.NewManual(t0)
		_, err = (&chain.Appender{Clock: clk, IDs: platformids.New(clk, nil)}).Append(ctx, nil, ev)
		cancel()
		if err == nil || !strings.Contains(err.Error(), "no signing key") {
			t.Fatalf("%s: the chain's own checks refused the event: %v", kind, err)
		}
	}
	for _, kind := range []string{"", "RATE_LIMITED", "REQUEST_RATE_LIMITED", "MODE_NOT_ENABLED", "delegation_invalid"} {
		e.Kind = kind
		if _, err := securityEvent(e); !errors.Is(err, errNotASecurityEvent) {
			t.Errorf("a kind the contract does not list was built: %q (%v)", kind, err)
		}
	}
	for name, mutate := range map[string]func(*SecurityEvent){
		"no agent":          func(e *SecurityEvent) { e.AgentID = "" },
		"no principal":      func(e *SecurityEvent) { e.PrincipalID = "" },
		"no principal kind": func(e *SecurityEvent) { e.PrincipalKind = "" },
		"no code":           func(e *SecurityEvent) { e.Code = "" },
	} {
		bad := e
		bad.Kind = "SIGNATURE_INVALID"
		mutate(&bad)
		if _, err := securityEvent(bad); !errors.Is(err, errNotASecurityEvent) {
			t.Errorf("%s: built (%v)", name, err)
		}
	}
}

// principalKindOf is the represented principal's kind as the agent session gives it (an agent acts for an end user only, A1490 D2).
func principalKindOf(t *testing.T) string {
	t.Helper()
	w := newWorld(t, true)
	return w.agent.PrincipalType
}

// A1510 item 2 and AGENT-16: the per-agent limit of SECURITY_EVENTs is configuration with no default, required with the other agent-edge limits (the receipt is
// refused without it, as P7 refuses without any of them). The agent is over its limit when its events in the window reach the count.
func TestTheSecurityEventLimitIsRequiredAndCountedAtTheLimit(t *testing.T) {
	for name, mutate := range map[string]func(*Limits){
		"no event count":          func(l *Limits) { l.SecurityEvents = 0 },
		"a negative event count":  func(l *Limits) { l.SecurityEvents = -1 },
		"no event window":         func(l *Limits) { l.SecurityWindow = 0 },
		"a negative event window": func(l *Limits) { l.SecurityWindow = -time.Second },
	} {
		l := synthLimits
		mutate(&l)
		if err := l.Valid(); !errors.Is(err, ErrLimitsNotSet) {
			t.Errorf("%s: %v; want ErrLimitsNotSet", name, err)
		}
	}
	if synthLimits.securityOver(synthLimits.SecurityEvents - 1) {
		t.Error("one below the limit: over")
	}
	if !synthLimits.securityOver(synthLimits.SecurityEvents) || !synthLimits.securityOver(synthLimits.SecurityEvents+1) {
		t.Error("at or past the limit: not over")
	}
	if got := synthLimits.securitySince(t0); !got.Equal(t0.Add(-synthLimits.SecurityWindow)) {
		t.Errorf("the window starts at %s; want %s", got, t0.Add(-synthLimits.SecurityWindow))
	}
}

// Security fails closed before any database: no limits, no time, a kind the contract does not list, no Record login.
func TestRefusedFailsClosedBeforeTheRecord(t *testing.T) {
	e := SecurityEvent{TenantID: tTenant, CorrelationID: "corr_SYNTH01", PrincipalKind: principalKindOf(t), PrincipalID: "usr_SYNTH01", AgentID: "agt_SYNTH01",
		Kind: "DELEGATION_INVALID", At: t0, Code: "SESSION_INVALID"}
	var nilJournal *RecordJournal
	if err := nilJournal.Security(context.Background(), e); err == nil {
		t.Fatal("a nil journal took a SECURITY_EVENT")
	}
	clk := clock.NewManual(t0)
	j := &RecordJournal{Timeout: time.Second, Appender: &chain.Appender{Clock: clk, IDs: platformids.New(clk, nil)}}
	if err := j.Security(context.Background(), e); !errors.Is(err, ErrLimitsNotSet) {
		t.Fatalf("no limits: %v; want ErrLimitsNotSet", err)
	}
	j.Limits = synthLimits
	noTime := e
	noTime.At = time.Time{}
	if err := j.Security(context.Background(), noTime); !errors.Is(err, errNoReceiptTime) {
		t.Fatalf("no time: %v", err)
	}
	unlisted := e
	unlisted.Kind = "RATE_LIMITED"
	if err := lazyJournal(t, synthLimits).Security(context.Background(), withTenant(unlisted, "ten_aa")); !errors.Is(err, errNotASecurityEvent) {
		t.Fatalf("a kind the contract does not list: %v; want errNotASecurityEvent before the Record is touched", err)
	}
	if err := j.Security(context.Background(), e); err == nil {
		t.Fatal("a tenant with no Record login took a SECURITY_EVENT")
	}
}

func withTenant(e SecurityEvent, tenant string) SecurityEvent {
	e.TenantID = tenant
	return e
}

// The middleware's refusals come before the session and write nothing: no token, a token that does not verify (A1510: nothing per request before
// authentication). A refusal after it through the route writes one; the route's own body bound (a request-shape refusal with no kind) writes none.
func TestTheRoutesAuditOnlyAfterTheSession(t *testing.T) {
	s := serve(t, 4096)
	for _, auth := range []string{"", "Bearer not.a.token"} {
		req, err := http.NewRequest(http.MethodPost, s.srv.URL+tPath, strings.NewReader(tBody))
		if err != nil {
			t.Fatal(err)
		}
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%q: %d", auth, resp.StatusCode)
		}
	}
	if len(s.audit.got) != 0 || len(s.j.got) != 0 {
		t.Fatalf("a request refused before the session wrote %d SECURITY_EVENTs and %d receipts", len(s.audit.got), len(s.j.got))
	}
	s.list(func(_, dlgs []map[string]any) { dlgs[0]["delegation_id"] = "dlg_SYNTH09" })
	resp, out := s.send(t, http.MethodPost, tPath, []byte(tBody), tPath)
	if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(string(out), `"CREDENTIALS_REFUSED"`) || strings.Contains(string(out), "DELEGATION_INVALID") {
		t.Fatalf("%d %s", resp.StatusCode, out)
	}
	if len(s.audit.got) != 1 || s.audit.got[0].Kind != "DELEGATION_INVALID" || s.audit.got[0].CorrelationID != resp.Header.Get(session.CorrelationHeader) {
		t.Fatalf("the SECURITY_EVENTs %+v; want one DELEGATION_INVALID on the edge's correlation", s.audit.got)
	}
	small := serve(t, int64(len(tBody)-1))
	// A body over the bound after a valid session is recorded (P6, EL on noema#1588, A1679): SIGNATURE_INVALID with INPUT_INVALID, then answered 400.
	if resp, _ := small.send(t, http.MethodPost, tPath, []byte(tBody), tPath); resp.StatusCode != http.StatusBadRequest || len(small.audit.got) != 1 ||
		small.audit.got[0].Kind != "SIGNATURE_INVALID" || small.audit.got[0].Code != "INPUT_INVALID" {
		t.Fatalf("%d, SECURITY_EVENTs %+v for the body bound; want one SIGNATURE_INVALID with INPUT_INVALID", resp.StatusCode, small.audit.got)
	}
}

// A1778 (A1734 and A1683 both kept): an event is counted against who it is attributed to. An event of a request the agent's key signed (the signed kinds,
// PROPOSAL_IN_FLIGHT's IDEMPOTENCY_COLLISION included) counts against that agent, under the agent's lock. An unsigned event proves nothing about the agent it
// names, so it counts against no agent: against the tenant's one unattributed budget, under the tenant's lock, whichever agent it names. Every kind the
// gateway writes is in exactly one of the two.
func TestEveryKindTheGatewayWritesIsCountedInItsOneClass(t *testing.T) {
	for _, kind := range []string{kindSignatureInvalid, kindCredentialRevoked, kindDelegationInvalid, kindPrincipalOverride, kindRequestIDReused, kindProposalReplayed,
		kindCrossScope, kindInFlight} {
		lock, kinds, agent := securityBudget(tTenant, "agt_SYNTH01", kind)
		if !slices.Contains(kinds, kind) || slices.Contains(unsignedKinds, kind) == slices.Contains(attributedKinds, kind) {
			t.Fatalf("%s: counted with %v under %s; want it in exactly one class", kind, kinds, lock)
		}
		if unsigned := kind == kindSignatureInvalid || kind == kindCredentialRevoked; unsigned {
			if lock != "tenant-security-unattributed|"+tTenant || agent != "" {
				t.Fatalf("%s: lock %s, counted against %q; want the tenant's unattributed budget, against no agent", kind, lock, agent)
			}
		} else if want := "agent-security|" + tTenant + "|agt_SYNTH01"; lock != want || agent != "agt_SYNTH01" {
			t.Fatalf("%s: lock %s, counted against %q; want %s, against the agent", kind, lock, agent, want)
		}
	}
}

// A1778: an unsigned event naming one agent and one naming another share the tenant's one budget and lock; a signed event of each is its own agent's.
// A mutant that counts an unsigned event against the named agent fails here.
func TestA1778AnUnsignedEventIsNeverCountedAgainstTheAgentItNames(t *testing.T) {
	for _, kind := range unsignedKinds {
		l1, _, a1 := securityBudget(tTenant, "agt_SYNTH01", kind)
		l2, _, a2 := securityBudget(tTenant, "agt_SYNTH02", kind)
		if l1 != l2 || a1 != "" || a2 != "" {
			t.Fatalf("%s: locks %s and %s, counted against %q and %q; want one tenant lock, against no agent", kind, l1, l2, a1, a2)
		}
		if l3, _, _ := securityBudget("ten_SYNTH02", "agt_SYNTH01", kind); l3 == l1 {
			t.Fatalf("%s: two tenants share the unattributed budget %s", kind, l1)
		}
	}
	s1, _, _ := securityBudget(tTenant, "agt_SYNTH01", kindDelegationInvalid)
	s2, _, _ := securityBudget(tTenant, "agt_SYNTH02", kindDelegationInvalid)
	if s1 == s2 {
		t.Fatalf("two agents' signed events share the lock %s", s1)
	}
}
