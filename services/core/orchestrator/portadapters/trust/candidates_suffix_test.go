package trustport_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields/fieldstest"
)

// cdSuffixes is the world with the other party's last four digits on some of its rows, and a labeller that shows them.
type cdSuffixes struct {
	*cdWorld
	of map[string]string // candidate id to value
}

func (s cdSuffixes) Read(ctx context.Context, req contracts.CandidatesRequestV2) (contracts.CandidatesResponseV3, error) {
	out, err := s.cdWorld.Read(ctx, req)
	for i, c := range out.Candidates {
		if v := s.of[c.CandidateId]; v != "" {
			out.Candidates[i].Attributes = append(c.Attributes, contracts.CandidatesResponseV3Attribute{Key: "xz", ValueType: contracts.CandidatesResponseV3AttributeValueTypeSTRING, Value: contracts.CandidatesResponseV3AttributeValue(`"` + v + `"`)})
		}
	}
	return out, err
}

func (s cdSuffixes) Label(c contracts.CandidatesResponseV3Candidate) (trustport.CandidateLabel, error) {
	v, ok := candidatefields.Text(c, "xz")
	if !ok {
		v = "none"
	}
	return trustport.CandidateLabel{Display: "to " + v, Attrs: map[string]string{}}, nil
}

// AMB-03 (REQ-AMB-004): a value some offered candidate lacks is in no candidate's label, so an option never looks different only because the source said less about it. A row below the pack's floor is
// not offered, and what it lacks takes nothing away.
func TestAMB03AValueIsShownOnlyWhenEveryOfferedCandidateHasIt(t *testing.T) {
	table, err := candidatefields.Parse([]byte(strings.Replace(fieldstest.Pack, `"candidate_features":[`, `"candidate_features":[{"key":"xz","value_type":"STRING","source_role":"PARTY_CONTAINER_SUFFIX"},`, 1)))
	if err != nil {
		t.Fatalf("a pack that binds the role: %v", err)
	}
	for name, c := range map[string]struct {
		of     map[string]string
		belowB bool
		want   string
	}{
		"both have it":                       {map[string]string{"cand_aliceA": "3334", "cand_aliceB": "4594"}, false, "to 3334, to 4594"},
		"one lacks it":                       {map[string]string{"cand_aliceA": "3334"}, false, "to none, to none"},
		"none has it":                        {nil, false, "to none, to none"},
		"the one that lacks it is not asked": {map[string]string{"cand_aliceA": "3334"}, true, "to 3334, to none"},
	} {
		r := newCdRig(t)
		r.node.Fields = table
		r.ranker.score = func(row contracts.CandidatesResponseV2Candidate) int64 {
			if c.belowB && row.CandidateId == "cand_aliceB" {
				return r.node.Disambiguation.Floor - 1
			}
			return r.node.Disambiguation.Floor
		}
		w := cdSuffixes{r.world, c.of}
		a, err := trustport.NewCandidates(trustport.CandidatesConfig{TenantID: cdTenant, Intents: r.intent, Reader: w, Ranker: r.ranker, Labeller: w, Nodes: map[string]trustport.CandidateNode{cdNode: r.node}})
		if err != nil {
			t.Fatal(err)
		}
		tc, err := a.ScopedCandidates(cdCtx(t), cdTenant, cdAlice, cdAdmitted(cdAlice))
		if err != nil || len(tc.Ranked) != 2 {
			t.Fatalf("%s: %+v, %v", name, tc, err)
		}
		if got := tc.Ranked[0].Display + ", " + tc.Ranked[1].Display; got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}
