package main

// TRU-15, the pack rule (REQ-TRU-009, REQ-TRU-015, INV-03, INV-25, INV-34; AGENT-16): a remedy strictly above the pack's own approval threshold waits for another person, who approves with the token
// of the approval channel; one at the threshold or below it asks nobody. End to end over PostgreSQL (the rig of US-18): the governed gate, the intake, the Recorder, the approval packet, the route,
// the token's verifier, the signed event, the continuation and the grant. SYNTHETIC: the threshold and every other value are testdata/approval_threshold_limits.json, which no pack ships.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/edgetest"
	"github.com/Noemai-org/noema/services/core/edge/session"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
	"github.com/Noemai-org/noema/services/core/trust/finality"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// thTerms is a pack that has no CONFIRM rule and says who approves a remedy above its threshold: another person.
type thTerms struct{}

func (thTerms) Terms(context.Context, intake.AdmittedIntent) (trustport.ConfirmationTerms, error) {
	return trustport.ConfirmationTerms{}, nil
}

func (thTerms) GovernedTerms(context.Context, intake.AdmittedIntent) (trustport.ConfirmationTerms, error) {
	return trustport.ConfirmationTerms{Required: true, Requirement: "MAKER_CHECKER", ExpiresIn: us18TTL, Packet: &intake.PacketTerms{Summary: "Correct the record", ReasonCode: "zz.reason.permitted",
		SlotStatus: "RESERVED", ConnectorTier: "A", OnApprove: "It is corrected", OnDecline: "Nothing is corrected", DerivationLabel: "Checked by rule", ExecutedParam: "amount"}}, nil
}

// newThresholdWorld is the rig over the pack data in testdata, for a remedy that is `over` minor units above the pack's threshold.
func newThresholdWorld(t *testing.T, over int64) *us18World {
	t.Helper()
	raw, err := os.ReadFile("testdata/approval_threshold_limits.json")
	if err != nil {
		t.Fatal(err)
	}
	limits, err := finality.ParseLimits(raw)
	if err != nil {
		t.Fatal(err)
	}
	unit := limits.Limits.Unit
	gate := govGateDeclaring(t, fakeMeter{limit: limits.Envelope, declared: true})
	gate.limits, gate.compens[us18Pack.Capability], gate.families[us18Pack.Capability] = limits, true, "synthetic_family"
	clk := clock.NewManual(clock.System{}.Now().Add(time.Minute)) // the database stamps the request with its own clock, so a login can be after it
	pack := packload.Pack{Pack: []byte(`{"pack_id":"syn","capabilities":[{"capability_id":"` + us18Pack.Capability + `"}]}`), Limits: map[string][]byte{aaPolicyPath: aaPolicyDoc("syn"), "limits/governed.json": raw}}
	evidence, err := buildApprovalEvidence(aaEnv(t, nil), clk, pack, nil)
	if err != nil {
		t.Fatal(err)
	}
	w := newUS18WorldOf(t, thTerms{}, clk, &us18Remedy{gate: gate, approval: evidence, signer: sigtest.Synthetic("us18", "trust.ed25519.1"),
		amount: intake.PlanMagnitude{Value: limits.Limits.ApprovalAbove + over, Unit: unit, Ref: &intake.OriginalRef{Key: "idem_synth", CorrelationID: "corr_synth", Capability: us18Pack.Capability, TargetRef: us18Pack.Target, Finality: "IRREVOCABLE"}}})
	if _, err := w.admin.Exec(deadline(t), `SELECT provision_exposure_envelope($1, $2, $3)`, confTenant, unit, limits.Envelope); err != nil {
		t.Fatal(err)
	}
	return w
}

// approve posts an ACCEPT of the request in the session of sub, with the token given ("" for none).
func (w *us18World) approve(id, sub string, role session.Role, token string) int {
	w.t.Helper()
	c := edgetest.Good(w.clk.Now(), role)
	c.Aud, c.Tenant, c.Sub = apiAud, confTenant, sub
	req := httptest.NewRequest(http.MethodPost, "/v1/confirmations/"+id, strings.NewReader(confAnswer(id, "ACCEPT")))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+w.iss.Token(apiKid, c))
	if token != "" {
		req.Header.Set(ApprovalTokenHeader, token)
	}
	rec := httptest.NewRecorder()
	w.h.ServeHTTP(rec, req)
	w.cont.wg.Wait()
	return rec.Code
}

// approvalToken is the approver's token for the request, for exactly the packet that was shown. The request must ask for another person.
func (w *us18World) approvalToken(id string) string {
	t := w.t
	t.Helper()
	var decision, binding, packet, requirement string
	if err := w.admin.QueryRow(deadline(t), `SELECT r.binding_hash, r.approval_packet_hash, r.requirement, p.packet_json::jsonb ->> 'decision_id' FROM confirmation_request r JOIN approval_packet p USING (tenant_id, confirmation_request_id)
		WHERE r.confirmation_request_id = $1`, id).Scan(&binding, &packet, &requirement, &decision); err != nil || requirement != "MAKER_CHECKER" {
		t.Fatalf("the request asks for %q (%v), want another person", requirement, err)
	}
	now := w.clk.Now()
	return aaSign(t, map[string]any{"iss": "iss.synthetic", "aud": "approver", "sub": n13Approver, "tenant_id": confTenant, "jti": "jti_threshold", "iat": now.Add(-time.Second).Unix(), "exp": now.Add(30 * time.Second).Unix(),
		"auth_time": now.Add(-2 * time.Second).Unix(), "amr": []string{"hwk"}, "binding_hash": binding, "decision_id": decision, "packet_hash": packet})
}

func TestARemedyAboveThePacksThresholdIsGrantedOnlyOnTheApproversToken(t *testing.T) {
	t.Parallel()
	w := newThresholdWorld(t, 1)
	id := w.ask()
	w.seal("BB2", us18Pack.Before)
	now, token := w.clk.Now(), w.approvalToken(id)
	for name, code := range map[string]int{
		"the approver's session with no token":       w.approve(id, n13Approver, session.RoleApprover, ""),
		"the approver's session as the token":        w.approve(id, n13Approver, session.RoleApprover, w.iss.Token(apiKid, edgetest.Good(now, session.RoleApprover))),
		"the requester with the approver's token":    w.approve(id, us18User, session.RoleEndUser, token),
		"the requester as an approver, same token":   w.approve(id, us18User, session.RoleApprover, token),
		"the requester's own session, with no token": w.approve(id, us18User, session.RoleEndUser, ""),
	} {
		if code != http.StatusForbidden {
			t.Errorf("%s: status %d, want 403", name, code)
		}
	}
	w.nothingWritten()
	if n := w.events("CONFIRMATION_RECEIVED"); n != 0 || len(w.results) != 0 {
		t.Fatalf("%d answers recorded and %d runs continued with no approval", n, len(w.results))
	}
	if code := w.approve(id, n13Approver, session.RoleApprover, token); code != http.StatusAccepted {
		t.Fatalf("the approver with the token: status %d, want 202", code)
	}
	w.grantedOnce("above the threshold", w.failures...)
}

// US-18 (REQ-TRU-009, REQ-RES-004; INV-25, A897, A1965): the correction waits for another person, the payment is reversed meanwhile, and the approval arrives late. The confirmed reversal freezes the
// target, and the late approval is still refused by name: no grant and no dispatch, one REJECT that names the old request, and the customer is told that the payment was reversed.
func TestUS18ALateApprovalOfACorrectionAlreadyReversedIsRefusedByNameAndExplained(t *testing.T) {
	t.Parallel()
	w := newThresholdWorld(t, 1)
	id := w.ask()
	token := w.approvalToken(id)
	w.seal("BB2", us18Pack.After)
	if code := w.approve(id, n13Approver, session.RoleApprover, token); code != http.StatusAccepted {
		t.Fatalf("the late approval: status %d, want 202: the answer itself is a fact", code)
	}
	if len(w.failures) != 0 || len(w.results) != 1 || w.results[0].Investigation.State != "REJECTED" {
		t.Fatalf("the continuation: %+v, failures %v; want one run that ends REJECTED", w.results, w.failures)
	}
	if n := w.count(`SELECT count(*) FROM decision_record WHERE tenant_id = $1 AND outcome = 'REJECT' AND confirmation_request_id = $2`, confTenant, id); n != 1 {
		t.Errorf("%d REJECT decisions name the old request, want 1", n)
	}
	if text := w.results[0].Answer; !strings.Contains(strings.ToLower(text), "revers") {
		t.Errorf("the customer is told %q, want the reversal", text)
	}
	w.nothingWritten()
	w.chainVerifies()
}

// grantedOnce says the write was granted once and reached the Executor once.
func (w *us18World) grantedOnce(what string, failures ...error) {
	w.t.Helper()
	if len(failures) != 1 || !errors.Is(failures[0], errUS18Executed) || w.executed != 1 {
		w.t.Fatalf("%s: failures %v, executions %d; want the run to reach the Executor once", what, failures, w.executed)
	}
	if g, e := w.count(`SELECT count(*) FROM decision_grant`), w.events("GRANT_ISSUED"); g != 1 || e != 1 {
		w.t.Errorf("%s: %d grants, %d GRANT_ISSUED events; want one of each", what, g, e)
	}
	w.chainVerifies()
}

func TestARemedyAtOrBelowThePacksThresholdNeedsNoApproval(t *testing.T) {
	t.Parallel()
	for name, over := range map[string]int64{"at the threshold": 0, "below it": -1} {
		w := newThresholdWorld(t, over)
		w.seal("AA1", us18Pack.Before)
		_, err := w.run.RunWrite(deadline(t), us18Session, us18Turn)
		w.grantedOnce(name, err)
		if n := w.count(`SELECT count(*) FROM confirmation_request`); n != 0 {
			t.Errorf("%s: %d approvals asked for, want none", name, n)
		}
	}
}
