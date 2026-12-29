package trustport

// SEC-24, A2401 (REQ-AUD-001; INV-07): the adapter hands the Outage port of its configuration to the Writer it builds, so that a decision record or a grant that cannot be signed is counted for the
// outage summary. All data is SYNTHETIC.

import (
	"context"
	"math/rand"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/signoutage"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/grants/granttest"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

type outageStub struct{}

func (outageStub) Refused(context.Context, string, signoutage.Class) error   { return nil }
func (outageStub) Recovered(context.Context, string, signoutage.Class) error { return nil }
func (outageStub) Settle(context.Context, string) (int, error)               { return 0, nil }

func TestTheAdapterGivesItsWriterTheOutagePort(t *testing.T) {
	keys := granttest.New(t, "recorder")
	clk := clock.NewManual(recEpoch)
	cfg := RecorderConfig{Begin: &recBegin{}, Facts: newRecFacts(), Signer: keys, Appender: &chain.Appender{}, Clock: clk, IDs: ids.New(clk, rand.New(rand.NewSource(1))),
		Entropy: rand.New(rand.NewSource(2)), GrantLifetime: time.Minute, RecordLifetime: time.Minute, RateLimits: noRateLimits, TxTimeout: time.Second}
	a, err := NewRecorderAdapter(cfg)
	if err != nil || a.writer.(*recorder.Writer).Outage != nil {
		t.Fatalf("with no port: %v, writer port %v", err, a.writer.(*recorder.Writer).Outage)
	}
	cfg.Outage = outageStub{}
	a, err = NewRecorderAdapter(cfg)
	if err != nil || a.writer.(*recorder.Writer).Outage != (outageStub{}) {
		t.Fatalf("with a port: %v, writer port %v", err, a.writer.(*recorder.Writer).Outage)
	}
}
