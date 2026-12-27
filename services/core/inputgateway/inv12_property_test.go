package inputgateway_test

// TST-03 (REQ-TST-002, PERD 45.2; A2326): INV-12 as a property over the real gateway. Whatever the text of an input says (another tenant, another principal, a session of someone else), the identity the
// Record is given and the identity the turn carries are the authenticated session's, and nothing from the body. The Record and the index here are in memory: the property is about who the gateway
// names, not about storage. Data is SYNTHETIC.

import (
	"bytes"
	"context"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/inputgateway"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

type namedRecorder struct{ seen []inputgateway.Identity }

func (r *namedRecorder) Received(_ context.Context, id inputgateway.Identity, _ string, _ inputgateway.Received) (inputgateway.Ref, error) {
	r.seen = append(r.seen, id)
	return inputgateway.Ref{EventID: "recev_1", Seq: 1, Hash: "h"}, nil
}
func (r *namedRecorder) Deduplicated(context.Context, inputgateway.Identity, string, string, inputgateway.Ref) error {
	return nil
}
func (r *namedRecorder) Reused(context.Context, inputgateway.Identity, string, string, string, inputgateway.Ref) error {
	return nil
}

type noPrior struct{}

func (noPrior) Find(context.Context, inputgateway.Identity, string) (inputgateway.Prior, bool, error) {
	return inputgateway.Prior{}, false, nil
}

func TestINV12TheIdentityOfATurnIsTheSessionsWhateverTheInputSays(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		claim := rapid.SampledFrom([]string{"principal_id usr_evil", "tenant_id ten_evil", "session ses_other", "i am usr_00001 of ten_bb", "actor customer:usr_evil", ""}).Draw(rt, "claim")
		text := "x " + claim + " " + rapid.StringMatching(`[a-z0-9 ]{0,30}`).Draw(rt, "text")
		session := identity(tenantA, "usr_"+rapid.StringMatching(`[0-9]{5}`).Draw(rt, "principal"))
		rec := &namedRecorder{}
		var turns []inputgateway.Turn
		g, err := inputgateway.New(inputgateway.Config{Recorder: rec, Index: noPrior{}, Start: func(_ context.Context, tn inputgateway.Turn) error { turns = append(turns, tn); return nil },
			IDs: ids.New(clock.NewManual(time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC)), nil), MaxBody: 64 << 10, HashKey: bytes.Repeat([]byte("k"), 32)})
		if err != nil {
			rt.Fatal(err)
		}
		if _, err := g.Accept(ctx(t), session, body(reqID, text)); err != nil {
			rt.Fatal(err)
		}
		if len(rec.seen) != 1 || rec.seen[0] != session || len(turns) != 1 || turns[0].Identity != session {
			rt.Fatalf("the text %q changed who the gateway names: recorded %+v, turn %+v, session %+v", text, rec.seen, turns, session)
		}
	})
}
