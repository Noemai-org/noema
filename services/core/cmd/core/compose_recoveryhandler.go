package main

import (
	"context"

	execrecovery "github.com/Noemai-org/noema/services/core/execution/recovery"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

// compose_recoveryhandler.go composes the recovery handler of Execution (STM-01, RCV-05; A1047; REQ-VER-008, REQ-RCV-001; INV-37, INV-07, AGENT-07, AGENT-08): Trust evaluates, the ops alerts
// are delivered, and the Findings port reads the tenant's verified chain. Trust's port (a Temporal activity that calls Trust, OUT-03) and the ops alerts are seams other lanes build; an
// absent part is a named gap in fixed text and no handler is built, never a stand-in. Nothing in this file dispatches: a RETRY_AUTHORISED result is only Trust's ALLOW, and the caller
// still needs a new grant (REQ-EXE-006).

// recordRowsOf is execrecovery.RecordRows over a reader that gives the tenant's chain verified from genesis (readVerifiedChain): the tenant's own pool, never another's (INV-12).
type recordRowsOf chainReader

var _ execrecovery.RecordRows = recordRowsOf(nil)

func (f recordRowsOf) Rows(ctx context.Context, tenantID string) ([]chain.Row, error) {
	return f(ctx, tenantID)
}

// recoveryHandlerIn is what the handler is composed from.
type recoveryHandlerIn struct {
	Records reconstruct.TenantDBs
	Trust   execrecovery.Trust
	Alerts  execrecovery.Alerts
	// RetrySafety is where recovery reads the declared retry_safety of a capability (INV-24, A2297). Without it recovery authorises no retry, so the handler is not built.
	RetrySafety execrecovery.RetrySafety
}

// recoveryHandlerOver gives the handler, or the zero Handler and the names of what is missing, in a fixed order.
func recoveryHandlerOver(in recoveryHandlerIn) (execrecovery.Handler, []string) {
	var gaps []string
	for _, c := range []struct {
		missing bool
		gap     string
	}{
		{absent(in.Records), "recovery handler: record reader missing"},
		{absent(in.Trust), "recovery handler: trust port missing"},
		{absent(in.Alerts), "recovery handler: ops alerts missing"},
		{absent(in.RetrySafety), "recovery handler: retry safety source missing"},
	} {
		if c.missing {
			gaps = append(gaps, c.gap)
		}
	}
	if len(gaps) > 0 {
		return execrecovery.Handler{}, gaps
	}
	return execrecovery.Handler{Trust: in.Trust, Alerts: in.Alerts, Findings: execrecovery.RecordFindings{Rows: recordRowsOf(readVerifiedChain(in.Records))}, RetrySafety: in.RetrySafety}, nil
}
