package proposalgateway

// BEN-39 P7b (A1510 items 2 and 5; A1497 item 1 as A1510 narrows it; A1518; record-event.v6 SecurityKind; REQ-SEC-001, REQ-SEC-003, REQ-AUD-001; INV-12,
// INV-21, AGENT-13, AGENT-16; SYNTHETIC data throughout, AGENT-25): a refusal of POST /v1/proposals after the agent session is valid writes one SECURITY_EVENT of the
// contract's kind for that refusal; a refusal no kind covers writes none. The event never changes the reply, and a failed or suppressed event never turns a
// refusal into an acceptance. The kind, the version and the actor are decided here without a database; the Record-backed count is in journal_security_db_test.go.

import (
	"context"
	"errors"
	"net/http"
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

// audit is the SecurityEvents port as the test sees it: what it was given, and what it answers.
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

// oneEvent requires exactly one SECURITY_EVENT of kind for the world's agent session, on the request's correlation, at the gateway's time.
func (w *world) oneEvent(t *testing.T, kind string) {
	t.Helper()
	if len(w.audit.got) != 1 {
		t.Fatalf("%d SECURITY_EVENTs; want one of kind %s", len(w.audit.got), kind)
	}
	e := w.audit.got[0]
	want := SecurityEvent{TenantID: tTenant, CorrelationID: "corr_SYNTH01", PrincipalKind: w.agent.PrincipalType, PrincipalID: "usr_SYNTH01", AgentID: "agt_SYNTH01",
		Kind: kind, At: w.clk.Now().UTC()}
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
		"no signature header":       {func(w *world) Inbound { in := w.good(); in.Header.Del(proposalsig.Header); return in }, "SIGNATURE_INVALID"},
		"two signature headers": {func(w *world) Inbound {
			in := w.good()
			in.Header.Add(proposalsig.Header, in.Header.Get(proposalsig.Header))
			return in
		}, "SIGNATURE_INVALID"},
		"a signature over another body": {func(w *world) Inbound {
			in := w.good()
			in.Body = []byte(strings.Replace(tBody, "IT-7", "IT-8", 1))
			return in
		}, "SIGNATURE_INVALID"},
		"a signature for another route": {func(w *world) Inbound {
			in := w.signed(w.key, "agk_SYNTH01", http.MethodPost, "/v1/other", []byte(tBody))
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
			_, r := w.propose(tc.mk(w))
			if r == nil || r.Code != "SESSION_INVALID" || r.Class != contracts.ErrorsV5AgentReasonClassCREDENTIALSREFUSED || r.Status != http.StatusUnauthorized {
				t.Fatalf("refusal %+v; want SESSION_INVALID as CREDENTIALS_REFUSED 401", r)
			}
			if tc.kind == "" {
				w.noEvent(t)
			} else {
				w.oneEvent(t, tc.kind)
			}
			if len(w.j.got) != 0 || w.a.calls != 0 || w.r.runs != 0 {
				t.Fatal("a refused request reached the Record-first receipt, the gate or Trust")
			}
		})
	}
}

// The contract's DELEGATION_INVALID covers a delegation that "does not cover the capability": the reply stays OUT_OF_SCOPE.
func TestACapabilityOutsideTheDelegationIsRecordedAsDelegationInvalid(t *testing.T) {
	w := newWorld(t, true)
	body := []byte(strings.Replace(tBody, "work.cap.move_item", "work.cap.close_item", 1))
	_, r := w.propose(w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, body))
	if r == nil || r.Code != "OUT_OF_SCOPE" || r.Class != contracts.ErrorsV5AgentReasonClassNOTPERMITTED || r.Status != http.StatusForbidden {
		t.Fatalf("refusal %+v", r)
	}
	w.oneEvent(t, "DELEGATION_INVALID")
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
			_, r := w.propose(w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, []byte(tc.body)))
			if r == nil || r.Class != contracts.ErrorsV5AgentReasonClassREQUESTREFUSED || r.Code != "SCHEMA_INVALID" || r.Status != http.StatusBadRequest {
				t.Fatalf("refusal %+v; want SCHEMA_INVALID as REQUEST_REFUSED 400", r)
			}
			if tc.kind == "" {
				w.noEvent(t)
			} else {
				w.oneEvent(t, tc.kind)
			}
			if len(w.j.got) != 0 {
				t.Fatal("a refused body reached the Record-first receipt")
			}
		})
	}
}

// The Journal's refusals: another body under a used request_id is REQUEST_ID_REUSED; a verified signature that arrives again on another request is
// PROPOSAL_REPLAYED (A1518). A key in flight, P7's rate and throttle, a Record failure and missing limits have no kind of their own in the contract and write
// nothing ([OPEN] P7b-1, P7b-3). Each reply is the one P6 and P7 give.
func TestTheJournalsRefusalsAreRecordedByTheirKind(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		code string
		kind string
	}{
		"another body":         {ErrConflict, "IDEMPOTENCY_CONFLICT", "REQUEST_ID_REUSED"},
		"a replayed signature": {ErrReplayed, "REQUEST_ID_REUSED", "PROPOSAL_REPLAYED"},
		"in flight":            {ErrInFlight, "PROPOSAL_IN_FLIGHT", ""},
		"over the agent rate":  {ErrRateLimited, "REQUEST_RATE_LIMITED", ""},
		"throttled":            {ErrThrottled, "RATE_LIMITED", ""},
		"no limits":            {ErrLimitsNotSet, "RECORD_INTEGRITY_FAILURE", ""},
		"the Record fails":     {errors.New("SYNTHETIC: the Record is unavailable"), "RECORD_INTEGRITY_FAILURE", ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, true)
			w.j.err = tc.err
			_, r := w.propose(w.good())
			if r == nil || r.Code != tc.code {
				t.Fatalf("refusal %+v; want %s", r, tc.code)
			}
			if tc.kind == "" {
				w.noEvent(t)
			} else {
				w.oneEvent(t, tc.kind)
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
	w.j.receipt = &Receipt{ProposalID: "prp_ORIG01", CorrelationID: "corr_ORIG01", EventID: "evt_ORIG01", Deduplicated: true}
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

// The Record write never changes the reply: an event suppressed by the agent's limit, or one the Record could not take, leaves the refusal exactly as it
// would be, never an acceptance, and nothing goes on to the receipt, the gate or Trust.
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
			if r == nil || *r != *want || got.ProposalId != "" {
				t.Fatalf("%s with the event %v: reply %+v %+v; want the refusal %+v unchanged", name, auditErr, got, r, want)
			}
			if w.a.calls != 0 || w.r.runs != 0 {
				t.Fatalf("%s with the event %v: a refusal went on to the gate or Trust", name, auditErr)
			}
		}
	}
}

func TestNewRefusesAGatewayWithNoSecurityEvents(t *testing.T) {
	w := newWorld(t, true)
	c := w.g.c
	c.Audit = nil
	if _, err := New(c); err == nil {
		t.Fatal("a gateway with no SECURITY_EVENT writer was built")
	}
}

// record-event.v6: the three Mode 2 kinds exist only at major 6, whose actor names the end user's kind as the core does; every other kind is written at the
// version the contract table gives SECURITY_EVENT, with the actor as that version stores it (A1072, chain.StoredKind). The agent is the object; the payload is
// empty, because the contract defines no SECURITY_EVENT payload (never a token, a signature, a key, the body or the stated reasoning, AGENT-13).
func TestTheSecurityEventIsTheContractsShapeAtItsVersion(t *testing.T) {
	endUser := principalKindOf(t)
	table, ok := contracts.EventMinor("SECURITY_EVENT")
	if !ok {
		t.Fatal("SECURITY_EVENT has no entry in the contract table")
	}
	e := SecurityEvent{TenantID: tTenant, CorrelationID: "corr_SYNTH01", PrincipalKind: endUser, PrincipalID: "usr_SYNTH01", AgentID: "agt_SYNTH01", At: t0}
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
		if p, ok := ev.Payload.(map[string]any); !ok || len(p) != 0 {
			t.Fatalf("%s: the payload %#v; want the empty object", kind, ev.Payload)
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

// Refused fails closed before any database: no limits, no time, a kind the contract does not list, no Record login.
func TestRefusedFailsClosedBeforeTheRecord(t *testing.T) {
	e := SecurityEvent{TenantID: tTenant, CorrelationID: "corr_SYNTH01", PrincipalKind: principalKindOf(t), PrincipalID: "usr_SYNTH01", AgentID: "agt_SYNTH01",
		Kind: "DELEGATION_INVALID", At: t0}
	var nilJournal *RecordJournal
	if err := nilJournal.Refused(context.Background(), e); err == nil {
		t.Fatal("a nil journal took a SECURITY_EVENT")
	}
	clk := clock.NewManual(t0)
	j := &RecordJournal{Timeout: time.Second, Appender: &chain.Appender{Clock: clk, IDs: platformids.New(clk, nil)}}
	if err := j.Refused(context.Background(), e); !errors.Is(err, ErrLimitsNotSet) {
		t.Fatalf("no limits: %v; want ErrLimitsNotSet", err)
	}
	j.Limits = synthLimits
	noTime := e
	noTime.At = time.Time{}
	if err := j.Refused(context.Background(), noTime); !errors.Is(err, errNoReceiptTime) {
		t.Fatalf("no time: %v", err)
	}
	unlisted := e
	unlisted.Kind = "RATE_LIMITED"
	if err := lazyJournal(t, synthLimits).Refused(context.Background(), withTenant(unlisted, "ten_aa")); !errors.Is(err, errNotASecurityEvent) {
		t.Fatalf("a kind the contract does not list: %v; want errNotASecurityEvent before the Record is touched", err)
	}
	if err := j.Refused(context.Background(), e); err == nil {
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
	if resp, _ := small.send(t, http.MethodPost, tPath, []byte(tBody), tPath); resp.StatusCode != http.StatusBadRequest || len(small.audit.got) != 0 {
		t.Fatalf("%d, %d SECURITY_EVENTs for the body bound", resp.StatusCode, len(small.audit.got))
	}
}
