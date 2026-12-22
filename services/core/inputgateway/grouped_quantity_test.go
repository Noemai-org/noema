package inputgateway_test

// A1574 (REQ-INP-002, REQ-SEC-003; AGENT-13; SYNTHETIC): input text that holds a grouped decimal quantity (the carve-out of A154, A1564) is accepted by the gateway, and what the Record
// is given for it (INPUT_RECEIVED) passes the Record's own payload guard: the Record keeps a keyed hash of the body, never the text, so the stricter guard has nothing to refuse and the
// case cannot fail at INPUT_RECEIVED.

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/payloadguard"
)

func TestCustomerTextWithAGroupedDecimalQuantityIsAcceptedAndItsRecordPayloadPassesTheGuard(t *testing.T) {
	for _, text := range []string{"please move 1,000,000.01 today", "the amount is N1,000,000.01 exactly", "1,234.56"} {
		rec, ids, started := &seamRecorder{}, &countingIDs{}, 0
		g := seamGateway(t, rec, &seamIndex{}, ids, &started)
		if _, err := g.Accept(context.Background(), identity(tenantA, "usr_88213"), body(digitsRequestID, text)); err != nil {
			t.Fatalf("%q: Accept: %v, want it accepted", text, err)
		}
		if len(rec.received) != 1 || started != 1 {
			t.Fatalf("%q: %d appends and %d starts, want one of each", text, len(rec.received), started)
		}
		raw, err := json.Marshal(rec.received[0])
		if err != nil {
			t.Fatal(err)
		}
		if err := payloadguard.Check(raw); err != nil {
			t.Errorf("%q: the INPUT_RECEIVED payload is refused by the Record guard: %v", text, err)
		}
	}
}
