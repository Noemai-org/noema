package main

import (
	"context"
	"encoding/json"
	"os"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// fzItem is one evidence item of a case: the source that gives it and what it says.
type fzItem struct {
	Source  string         `json:"source"`
	Payload map[string]any `json:"payload"`
}

// fzPack is the pack-bound half of these tests, read from testdata so that no pack name is written in Go (INV-14, A1051).
var fzPack = func() (s struct {
	PackVersion           string              `json:"pack_version"`
	Target                string              `json:"target"`
	Capability            string              `json:"capability"`
	IntentNode            string              `json:"intent_node"`
	Policy                string              `json:"policy"`
	PolicyRule            string              `json:"policy_rule"`
	FreshnessSource       string              `json:"freshness_source"`
	Cases                 map[string][]fzItem `json:"cases"`
	ContradictionLabel    string              `json:"contradiction_label"`
	ContradictionEvidence []string            `json:"contradiction_evidence"`
	Compensated           []struct {
		ID     string         `json:"id"`
		Source string         `json:"source"`
		Entity string         `json:"entity"`
		Fields map[string]any `json:"fields"`
	} `json:"compensated"`
	CompensationCause string `json:"compensation_cause"`
}) {
	raw, err := os.ReadFile("testdata/freeze_scenario.json")
	if err != nil {
		panic(err)
	}
	if err := json.Unmarshal(raw, &s); err != nil || len(s.Cases) != 3 || len(s.Compensated) != 2 || len(s.ContradictionEvidence) != 2 || s.ContradictionLabel == "" || s.CompensationCause == "" || s.Target == "" {
		panic("testdata/freeze_scenario.json does not hold the scenario")
	}
	return s
}()

// fzCompensated answers with the real rule set's confirmed compensation. The pack's evidence mapping feeds no entity for one yet, so the scenario's evidence rows are given to the rule set directly.
type fzCompensated struct{ rs *reconcile.RuleSet }

func (f fzCompensated) Reconcile(context.Context, string, string) (intake.Reconciliation, error) {
	at, until := fzNow.Add(-10*time.Minute).Unix(), fzNow.Add(5*time.Minute).Unix()
	var rows []reconcile.Evidence
	for _, c := range fzPack.Compensated {
		fields := map[string]predicate.Value{}
		for name, v := range c.Fields {
			switch v := v.(type) {
			case string:
				fields[name] = predicate.Enum(v)
			case bool:
				fields[name] = predicate.Bool(v)
			default:
				panic("a field of the scenario is neither text nor a boolean")
			}
		}
		rows = append(rows, reconcile.Evidence{ID: c.ID, Source: c.Source, Entity: c.Entity, Status: reconcile.Known, EffectiveAt: at, ExpiresAt: until, Required: true, Fields: fields})
	}
	res, err := reconcile.Reconcile(f.rs, rows, fzNow.Unix())
	return intake.Reconciliation{Classification: res.Classification, FactStatus: "KNOWN", FreezeBasis: reconcile.NewFreezeBasis(f.rs.ID(), res)}, err
}
