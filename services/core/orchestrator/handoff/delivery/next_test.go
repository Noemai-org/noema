package delivery_test

// EXE-18 (REQ-TRU-010, REQ-EXE-006, REQ-TRU-017; INV-03, INV-04, INV-07; A1855, A1881): what is due for a handoff, from what the Record says of it. All data is SYNTHETIC.

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/delivery"
)

func TestNextIsTheOneThingTheRecordLeavesToDo(t *testing.T) {
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	soon, past := now.Add(time.Minute), now.Add(-time.Minute)
	type p = delivery.Progress
	cases := map[string]struct {
		in     p
		step   delivery.Step
		status delivery.Status
	}{
		"nothing done, no mode named":             {p{Destination: "CONNECTOR"}, delivery.Ask, ""},
		"nothing done, GOVERNED":                  {p{Destination: "CONNECTOR", Mode: "GOVERNED"}, delivery.Ask, ""},
		"nothing done, ASSISTED":                  {p{Destination: "CONNECTOR", Mode: "ASSISTED"}, delivery.Ask, ""},
		"SHADOW is never asked for":               {p{Destination: "CONNECTOR", Mode: "SHADOW"}, delivery.Alert, delivery.NotConfigured},
		"READ is never asked for":                 {p{Destination: "CONNECTOR", Mode: "READ"}, delivery.Alert, delivery.NotConfigured},
		"OFF is never asked for":                  {p{Destination: "CONNECTOR", Mode: "OFF"}, delivery.Alert, delivery.NotConfigured},
		"a mode nobody knows":                     {p{Destination: "CONNECTOR", Mode: "UNKNOWN"}, delivery.Alert, delivery.NotConfigured},
		"no setting":                              {p{Mode: "GOVERNED"}, delivery.Alert, delivery.NotConfigured},
		"console only":                            {p{Destination: "CONSOLE_ONLY"}, delivery.Alert, delivery.NotConfigured},
		"a grant":                                 {p{Destination: "CONNECTOR", GrantID: "g", ExpiresAt: soon}, delivery.Execute, ""},
		"a grant that expired unused":             {p{Destination: "CONNECTOR", GrantID: "g", ExpiresAt: past}, delivery.Execute, ""},
		"spent and maybe being sent":              {p{GrantID: "g", ExpiresAt: soon, Spent: true}, delivery.Wait, ""},
		"spent, no answer, at the end":            {p{GrantID: "g", ExpiresAt: now, Spent: true}, delivery.Recover, ""},
		"spent, no answer, expired":               {p{GrantID: "g", ExpiresAt: past, Spent: true}, delivery.Recover, ""},
		"answered":                                {p{GrantID: "g", ExpiresAt: soon, Spent: true, ReceiptID: "r"}, delivery.Verify, ""},
		"answered, expired":                       {p{GrantID: "g", ExpiresAt: past, Spent: true, ReceiptID: "r"}, delivery.Verify, ""},
		"stopped by the kill switch":              {p{GrantID: "g", ExpiresAt: soon, VoidReason: "WRITES_DISABLED"}, delivery.Alert, delivery.Held},
		"refused before the send":                 {p{GrantID: "g", ExpiresAt: soon, VoidReason: "BINDING_MISMATCH"}, delivery.Alert, delivery.Failed},
		"refused by the target, before a verdict": {p{GrantID: "g", Spent: true, ReceiptID: "r", VoidReason: "REJECTED_STALE_VERSION"}, delivery.Alert, delivery.Failed},
		"proven": {p{GrantID: "g", Spent: true, ReceiptID: "r", Verdict: "ACHIEVED"}, delivery.Wait, ""},
		"proven although the grant was voided too": {p{GrantID: "g", Spent: true, ReceiptID: "r", VoidReason: "REJECTED_STALE_VERSION", Verdict: "ACHIEVED"}, delivery.Wait, ""},
		"proven not to be there":                   {p{GrantID: "g", Spent: true, ReceiptID: "r", Verdict: "NOT_ACHIEVED"}, delivery.Alert, delivery.Failed},
		"nobody knows":                             {p{GrantID: "g", Spent: true, ReceiptID: "r", Verdict: "UNKNOWN"}, delivery.Alert, delivery.Unknown},
		"an external answer is awaited":            {p{GrantID: "g", Spent: true, ReceiptID: "r", Verdict: "PENDING_EXTERNAL"}, delivery.Alert, delivery.Unknown},
	}
	for name, c := range cases {
		if step, status := delivery.Next(c.in, now); step != c.step || status != c.status {
			t.Errorf("%s: step %d %q, want %d %q", name, step, status, c.step, c.status)
		}
	}
}
