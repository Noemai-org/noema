package main

// RES-03 (REQ-RES-003, INV-14): each pack's advice reaches the facts of that pack's own outcomes when the pack is answered by a source of the tenant's set (A1649). Before, only the configured
// pack's advice was read, and the advice of any other pack of the set was dropped with no error. The packs are the files on main; the rows are SYNTHETIC.

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/factsource/rowreader"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

func TestRESTheAdviceOfEveryPackOfTheSetReachesTheFactsOfItsOwnOutcomes(t *testing.T) {
	set := explainerRealSet(t)
	advised := 0
	for _, l := range set.Loaded() {
		raw, _ := set.Member(l.Ref, "pack")
		advice, _ := adviceOfPack(raw)
		_, outcomes := packIdentity(raw)
		var doc struct {
			Outcomes []struct {
				ID string `json:"outcome_id"`
			} `json:"outcome_definitions"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil || len(outcomes) == 0 {
			t.Fatalf("%s: outcomes %v, %v", l.Ref, outcomes, err)
		}
		for class, codes := range advice {
			advised++
			if got := adviceFromSet(t, set, doc.Outcomes[0].ID, class); !reflect.DeepEqual(got, codes) {
				t.Errorf("%s, %s: the facts carry the advice %v; want the pack's %v", l.Ref, class, got, codes)
			}
		}
	}
	if advised == 0 {
		t.Fatal("no pack of the set lists an advice, so this test proves nothing")
	}
}

// adviceFromSet is the advice in the facts of a decision of the class whose outcome is the pack's, asked of the sources extraSources builds.
func adviceFromSet(t *testing.T, set packset.Set, outcome, class string) []string {
	t.Helper()
	zone, err := time.LoadLocation("Africa/Lagos")
	if err != nil {
		t.Fatal(err)
	}
	rows := acctRows("ACHIEVED")
	rows.Classification, rows.Executions[0].OutcomeID = class, outcome
	base := rowreader.Config{Label: "SYNTHETIC", CaseCapability: "syn.cap.case", Locales: []string{"en-NG"}}
	srcs, err := extraSources(map[string]packset.Set{"ten_aa": set}, "syn", "en-NG", zone, base, rowsFake{rows: rows}, localeFake{}, clock.NewManual(time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}

	f, err := routedFacts(srcs).Facts(context.Background(), explanation.Subject{TenantID: "ten_aa", PrincipalID: "usr_01"}, "dec_01")
	if err != nil {
		t.Fatalf("%s: %v", outcome, err)
	}
	return f.Advice
}

// REQ-RES-003, INV-16: an advice list that cannot be read stops the composition. Before, it was taken for a pack with no advice, and an answer went out without the words the pack had for it.
func TestRESAnAdviceListThatCannotBeReadIsAnErrorAndNotNoAdvice(t *testing.T) {
	for name, raw := range map[string]string{"a text for the codes": `{"explanation_advice":{"PARTIAL":"X"}}`, "a list for the map": `{"explanation_advice":["X"]}`, "not a document": `{"explanation_advice"`} {
		if advice, err := adviceOfPack([]byte(raw)); err == nil || advice != nil {
			t.Errorf("%s: %v, %v; want an error", name, advice, err)
		}
	}
	if advice, err := adviceOfPack([]byte(`{}`)); err != nil || len(advice) != 0 {
		t.Errorf("a pack that lists none: %v, %v", advice, err)
	}
}
