package proposalgateway

// BEN-39 P6 (A1490 D5, D6; REQ-TRU-011, REQ-INT-001; INV-02; SYNTHETIC): a recorded proposal is built by the real deterministic builder and admitted by the
// real gate; a refusal is recorded before it is answered, an epoch is never assumed for a subject, and nothing is saved that the gate did not admit.

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
	"github.com/Noemai-org/noema/services/core/understanding/proposal"
)

// workPack is a neutral pack in the shape of the real ones (SYNTHETIC).
const workPack = `{"pack_id":"work","pack_version":"1.0.0",
 "intent_nodes":[
  {"node_id":"work.item.move","pack":"work","pack_version":"1.0.0","subject_slot":"item","outcome_definitions":["work.outcome.item.moved"],
   "slots":[{"name":"item","type":"Resource","resource_kind":"work.item","required":true},
            {"name":"queue","type":"Reference","required":true,"vocabulary":["REVIEW","DONE"]},
            {"name":"cap","type":"Reference","required":false,"references":"capability"}]}],
 "outcome_definitions":[{"outcome_id":"work.outcome.item.moved"}],
 "capabilities":[{"capability_id":"work.cap.move_item","expected_outcome":"work.outcome.item.moved"}]}`

type stores struct {
	saved     []intentstore.Admitted
	actor     string
	rejected  [][]understanding.Reason
	subject   interpreter.Subject
	rejectErr error
	tenant    string
}

func (s *stores) For(tenantID string) (IntentSaver, Rejections, error) {
	s.tenant = tenantID
	return s, s, nil
}
func (s *stores) Save(_ context.Context, actor string, a intentstore.Admitted) (intentstore.Ref, error) {
	s.actor = actor
	s.saved = append(s.saved, a)
	return intentstore.Ref{EventID: "recev_SAVED1"}, nil
}
func (s *stores) Rejected(_ context.Context, sub interpreter.Subject, r []understanding.Reason) error {
	s.subject = sub
	s.rejected = append(s.rejected, r)
	return s.rejectErr
}

type subjects struct {
	subject string
	epoch   int
	asked   []string
}

func (s *subjects) SubjectOf(obj contracts.IntentObjectV5) (string, bool) {
	if s.subject == "" {
		return "", false
	}
	return s.subject, true
}
func (s *subjects) EpochOf(_ context.Context, tenantID, principalID, subject string) (int, error) {
	s.asked = []string{tenantID, principalID, subject}
	return s.epoch, nil
}

func admission(t *testing.T, enabled bool) (Admission, *stores, *subjects) {
	t.Helper()
	b, err := proposal.NewBuilder([]byte(workPack))
	if err != nil {
		t.Fatal(err)
	}
	v, err := understanding.NewPackView([]byte(workPack))
	if err != nil {
		t.Fatal(err)
	}
	g, err := understanding.NewGate(1<<16, v)
	if err != nil {
		t.Fatal(err)
	}
	st, sj := &stores{}, &subjects{subject: "work.item:IT-7", epoch: 3}
	return Admission{Enabled: enabled, Build: b, Gate: g, Stores: st, Subjects: sj}, st, sj
}

func agentSession() understanding.AgentSession {
	return understanding.AgentSession{Session: understanding.Session{PrincipalID: "usr_SYNTH01", TenantID: tTenant, AuthnRef: "ses_7a1b", PrincipalType: "end_user",
		AssertedBy: "noema-poc-idp"}, AgentID: "agt_SYNTH01", DelegationRef: "dlg_SYNTH01", Facts: understanding.AllAgentFacts()}
}

var aRef = proposal.Ref{IntentID: "int_SYNTH01", CorrelationID: "corr_SYNTH01", CreatedAt: "2026-06-01T12:00:00Z", RawRef: "recev_SYNTH01"}

func body(t *testing.T, raw string) contracts.ActionProposalV1 {
	t.Helper()
	var p contracts.ActionProposalV1
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

// D5, D6: built, admitted and stored as version 1 of a new intent, with the subject's epoch asked in the session's tenant and principal.
func TestAnAdmittedProposalIsStoredWithItsSubjectsEpoch(t *testing.T) {
	m, st, sj := admission(t, true)
	got, err := m.Admit(context.Background(), body(t, tBody), agentSession(), aRef)
	if err != nil {
		t.Fatal(err)
	}
	if got != "int_SYNTH01@1" || len(st.saved) != 1 || len(st.rejected) != 0 || st.tenant != tTenant || st.actor != chain.StoredKind(chain.KindEndUser)+":usr_SYNTH01" {
		t.Fatalf("ref %q, saved %d, rejected %d, tenant %q, actor %q", got, len(st.saved), len(st.rejected), st.tenant, st.actor)
	}
	a := st.saved[0]
	if a.IntentID != "int_SYNTH01" || a.Version != 1 || a.Supersedes != "" || a.IntentNode != "work.item.move" || a.CorrelationID != "corr_SYNTH01" ||
		a.SubjectRef != "work.item:IT-7" || a.LogicalResolutionEpoch != 3 || len(a.IntentHash) != 71 {
		t.Fatalf("%+v", a)
	}
	if sj.asked[0] != tTenant || sj.asked[1] != "usr_SYNTH01" || sj.asked[2] != "work.item:IT-7" {
		t.Fatalf("the epoch was asked as %v", sj.asked)
	}
	var o contracts.IntentObjectV5
	if err := json.Unmarshal(a.JSON, &o); err != nil || o.Source.Mode != contracts.EnumsV4ModeMODE2 || *o.Principal.ActorKind != contracts.EnumsV4ActorKindAGENT {
		t.Fatalf("the stored document %s: %v", a.JSON, err)
	}
}

// A520: no subject is the creation epoch; a subject whose epoch is not positive stops before anything is stored.
func TestAnEpochIsNeverAssumedForASubject(t *testing.T) {
	m, st, sj := admission(t, true)
	sj.subject = ""
	if _, err := m.Admit(context.Background(), body(t, tBody), agentSession(), aRef); err != nil || st.saved[0].LogicalResolutionEpoch != intentstore.CreationEpoch || st.saved[0].SubjectRef != "" {
		t.Fatalf("%v %+v", err, st.saved)
	}
	m, st, sj = admission(t, true)
	sj.epoch = 0
	if _, err := m.Admit(context.Background(), body(t, tBody), agentSession(), aRef); err == nil || len(st.saved) != 0 {
		t.Fatal("an intent was stored with no epoch for its subject")
	}
}

// REQ-INT-001: a builder refusal is recorded with its code, then answered INTENT_INVALID; nothing is stored.
func TestABuilderRefusalIsRecordedThenRefused(t *testing.T) {
	m, st, _ := admission(t, true)
	_, err := m.Admit(context.Background(), body(t, `{"request_id":"0b1c2d3e-4f50-4617-8899-aabbccddeeff","capability_id":"work.cap.unknown","target_ref":"work.item:IT-7","params":{"queue":"REVIEW"}}`), agentSession(), aRef)
	var r *Refusal
	if !errors.As(err, &r) || r.Code != "INTENT_INVALID" || r.Class != contracts.ErrorsV5AgentReasonClassREQUESTREFUSED {
		t.Fatalf("%v", err)
	}
	if len(st.rejected) != 1 || st.rejected[0][0] != understanding.Reason(proposal.ReasonUnknownCapability) || len(st.saved) != 0 {
		t.Fatalf("rejected %v, saved %d", st.rejected, len(st.saved))
	}
	if st.subject.Actor != chain.StoredKind(chain.KindEndUser)+":usr_SYNTH01" || st.subject.CorrelationID != "corr_SYNTH01" || st.subject.TenantID != tTenant {
		t.Fatalf("recorded as %+v", st.subject)
	}
}

// A1499: the gate's MODE_NOT_ENABLED is recorded and answered as NOT_PERMITTED, never as a malformed request.
func TestModeOffAtTheGateIsRecordedThenNotPermitted(t *testing.T) {
	m, st, _ := admission(t, false)
	_, err := m.Admit(context.Background(), body(t, tBody), agentSession(), aRef)
	var r *Refusal
	if !errors.As(err, &r) || r.Code != "MODE_NOT_ENABLED" || r.Class != contracts.ErrorsV5AgentReasonClassNOTPERMITTED || len(st.rejected) != 1 || len(st.saved) != 0 {
		t.Fatalf("%v, rejected %v", err, st.rejected)
	}
}

// EC-E16: a refusal the Record cannot take is UNDETERMINED, never a refusal the Record does not hold.
func TestARefusalTheRecordCannotTakeIsUndetermined(t *testing.T) {
	m, st, _ := admission(t, false)
	st.rejectErr = errors.New("SYNTHETIC: the Record is unavailable")
	_, err := m.Admit(context.Background(), body(t, tBody), agentSession(), aRef)
	var r *Refusal
	if !errors.As(err, &r) || r.Class != contracts.ErrorsV5AgentReasonClassUNDETERMINED || r.Code != "RECORD_INTEGRITY_FAILURE" {
		t.Fatalf("%v", err)
	}
}

// An incomplete session is the caller's bug, not the agent's proposal: an error, not a recorded rejection.
func TestAnIncompleteSessionIsNotARecordedRejection(t *testing.T) {
	m, st, _ := admission(t, true)
	s := agentSession()
	s.Facts = s.Facts[:8]
	_, err := m.Admit(context.Background(), body(t, tBody), s, aRef)
	var r *Refusal
	if err == nil || errors.As(err, &r) || len(st.rejected) != 0 || len(st.saved) != 0 {
		t.Fatalf("%v, rejected %v", err, st.rejected)
	}
	m, st, _ = admission(t, true)
	bad := aRef
	bad.CorrelationID = "nope"
	if _, err := m.Admit(context.Background(), body(t, tBody), agentSession(), bad); err == nil || errors.As(err, &r) || len(st.rejected) != 0 {
		t.Fatalf("%v, rejected %v", err, st.rejected)
	}
	if _, err := (Admission{}).Admit(context.Background(), body(t, tBody), agentSession(), aRef); err == nil {
		t.Fatal("an unwired admission admitted")
	}
}

// sessionAtGate hands the real gate a session other than the one the builder saw, so the gate's own identity rule is reached (the builder's ReasonSession
// stops an incomplete session first in every other test).
type sessionAtGate struct {
	inner ProposalGate
	at    func(understanding.AgentSession) understanding.AgentSession
}

func (g sessionAtGate) AdmitProposal(raw []byte, a understanding.AgentSession, correlationID string, enabled bool) (understanding.ProposalIntent, error) {
	return g.inner.AdmitProposal(raw, g.at(a), correlationID, enabled)
}

// REQ-TRU-011, INV-12: the gate's SESSION_INVALID (an incomplete session the caller passed) is the caller's bug: an error, never a recorded rejection.
func TestTheGatesIncompleteSessionIsNotARecordedRejection(t *testing.T) {
	m, st, _ := admission(t, true)
	m.Gate = sessionAtGate{inner: m.Gate, at: func(a understanding.AgentSession) understanding.AgentSession { a.Facts = a.Facts[:8]; return a }}
	_, err := m.Admit(context.Background(), body(t, tBody), agentSession(), aRef)
	var r *Refusal
	var rej *understanding.Rejection
	if !errors.As(err, &rej) || errors.As(err, &r) || len(st.rejected) != 0 || len(st.saved) != 0 {
		t.Fatalf("%v, rejected %v, saved %v", err, st.rejected, st.saved)
	}
}
