package main

// STM-01 (A1047; REQ-VER-008, REQ-RCV-001; INV-37, INV-07, AGENT-07, AGENT-08): the recovery handler of Execution is composed over the Record: its Findings port reads the tenant's verified chain
// through the same reader the events feed uses, and Trust and the ops alerts are seams another lane owns, named as gaps when absent. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	execrecovery "github.com/Noemai-org/noema/services/core/execution/recovery"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

type rhTrust struct{}

func (rhTrust) Evaluate(context.Context, execrecovery.Request) (execrecovery.Decision, error) {
	return execrecovery.Decision{DecisionID: "dec_1", Outcome: "ALLOW"}, nil
}

type rhDBs struct{}

func (rhDBs) For(string) (reconstruct.TxBeginner, error) {
	return nil, errors.New("synthetic: no database in this test")
}

type rhAlerts struct{}

func (rhAlerts) OpsAlert(context.Context, execrecovery.Alert) error { return nil }

func TestTheRecordRowsAreTheVerifiedChainOfTheNamedTenantAndNothingElse(t *testing.T) {
	var asked []string
	rows := []chain.Row{{Seq: 1, EventType: "DISPATCH_ATTEMPTED"}}
	r := recordRowsOf(func(_ context.Context, tenantID string) ([]chain.Row, error) {
		asked = append(asked, tenantID)
		return rows, nil
	})
	got, err := r.Rows(context.Background(), "ten_aa")
	if err != nil || len(got) != 1 || len(asked) != 1 || asked[0] != "ten_aa" {
		t.Fatalf("rows %v, %v, asked %v", got, err, asked)
	}
	boom := errors.New("synthetic")
	if _, err := recordRowsOf(func(context.Context, string) ([]chain.Row, error) { return nil, boom }).Rows(context.Background(), "ten_aa"); !errors.Is(err, boom) {
		t.Errorf("a failed read gave %v", err)
	}
}

func TestTheRecoveryHandlerIsBuiltOnlyWithEveryPartAndNamesWhatIsMissing(t *testing.T) {
	var dbs reconstruct.TenantDBs = rhDBs{}
	full := recoveryHandlerIn{Records: dbs, Trust: rhTrust{}, Alerts: rhAlerts{}, RetrySafety: rhSafety{}}
	h, gaps := recoveryHandlerOver(full)
	if len(gaps) != 0 || h.Trust == nil || h.Alerts == nil || h.Findings == nil || h.RetrySafety == nil {
		t.Fatalf("handler %+v, gaps %v; want a whole handler", h, gaps)
	}
	if _, ok := h.Findings.(execrecovery.RecordFindings); !ok {
		t.Errorf("findings are %T; want the Record's", h.Findings)
	}
	for name, c := range map[string]struct {
		mutate func(*recoveryHandlerIn)
		want   string
	}{
		"no record reader": {func(in *recoveryHandlerIn) { in.Records = nil }, "recovery handler: record reader missing"},
		"no trust":         {func(in *recoveryHandlerIn) { in.Trust = nil }, "recovery handler: trust port missing"},
		"no alerts":        {func(in *recoveryHandlerIn) { in.Alerts = nil }, "recovery handler: ops alerts missing"},
		"no retry safety":  {func(in *recoveryHandlerIn) { in.RetrySafety = nil }, "recovery handler: retry safety source missing"},
	} {
		in := full
		c.mutate(&in)
		h, gaps := recoveryHandlerOver(in)
		if len(gaps) != 1 || gaps[0] != c.want || h.Trust != nil || h.Alerts != nil || h.Findings != nil || h.RetrySafety != nil {
			t.Errorf("%s: handler %+v, gaps %v; want a zero handler and %q", name, h, gaps, c.want)
		}
	}
}

type rhSafety struct{}

func (rhSafety) RetrySafety(context.Context, string, string) (string, error) { return "NONE", nil }
