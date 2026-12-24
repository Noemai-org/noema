package connectorsdk_test

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

var epoch = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

// applyReq is a well-formed apply request of the synthetic store.
func applyReq() contracts.ActionConnectorV1ApplyRequest {
	return contracts.ActionConnectorV1ApplyRequest{SchemaVersion: "1.0", Operation: "apply", Kind: "request", TenantId: "ten_aa", SubjectRef: "x.account:12", Command: "x.cmd.apply_change",
		IdempotencyKey: "idk_v1_abababababababababababababababababababababababababababababababab", ExpectedVersion: "v1", SlotKey: "slot-1"}
}

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return at
}
