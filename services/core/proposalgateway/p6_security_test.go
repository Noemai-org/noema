package proposalgateway

// BEN-39 P6, A1679 (SR B1; A1490 D3 and its fifth amendment; EC-E16): the SECURITY_EVENT of every refusal kind the gateway records is one the chain admits: a
// v3 kind at the contract table's version with the stored actor, a v6-only kind at major 6 with the end_user spelling (A1072), so a refusal is never answered UNDETERMINED for a malformed event. The row is built by the chain's
// own Body and Hash and checked by chain.VerifyRows; no database is read. SYNTHETIC data only (AGENT-25).

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func TestEverySecurityEventOfTheGatewayIsOneTheChainAdmits(t *testing.T) {
	const tenant = "ten_synth01"
	for _, kind := range []string{kindSignatureInvalid, kindCredentialRevoked, kindDelegationInvalid, kindCrossScope, kindRequestIDReused, kindProposalReplayed} {
		ev, err := securityEvent(SecurityEvent{TenantID: tenant, CorrelationID: "corr_synth01", PrincipalKind: "end_user", PrincipalID: "usr_SYNTH01", Kind: kind,
			AgentID: "agt_SYNTH01", SignatureSHA256: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Code: "SESSION_INVALID"})
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		ph, canon, err := chain.PayloadHash(ev.Payload)
		if err != nil {
			t.Fatal(err)
		}
		prev := chain.GenesisHash(tenant)
		body := chain.Body(ev, "recev_synth0001", 1, prev, ph, time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC))
		hash, err := chain.Hash(prev, body)
		if err != nil {
			t.Fatal(err)
		}
		bodyJSON, err := crypto.CanonicalJSON(body)
		if err != nil {
			t.Fatal(err)
		}
		sv, _ := body["schema_version"].(string)
		row := chain.Row{Seq: 1, EventID: "recev_synth0001", PrevHash: prev, Hash: hash, WrittenBy: ev.WrittenBy, Actor: ev.Actor, EventType: ev.EventType,
			ObjectRef: ev.ObjectRef, PayloadHash: ph, CorrelationID: ev.CorrelationID, SchemaVersion: sv, Body: string(bodyJSON)}
		if c, ok := canon.(string); ok {
			row.Payload = &c
		}
		if _, err := chain.VerifyRows(tenant, []chain.Row{row}); err != nil {
			t.Fatalf("%s: the chain refuses the gateway's security event: %v", kind, err)
		}
	}
	if _, err := securityEvent(SecurityEvent{TenantID: tenant, CorrelationID: "corr_synth01", PrincipalKind: "end_user", PrincipalID: "usr_SYNTH01", Kind: "NOT_A_KIND",
		AgentID: "agt_SYNTH01", Code: "SESSION_INVALID"}); err == nil {
		t.Fatal("a kind the contract does not list was built")
	}
}
