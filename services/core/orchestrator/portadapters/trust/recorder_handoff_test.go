package trustport

// EXE-18 (REQ-TRU-010): the adapter hands the Writer what an ESCALATE says of its handoff, for a complete and for an early basis, and refuses a step's mark on any other decision. SYNTHETIC.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math/rand"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

func TestTheAdapterHandsOnWhatAnEscalateSaysOfItsHandoff(t *testing.T) {
	for name, r := range map[string]intake.RecordRequest{"a complete basis": escalateDisposition(t, 1), "an early one": recEarlyEscalate(t, recTurn)} {
		r.HandoffCapabilityID, r.HandoffStepOf = recCap, "dec_01DISP"
		r.HandoffMatter = intake.HandoffMatter{Unresolved: recCap, TargetConfirmed: true, TargetMasked: "syn.item:****8213", EvidenceRef: "ctx_01"}
		w := &recWriter{res: recGrants(0)}
		if _, err := recAdapter(t, &recBegin{tx: &recTx{}}, newRecFacts(), w).Record(recCtx(t), r); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(w.got) != 1 || w.got[0].HandoffCapabilityID != recCap || w.got[0].HandoffStepOf != "dec_01DISP" || w.got[0].DispositionDecisionID != "" ||
			w.got[0].HandoffMatter != (recorder.HandoffMatter{Unresolved: recCap, TargetConfirmed: true, TargetMasked: "syn.item:****8213", EvidenceRef: "ctx_01"}) {
			t.Errorf("%s: the writer got %+v", name, w.got)
		}
	}
}

func TestOnlyAnEscalateIsMarkedAsAStepOfAHandoff(t *testing.T) {
	r := recRequest(t, 0)
	r.HandoffStepOf = "dec_01DISP"
	w, b := &recWriter{res: recGrants(0)}, &recBegin{tx: &recTx{}}
	if _, err := recAdapter(t, b, newRecFacts(), w).Record(recCtx(t), r); !errors.Is(err, ErrRecordRequest) || len(w.got) != 0 {
		t.Errorf("%v with %d writes, want ErrRecordRequest and none", err, len(w.got))
	}
}

type recSources struct{}

func (recSources) InForce(context.Context, pgx.Tx, string) (recorder.HandoffSetting, bool, error) {
	return recorder.HandoffSetting{}, false, nil
}

func (recSources) ModeInForce(context.Context, pgx.Tx, string, string) (modes.Mode, error) {
	return modes.Shadow, nil
}

// A source that the adapter dropped would leave a matter in SHADOW with no mode on the Record, and nobody would notice.
func TestTheAdapterGivesTheWriterBothSourcesOfAHandoff(t *testing.T) {
	keys, err := grants.NewKeys([]grants.Key{{ID: "k2", Secret: bytes.Repeat([]byte{7}, 32)}})
	if err != nil {
		t.Fatal(err)
	}
	clk, told := clock.NewManual(recEpoch), recTold{}
	a, err := NewRecorderAdapter(RecorderConfig{Begin: &recBegin{}, Facts: newRecFacts(), Keys: keys, Appender: &chain.Appender{}, Clock: clk, IDs: ids.New(clk, rand.New(rand.NewSource(1))),
		Entropy: rand.New(rand.NewSource(2)), GrantLifetime: time.Minute, RecordLifetime: time.Minute, TxTimeout: time.Second, Handoffs: recSources{}, HandoffModes: recSources{}, Unopenable: &told})
	if err != nil {
		t.Fatal(err)
	}
	if w, ok := a.writer.(*recorder.Writer); !ok || w.Handoffs != (recSources{}) || w.HandoffModes != (recSources{}) {
		t.Errorf("the writer is %T; want both sources", a.writer)
	}
	if a.unopenable != &told {
		t.Error("the adapter dropped who is told of a handoff nobody can open")
	}
}

type recTold []string

func (r *recTold) HandoffUnopenable(_ context.Context, tenantID, decisionID string, h recorder.HandoffUnopenable) {
	*r = append(*r, fmt.Sprintf("%s %s %s %v", tenantID, decisionID, h.Mode, h.Raised))
}

// A2121: what nobody can open is told after the commit, once, and never for a decision that is not on the Record.
func TestAHandoffNobodyCanOpenIsToldOnlyOnceItIsOnTheRecord(t *testing.T) {
	unopenable := recGrants(0)
	unopenable.Unopenable = &recorder.HandoffUnopenable{Mode: modes.Read, Raised: true}
	r := escalateDisposition(t, 1)
	for name, c := range map[string]struct {
		res  recorder.Result
		tx   *recTx
		want recTold
	}{
		"nobody can open it":      {unopenable, &recTx{}, recTold{r.TenantID + " " + string(unopenable.Record.DecisionId) + " READ true"}},
		"it can be opened":        {recGrants(0), &recTx{}, nil},
		"the commit did not hold": {unopenable, &recTx{commitErr: errors.New("synthetic")}, nil},
	} {
		var told recTold
		a := recAdapter(t, &recBegin{tx: c.tx}, newRecFacts(), &recWriter{res: c.res})
		a.unopenable = &told
		_, err := a.Record(recCtx(t), r)
		if (err != nil) != (c.tx.commitErr != nil) || !slices.Equal(told, c.want) {
			t.Errorf("%s: %v, told %q, want %q", name, err, told, c.want)
		}
	}
}
