package main

// CON-12 follow-up (A1012; SR finding P2 5 on #1200; REQ-TRU-015, REQ-AUD-001; INV-11, INV-25): the packet Trust BUILDS is the packet the DATABASE accepts. The unit tests of trust/approvalpacket
// check Build against the contract and the tests of platform/db check the trigger against hand-made documents; neither would see the two drift apart. This one builds a packet with
// approvalpacket.Build, stores its canonical text and Hash through a real Trust login (migration 0053), and has an approver ACCEPT it, which records the hash of that packet. Real PostgreSQL;
// all data is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/trust/approvalpacket"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

// testCurrency is the one currency of the POC's table, read from contracts/currencies.json (the table, never a literal: INV-14, AGENT-04).
var testCurrency = func() contracts.MoneyV2CurrencyCode {
	raw, err := os.ReadFile("../../../../contracts/currencies.json")
	if err != nil {
		panic(err)
	}
	var doc struct {
		Currencies map[string]json.RawMessage `json:"currencies"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Currencies) != 1 {
		panic("contracts/currencies.json is not the one-currency table")
	}
	for code := range doc.Currencies {
		return contracts.MoneyV2CurrencyCode(code)
	}
	return ""
}()

func TestTheBuiltPacketIsTheOneTheDatabaseAcceptsAndAnAcceptRecordsItsHash(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ('ten_demo', 'A')`); err != nil {
		t.Fatal(err)
	}
	trust := testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_demo")

	in := approvalpacket.Input{
		TenantID: "ten_demo", CorrelationID: "corr_4c21f9", ConfirmationRequestID: "cfr_2Q8", DecisionID: "dec_9F1",
		CapabilityID: "zz.widget_correction", Summary: "Correct the amount of a widget the enterprise already made", Target: "widget ending 2144",
		BoundParams:   map[string]contracts.MoneyV2Money{"amount": {AmountMinor: 2000000, Currency: testCurrency}},
		ExecutedParam: "amount",
		Parts: []approvalpacket.Part{
			{Label: "Widget recorded by the enterprise", Op: approvalpacket.OpAdd, Amount: contracts.MoneyV2Money{AmountMinor: 2500000, Currency: testCurrency}, EvidenceRef: "evs_51A"},
			{Label: "Amount the end-user was charged", Op: approvalpacket.OpSubtract, Amount: contracts.MoneyV2Money{AmountMinor: 500000, Currency: testCurrency}, EvidenceRef: "evs_51B"},
		},
		ReasonCode: "zz.reason.charge_differs_from_widget", PolicyVersion: "zz.pol@3.2", SlotStatus: "RESERVED", ConnectorTier: "A", RiskSignals: []string{"new_payee", "high_amount"},
		OnApprove:  "The correction is sent once through the connector and the outcome is verified before it is reported.",
		OnDecline:  "Nothing is written and the case is escalated to a person.",
		IntentHash: "sha256:" + strings.Repeat("1", 64), ParamsHash: "sha256:" + strings.Repeat("2", 64), PlanHash: "sha256:" + strings.Repeat("3", 64),
		EvidenceSetHash: "sha256:" + strings.Repeat("a", 64),
	}
	binding := confirm.BindingInput{PrincipalID: "prn_1", IntentHash: in.IntentHash, CapabilityID: in.CapabilityID, TargetRef: "tgt_1", ParamsHash: in.ParamsHash,
		EvidenceSetHash: in.EvidenceSetHash, PlanHash: in.PlanHash, PolicyVersion: in.PolicyVersion}
	bindingHash, err := confirm.BindingHash(binding)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := trust.Exec(ctx, `INSERT INTO confirmation_request (tenant_id, confirmation_request_id, correlation_id, intent_id, intent_version, principal_id, intent_hash, capability_id,
		target_ref, params_hash, evidence_set_hash, plan_hash, policy_version, binding_hash, requirement, requester_id, expires_at)
		VALUES ($1, $2, $3, 'int_1', 1, $4, $5, $6, $7, $8, $9, $10, $11, $12, 'SELF', 'prn_1', now() + interval '1 hour')`,
		in.TenantID, in.ConfirmationRequestID, in.CorrelationID, binding.PrincipalID, binding.IntentHash, binding.CapabilityID, binding.TargetRef, binding.ParamsHash,
		binding.EvidenceSetHash, binding.PlanHash, binding.PolicyVersion, bindingHash); err != nil {
		t.Fatalf("the request: %v", err)
	}
	var exp time.Time
	if err := admin.QueryRow(ctx, `SELECT date_trunc('second', expires_at) FROM confirmation_request WHERE confirmation_request_id = $1`, in.ConfirmationRequestID).Scan(&exp); err != nil {
		t.Fatal(err)
	}
	in.ExpiresAt = exp.UTC()

	packet, err := approvalpacket.Build(in)
	if err != nil {
		t.Fatal(err)
	}
	text, err := crypto.CanonicalJSON(packet)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := approvalpacket.Hash(packet)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := trust.Exec(ctx, `INSERT INTO approval_packet (tenant_id, confirmation_request_id, packet_hash, packet_json) VALUES ($1, $2, $3, $4)`,
		in.TenantID, in.ConfirmationRequestID, hash, string(text)); err != nil {
		t.Fatalf("the database refuses the packet Trust built: %v", err)
	}
	if _, err := trust.Exec(ctx, `INSERT INTO confirmation_answer (tenant_id, confirmation_event_id, confirmation_request_id, response, approver_id, approver_roles)
		VALUES ($1, 'cfe_a1', $2, 'ACCEPT', 'prn_2', ARRAY['approver'])`, in.TenantID, in.ConfirmationRequestID); err != nil {
		t.Fatalf("the ACCEPT of the stored packet: %v", err)
	}
	var recorded string
	if err := admin.QueryRow(ctx, `SELECT packet_hash FROM confirmation_answer WHERE confirmation_request_id = $1`, in.ConfirmationRequestID).Scan(&recorded); err != nil || recorded != hash {
		t.Fatalf("the answer records %q (%v), want the hash of the built packet %q", recorded, err, hash)
	}
}
