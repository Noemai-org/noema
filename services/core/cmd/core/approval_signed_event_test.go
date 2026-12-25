package main

// TRU-15 (REQ-TRU-009, REQ-TRU-008, REQ-AUD-001, INV-04, INV-11, INV-12, INV-25; record-event.v4 minor 4.14): an approval admitted on its own evidence leaves, in CONFIRMATION_RECEIVED, how the
// approver authenticated, how fresh that login was and through which channel, signed by Trust over the binding hash. Composed: the route, the gate, the store and the Record of approval_n13_test.go.

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/grants/granttest"
)

// receivedEvent reads the one CONFIRMATION_RECEIVED of the request: its version, its correlation, its actor and its payload.
func (w *n13World) receivedEvent(r n13Request) (version, correlation, actor string, p contracts.RecordEventV4ConfirmationReceivedPayload) {
	w.t.Helper()
	var raw []byte
	if err := w.admin.QueryRow(deadline(w.t), `SELECT schema_version, correlation_id, actor, payload FROM record_event WHERE tenant_id = $1 AND object_ref = $2 AND event_type = 'CONFIRMATION_RECEIVED'`,
		r.tenant, r.id).Scan(&version, &correlation, &actor, &raw); err != nil {
		w.t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		w.t.Fatal(err)
	}
	return version, correlation, actor, p
}

func TestAnApprovalRecordsItsMethodFreshnessAndChannelSignedOverTheBinding(t *testing.T) {
	w := newN13World(t)
	r := w.request(confTenant, "1")
	token := w.token(r, "jti_signed", nil)
	if code := w.accept(confTenant, n13Approver, r.id, token); code != http.StatusAccepted {
		t.Fatalf("the approval: status %d, want 202", code)
	}
	version, correlation, actor, p := w.receivedEvent(r)
	if p.Approval == nil {
		t.Fatalf("CONFIRMATION_RECEIVED at %s records no approval evidence", version)
	}
	a := p.Approval
	if version != "4.14" || actor != "approver:"+n13Approver || !slices.Equal(a.Method, []string{"hwk"}) || a.Channel != "synthetic_channel" || string(a.BindingHash) != r.binding ||
		string(a.AuthenticatedAt) != w.clk.Now().Add(-2e9).UTC().Truncate(1e9).Format("2006-01-02T15:04:05Z") {
		t.Errorf("the event at %s by %s records %+v", version, actor, *a)
	}
	signed := grants.ApprovalEvidence{TenantID: r.tenant, CorrelationID: correlation, Actor: actor, ConfirmationRequestID: string(p.ConfirmationRequestId), ConfirmationID: string(p.ConfirmationId),
		Accepted: p.Accepted, Method: a.Method, AuthenticatedAt: string(a.AuthenticatedAt), Channel: a.Channel, BindingHash: string(a.BindingHash)}
	if err := w.keys.V.VerifyApprovalEvidence(signed, contracts.CommonV1Sig{KeyId: a.Sig.KeyId, Value: a.Sig.Value}); err != nil {
		t.Errorf("the event and Trust's public key do not verify the evidence: %v", err)
	}
	if n, err := chain.Verify(deadline(t), w.admin, confTenant); err != nil || n == 0 {
		t.Errorf("the Record does not verify: %d events, %v", n, err)
	}
}

// Without Trust's signer an approval could be admitted and never recorded, so the process does not start; with no approval setting nothing changes and no signer is needed.
func TestAnApprovalGateWithNoSignerStopsTheProcess(t *testing.T) {
	cfg := confirmationRouteConfig{Answers: confirmationStores{}}
	if err := composeApprovalEvidence(aaEnv(t, nil), clock.NewManual(apiEpoch), aaPack("syn"), nil, nil, &cfg); err == nil || cfg.Evidence != nil {
		t.Errorf("no signer: got %v and gate %v, want an error and no gate", err, cfg.Evidence)
	}
	if err := composeApprovalEvidence(aaEnv(t, nil), clock.NewManual(apiEpoch), aaPack("syn"), nil, granttest.New(t, "x"), &confirmationRouteConfig{}); err == nil {
		t.Error("stores that cannot be given a signer were accepted")
	}
	if err := composeApprovalEvidence(Env{Getenv: envMap{}.get}, clock.NewManual(apiEpoch), aaPack("syn"), nil, nil, &cfg); err != nil || cfg.Evidence != nil {
		t.Errorf("no approval setting: got %v and gate %v, want neither", err, cfg.Evidence)
	}
}
