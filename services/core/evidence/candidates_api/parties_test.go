package candidates_api_test

// A1108, A676, REQ-AMB-002: whether the principal has dealt with a party before comes from a source of its own. The name goes into it and never comes out. All data is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/candidates_api"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields/fieldstest"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

type partiesFake struct {
	known  string
	err    error
	scopes []sourceread.Scope
}

func (p *partiesFake) Known(_ context.Context, scope sourceread.Scope, name string) (bool, error) {
	p.scopes = append(p.scopes, scope)
	return name == p.known, p.err
}

func partyTable(t *testing.T) candidatefields.Table {
	t.Helper()
	const at = `{"key":"counterparty_ordinal"`
	pack := strings.Replace(fieldstest.Pack, at, `{"key":"known_party","value_type":"BOOLEAN","source_role":"PARTY_KNOWN"},`+at, 1)
	tb, err := candidatefields.Parse([]byte(pack))
	if err != nil {
		t.Fatal(err)
	}
	return tb
}

func partyReader(t *testing.T, s *source, p candidates_api.PartyHistory) candidates_api.Reader {
	t.Helper()
	r, err := candidates_api.New(candidates_api.Config{Source: via(s), SourceID: tSource, Matcher: &tokenMatcher{}, ReadTimeout: time.Second, ResourceKind: tKind, Fields: partyTable(t), Parties: p})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func knownValues(res contracts.CandidatesResponseV3) (yes, no, absent int) {
	for _, c := range res.Candidates {
		a, ok := candidatefields.Attribute(c, "known_party")
		switch {
		case !ok:
			absent++
		case a.ValueType == contracts.CandidatesResponseV3AttributeValueTypeBOOLEAN && string(a.Value) == "true":
			yes++
		case a.ValueType == contracts.CandidatesResponseV3AttributeValueTypeBOOLEAN && string(a.Value) == "false":
			no++
		}
	}
	return yes, no, absent
}

func TestEachCandidateSaysWhetherItsPartyIsKnown(t *testing.T) {
	s := world()
	name := s.rows[tTenant+"|"+tPrincipal][0].Counterparty
	s.rows[tTenant+"|"+tPrincipal][1].Counterparty = "Synthetic Other Party"
	want := 0
	for _, row := range s.rows[tTenant+"|"+tPrincipal] {
		if row.Counterparty == name {
			want++
		}
	}
	p := &partiesFake{known: name}
	res, err := partyReader(t, s, p).Read(context.Background(), fieldstest.Request(request()))
	if err != nil {
		t.Fatal(err)
	}
	if yes, no, absent := knownValues(res); yes != want || no != len(res.Candidates)-want || absent != 0 {
		t.Errorf("yes %d no %d absent %d, want %d known of %d", yes, no, absent, want, len(res.Candidates))
	}
	for _, scope := range p.scopes {
		if scope.TenantID != tTenant || scope.PrincipalID != tPrincipal {
			t.Errorf("asked as %+v", scope)
		}
	}
	if raw, _ := json.Marshal(res); strings.Contains(strings.ToLower(string(raw)), strings.ToLower(name)) {
		t.Errorf("the answer holds the party's name")
	}
}

func TestWithNoSourceOfThatFactTheFieldIsLeftOut(t *testing.T) {
	res, err := partyReader(t, world(), nil).Read(context.Background(), fieldstest.Request(request()))
	if err != nil || len(res.Candidates) == 0 {
		t.Fatalf("%d candidates, %v", len(res.Candidates), err)
	}
	if yes, no, _ := knownValues(res); yes != 0 || no != 0 {
		t.Errorf("a value with no source: yes %d no %d", yes, no)
	}
}

func TestAFailingSourceRefusesTheWholeAnswerAndNamesNothing(t *testing.T) {
	s := world()
	name := s.rows[tTenant+"|"+tPrincipal][0].Counterparty
	res, err := partyReader(t, s, &partiesFake{err: errors.New("no history for " + name)}).Read(context.Background(), fieldstest.Request(request()))
	if !errors.Is(err, candidates_api.ErrRead) || len(res.Candidates) != 0 {
		t.Fatalf("%d candidates, %v", len(res.Candidates), err)
	}
	if strings.Contains(err.Error(), name) || errors.Unwrap(err) != nil {
		t.Errorf("the refusal carries the source's own text")
	}
}
