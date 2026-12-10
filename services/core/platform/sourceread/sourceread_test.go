package sourceread_test

// The generic source reader's own rules (EVD-07 A5; REQ-CTX-001, INV-12, INV-14). SYNTHETIC values only.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

func TestAScopeNeedsATenantAndAPrincipal(t *testing.T) { // INV-12
	if err := (sourceread.Scope{TenantID: "ten_aa", PrincipalID: "usr_ab12"}).Validate(); err != nil {
		t.Errorf("a whole scope: %v", err)
	}
	for name, s := range map[string]sourceread.Scope{"no tenant": {PrincipalID: "usr_ab12"}, "no principal": {TenantID: "ten_aa"}, "empty": {}} {
		if err := s.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestACandidateQueryTheSourceWouldHaveToGuessAboutIsInvalid(t *testing.T) {
	ok := sourceread.CandidateQuery{AccountRef: "acc_1", Limit: 10}
	if err := ok.Validate(); err != nil {
		t.Fatalf("a valid query: %v", err)
	}
	bad := map[string]sourceread.CandidateQuery{
		"no limit":        {AccountRef: "acc_1"},
		"limit over cap":  {AccountRef: "acc_1", Limit: sourceread.MaxCandidatePage + 1},
		"negative amount": {Limit: 1, AmountMinMinor: -1},
		"inverted range":  {Limit: 1, AmountMinMinor: 9, AmountMaxMinor: 5},
		"bad from":        {Limit: 1, From: "yesterday"},
		"window inverted": {Limit: 1, From: "2026-11-02T00:00:00Z", To: "2026-11-01T00:00:00Z"},
	}
	for name, q := range bad {
		err := q.Validate()
		var re *sourceread.ReadError
		if !errors.As(err, &re) || re.Failure != sourceread.ReadInvalid {
			t.Errorf("%s: %v, want an invalid read error", name, err)
		}
	}
}

func TestACandidateWithAMissingOrOffShapeFieldIsMalformed(t *testing.T) {
	ok := sourceread.Candidate{Ref: "TX1", AccountRef: "acc_1", Direction: sourceread.DirectionOutgoing, AmountMinor: 5, Currency: "NGN", OccurredAt: "2026-11-01T08:00:00Z"}
	if err := ok.Validate(); err != nil {
		t.Fatalf("a valid candidate: %v", err)
	}
	for name, mutate := range map[string]func(*sourceread.Candidate){
		"direction": func(c *sourceread.Candidate) { c.Direction = "SIDEWAYS" },
		"no ref":    func(c *sourceread.Candidate) { c.Ref = "" },
		"no amount": func(c *sourceread.Candidate) { c.AmountMinor = 0 },
		"bad time":  func(c *sourceread.Candidate) { c.OccurredAt = "soon" },
	} {
		c := ok
		mutate(&c)
		var re *sourceread.ReadError
		if err := c.Validate(); !errors.As(err, &re) || re.Failure != sourceread.ReadMalformed {
			t.Errorf("%s: %v, want a malformed read error", name, err)
		}
	}
}

func TestAnEmptyIncompletePageProvesNoAbsence(t *testing.T) { // PERD 34.4, EC-S11
	if (sourceread.CandidatePage{}).ProvesAbsence() || !(sourceread.CandidatePage{Complete: true}).ProvesAbsence() {
		t.Error("only an empty page marked complete proves absence")
	}
}
