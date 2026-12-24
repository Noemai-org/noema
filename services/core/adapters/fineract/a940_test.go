package fineract

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

const key3 = contracts.CommonV1IdempotencyKeyId("idk_v1_" + "ee112233445566778899aabbccddeeff00112233445566778899aabbccddeeff")

// A940 (INV-07, REQ-ENV-010): Fineract answers a second undo of one transaction with success, so the adapter reads first and refuses an undo
// whose target already reads as reversed, whether the caller's version is current or older, and sends nothing.
func TestASecondUndoOfOneTransactionIsRefusedAndNothingIsSent(t *testing.T) {
	f, c, _ := setup(t)
	apply(t, c, request(cmdDeposit, key1, version(t, c, account), money()))
	undo := map[string]any{"subject_ref": account, "transaction_id": 101}
	old := version(t, c, account)
	if got := apply(t, c, request(cmdUndo, key2, old, undo)); got.Result != "APPLIED" {
		t.Fatalf("%+v", got)
	}
	sent := len(f.writes)
	for name, v := range map[string]string{"current version": version(t, c, account), "older version": old} {
		got := apply(t, c, request(cmdUndo, key3, v, undo))
		if got.Result != "REFUSED" || got.Code != "ALREADY_REVERSED" {
			t.Errorf("%s: %+v, want REFUSED ALREADY_REVERSED", name, got)
		}
	}
	if len(f.writes) != sent {
		t.Fatalf("a refused undo was sent: %v", f.writes[sent:])
	}
}
