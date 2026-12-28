package trustport_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields/fieldstest"
)

// ubWorld answers the windowless read with the first n rows it was given, for any scope, and records what it was asked.
type ubWorld struct {
	*cdWorld
	asked []contracts.CandidatesRequestV3
	n     int
}

func (w *ubWorld) ReadUnbounded(_ context.Context, req contracts.CandidatesRequestV3) (contracts.CandidatesResponseV3, error) {
	w.asked = append(w.asked, req)
	out := contracts.CandidatesResponseV2{SchemaVersion: "1.0", TenantId: req.TenantId, CorrelationId: req.CorrelationId, Candidates: []contracts.CandidatesResponseV2Candidate{}}
	for i := 0; i < w.n; i++ {
		out.Candidates = append(out.Candidates, cdCand(fmt.Sprintf("cand_row%02d", i), fmt.Sprintf("TX%02d", i), cdAmountBase, "2020-01-01T00:00:00Z"))
	}
	return fieldstest.Answer(out), nil
}

func ubAdapter(t *testing.T, maxRaw, rows int) (trustport.Candidates, *ubWorld) {
	t.Helper()
	r := newCdRig(t)
	r.node.Unbounded, r.node.TimeSlot, r.node.TimeToleranceSeconds, r.node.AmountSlot, r.node.PartySlot, r.node.MaxRaw = true, "", 0, "", "", maxRaw
	slots := cdSlots()
	delete(slots, "when")
	r.intent.docs[fmt.Sprintf("%s@%d", cdIntentID, cdIntentVer)] = cdStored(cdAlice, slots)
	w := &ubWorld{cdWorld: r.world, n: rows}
	c, err := trustport.NewCandidates(trustport.CandidatesConfig{TenantID: cdTenant, Intents: r.intent, Reader: w, Ranker: r.ranker, Labeller: r.label, Nodes: map[string]trustport.CandidateNode{cdNode: r.node}})
	if err != nil {
		t.Fatalf("NewCandidates: %v", err)
	}
	return c, w
}

// A1187(3), INV-11, INV-12: the windowless search is asked as the session's tenant and principal, with no window.
func TestAWindowlessSearchIsTheSessionsTenantAndPrincipalOnly(t *testing.T) {
	c, w := ubAdapter(t, 20, 2)
	got, err := c.ScopedCandidates(cdCtx(t), cdTenant, cdAlice, cdAdmitted(cdAlice))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Ranked) != 2 || len(w.asked) != 1 || len(w.reqs) != 0 {
		t.Fatalf("%d candidates, %d windowless reads, %d windowed reads", len(got.Ranked), len(w.asked), len(w.reqs))
	}
	if q := w.asked[0]; string(q.TenantId) != cdTenant || string(q.PrincipalRef) != cdAlice || len(q.Filters) != 0 || q.SchemaVersion != "3.0" {
		t.Errorf("request %+v", q)
	}
	if _, err := c.ScopedCandidates(cdCtx(t), cdOtherTen, cdAlice, cdAdmitted(cdAlice)); !errors.Is(err, trustport.ErrCandidatesTenant) || len(w.asked) != 1 {
		t.Errorf("another tenant: %v, %d reads", err, len(w.asked))
	}
}

// A1187(3): a windowless result that reaches the cap is incomplete. It is refused whole, so it can never be taken for the single match, even when the cap is one.
func TestAWindowlessResultAtTheCapIsIncompleteAndNeverASingleMatch(t *testing.T) {
	for _, bound := range []int{1, 3} {
		c, _ := ubAdapter(t, bound, bound)
		got, err := c.ScopedCandidates(cdCtx(t), cdTenant, cdAlice, cdAdmitted(cdAlice))
		if !errors.Is(err, trustport.ErrCandidatesIncomplete) || len(got.Ranked) != 0 {
			t.Errorf("cap %d: %d candidates, %v", bound, len(got.Ranked), err)
		}
	}
	c, _ := ubAdapter(t, 3, 2)
	if got, err := c.ScopedCandidates(cdCtx(t), cdTenant, cdAlice, cdAdmitted(cdAlice)); err != nil || len(got.Ranked) != 2 {
		t.Errorf("below the cap: %d candidates, %v", len(got.Ranked), err)
	}
}

// A1184: a windowless node needs a reader that can search without a window.
func TestAWindowlessNodeNeedsAWindowlessReader(t *testing.T) {
	r := newCdRig(t)
	r.node.Unbounded, r.node.TimeSlot, r.node.TimeToleranceSeconds = true, "", 0
	_, err := trustport.NewCandidates(trustport.CandidatesConfig{TenantID: cdTenant, Intents: r.intent, Reader: r.world, Ranker: r.ranker, Labeller: r.label, Nodes: map[string]trustport.CandidateNode{cdNode: r.node}})
	if !errors.Is(err, trustport.ErrConfig) {
		t.Errorf("built: %v", err)
	}
}
