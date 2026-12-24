package main

import (
	"time"

	"github.com/Noemai-org/noema/services/core/outcome/request"
	"github.com/Noemai-org/noema/services/core/outcome/store"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// wire_outcome_alarms.go: the alarm of a stored receipt that failed re-verification, composed per tenant (OBS-06; A1790(a), interim, relayed; REQ-SEC-005, REQ-AUD-006, REQ-OBS-001,
// REQ-SEC-004; INV-04, INV-12, AGENT-21). The Outcome request source refuses such a receipt before the verifier sees it; each tenant's alarm is an Outcome store on that tenant's own outcome login,
// which appends the SECURITY_EVENT SIGNATURE_INVALID as core-outcome, once per receipt.

// outcomeAlarms gives each tenant that has an outcome login its alarm: a store.Store on that login, with the Outcome Record appender and the rollback bound the verifier's store uses.
func outcomeAlarms(parts *executionParts, clk clock.Clock, ids chain.IDSource, rec *chain.Appender, rollback time.Duration) map[string]request.StoredReceiptAlarm {
	if parts == nil {
		return nil
	}
	out := make(map[string]request.StoredReceiptAlarm, len(parts.OutcomePools))
	for tenant, pool := range parts.OutcomePools {
		out[tenant] = &store.Store{Pool: pool, Clock: clk, IDs: ids, Rec: rec, RollbackTimeout: rollback}
	}
	return out
}
