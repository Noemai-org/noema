package intakeadapters

// A1047 (REQ-AG-001; INV-03, INV-19): the runnable facts take the continuation's own facts from the question, ask the policy's source for the rest and refuse what it cannot read. SYNTHETIC.

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

type srcFake struct {
	need FactNeed
	set  FactSet
	err  error
}

func (s *srcFake) PolicyFacts(_ context.Context, _ intake.PolicyQuery, n FactNeed) (FactSet, error) {
	s.need = n
	return s.set, s.err
}

func rfPack(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../../../packs/fintech_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestTheCaseIdComesFromTheQuestionAndTheCaseRowsFromTheSource(t *testing.T) {
	src := &srcFake{set: FactSet{Entities: map[string][]predicate.Row{"case": {}}}}
	r, err := NewRunnableFacts(rfPack(t), func(context.Context, string, string) ([]string, error) {
		return []string{"exists(case where case.id == case_id)"}, nil
	}, src)
	if err != nil {
		t.Fatal(err)
	}
	f, err := r.FactsOf(context.Background(), intake.RunnableQuery{TenantID: "ten_aa", IntentNode: "n", Facts: map[string]string{"case_id": "c1"}})
	if err != nil {
		t.Fatal(err)
	}
	if v := f.Env().Variables["case_id"]; v.S != "c1" {
		t.Errorf("case_id %+v", v)
	}
	if len(src.need.Variables) != 0 || len(src.need.Entities) != 1 || src.need.Entities[0] != "case" {
		t.Errorf("need %+v; want the case entity only", src.need)
	}
}

func TestAnEntityTheSourceCannotReadRefusesTheQuestion(t *testing.T) {
	src := &srcFake{err: errors.New("no source")}
	r, _ := NewRunnableFacts(rfPack(t), func(context.Context, string, string) ([]string, error) {
		return []string{"exists(case where case.id == case_id)"}, nil
	}, src)
	if _, err := r.FactsOf(context.Background(), intake.RunnableQuery{TenantID: "ten_aa", IntentNode: "n", Facts: map[string]string{"case_id": "c1"}}); err == nil {
		t.Error("an unreadable entity gave facts")
	}
}
