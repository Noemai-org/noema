package rowreader_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/factsource/rowreader"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// A1957, INV-04, INV-07: the verdicts are those of the decision's own writes, from the one read the facts came from; a write with no verdict yet is an outcome that is not known.
func TestRES03TheVerdictsAreTheDecisionsOwnAndAWriteWithNoneIsUnknown(t *testing.T) {
	sub := explanation.Subject{TenantID: tenantA, PrincipalID: principal}
	other, open := writeExec(), writeExec()
	other.GrantID, other.ReceiptID, other.CapabilityID, other.OwnGrant, other.Verdict = "grt_0002", "rcp_0002", "syn.cap.other", false, "UNKNOWN"
	open.GrantID, open.ReceiptID, open.CapabilityID, open.Verdict, open.OutcomeID = "grt_0003", "rcp_0003", "syn.cap.other", "", ""
	for name, c := range map[string]struct {
		more []rowreader.Execution
		want []contracts.EnumsV1Verdict
	}{
		"its own":             {nil, []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictACHIEVED}},
		"another decision's":  {[]rowreader.Execution{other}, []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictACHIEVED}},
		"one with no verdict": {[]rowreader.Execution{open}, []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictACHIEVED, contracts.EnumsV1VerdictUNKNOWN}},
	} {
		rows := goodRows()
		rows.Executions = append(rows.Executions, c.more...)
		w := newWorld(t, rows)
		f, vs, err := w.s.FactsAndVerdicts(context.Background(), sub, decision)
		if err != nil || !reflect.DeepEqual(vs, c.want) || w.r.calls != 1 || string(f.OutcomeId) != writeOut {
			t.Errorf("%s: %v, %v, %d reads; want %v from one read", name, vs, err, w.r.calls, c.want)
		}
	}
	w := newWorld(t, goodRows())
	w.r.err = rowreader.ErrStore
	if _, vs, err := w.s.FactsAndVerdicts(context.Background(), sub, decision); vs != nil || !errors.Is(err, rowreader.ErrStore) {
		t.Errorf("a failed read: %v, %v", vs, err)
	}
}
