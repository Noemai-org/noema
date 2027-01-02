package main

// SEC-21-3 (REQ-SEC-005, REQ-EXE-001, REQ-VER-001; INV-01, INV-29; SoT §47.4, F-5; SYNTHETIC keys, AGENT-25). "Each power loads only its own private key": in the composed core the receipt signer of
// Execution and the verdict signer of Outcome are built from rings of their own identities, and a ring of the other identity, wrongly handed over, signs nothing the other power owns. The
// import side of the same rule is tools/lint (signing-ring-load) and execution/signing/ring_load_boundary_test.go.

import (
	"context"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/execution/signing/signingtest"
)

func TestAnExecutionRingHandedToOutcomeSignsNoVerdict(t *testing.T) {
	exec := signingtest.Ring(t, 1) // identity core-execution
	canonical := []byte(`{"schema_version":"1.0","verdict":"ACHIEVED","verdict_id":"ver_synth01"}`)
	if sig, err := (verdictSigner{ring: exec}).Sign(context.Background(), canonical); err == nil {
		t.Fatalf("an Execution key signed a verdict: %+v", sig)
	}
}

func TestAnOutcomeRingHandedToExecutionSignsNoReceipt(t *testing.T) {
	out, err := signing.LoadRing(outcomeIdentity, outcomeKeyDir(t), signing.Options{MaxActive: 2})
	if err != nil {
		t.Fatal(err)
	}
	var port controller.ReceiptSigner = out // the Controller's port accepts the type; the ring refuses the kind
	if _, _, _, err := port.SignReceipt(context.Background(), map[string]any{"schema_version": "1.0", "tenant_id": "ten_aa", "receipt_id": "rcp_1"}); err == nil {
		t.Fatal("an Outcome key signed a receipt")
	}
}

// The Controller's receipt port is the whole of what Execution can ask of its ring: it has no method that signs a verdict or a document of any other kind.
func TestExecutionsSigningPortCanOnlyAskForAReceipt(t *testing.T) {
	port := reflect.TypeOf((*controller.ReceiptSigner)(nil)).Elem()
	if port.NumMethod() != 1 || port.Method(0).Name != "SignReceipt" {
		t.Fatalf("controller.ReceiptSigner has %d methods; want exactly SignReceipt", port.NumMethod())
	}
}
