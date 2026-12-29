package candidates_api_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/finread"
	"github.com/Noemai-org/noema/services/core/evidence/candidates_api"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields/fieldstest"
)

// suffixed reads rows of one name, newest first, each with the other party's last four digits the source stated ("" when it did not), and gives each answer's ordinal and value.
func suffixed(t *testing.T, bound bool, rows ...string) (ordinals, values string) {
	t.Helper()
	pack := fieldstest.Pack
	if bound {
		pack = strings.Replace(pack, `"candidate_features":[`, `"candidate_features":[{"key":"xz","value_type":"STRING","source_role":"PARTY_CONTAINER_SUFFIX"},`, 1)
	}
	table, err := candidatefields.Parse([]byte(pack))
	if err != nil {
		t.Fatalf("a pack that binds the role: %v", err)
	}
	s := &source{rows: map[string][]finread.Candidate{}}
	for i, r := range rows {
		name, suffix, _ := strings.Cut(r, "/")
		c := row(fmt.Sprintf("txn_synth%04d", i), fmt.Sprintf("2026-11-01T09:%02d:00Z", 50-i), 500000)
		c.Counterparty, c.CounterpartySuffix = name, suffix
		s.rows[tTenant+"|"+tPrincipal] = append(s.rows[tTenant+"|"+tPrincipal], c)
	}
	r, err := candidates_api.New(candidates_api.Config{Source: via(s), SourceID: tSource, Matcher: &tokenMatcher{}, ReadTimeout: time.Second, ResourceKind: tKind, Fields: table})
	if err != nil {
		t.Fatal(err)
	}
	res, err := r.Read(context.Background(), fieldstest.Request(request()))
	if err != nil || len(res.Candidates) != len(rows) {
		t.Fatalf("%d candidates, %v", len(res.Candidates), err)
	}
	var o, v []string
	for _, c := range res.Candidates {
		n, _ := candidatefields.Text(c, "counterparty_ordinal")
		x, ok := candidatefields.Text(c, "xz")
		if !ok {
			x = "-"
		}
		o, v = append(o, n), append(v, x)
	}
	return strings.Join(o, " "), strings.Join(v, " ")
}

// AMB-03 (REQ-AMB-004): two recipients of one name are two recipients when the source tells them apart, whether or not the pack shows how. Where it cannot, they keep one number.
func TestAMB03TwoRecipientsOfOneNameAreNumberedApartWhenTheSourceTellsThemApart(t *testing.T) {
	for name, c := range map[string]struct {
		rows []string
		want string
	}{
		"two accounts":                     {[]string{"Ada Obi/3334", "ada  obi/4594", "Ada Obi/3334"}, "1 2 1"},
		"no account stated":                {[]string{"Ada Obi", "ada obi", "Bola Ade"}, "1 1 2"},
		"one of two stated":                {[]string{"Ada Obi/3334", "Ada Obi"}, "1 1"},
		"one of two stated, the older one": {[]string{"Ada Obi", "Ada Obi/3334"}, "1 1"},
		"two stated and one not":           {[]string{"Ada Obi", "Ada Obi/3334", "Ada Obi/4594", "Ada Obi"}, "1 1 2 1"},
		"two names, one suffix":            {[]string{"Ada Obi/3334", "Bola Ade/3334"}, "1 2"},
	} {
		for _, bound := range []bool{false, true} {
			if got, _ := suffixed(t, bound, c.rows...); got != c.want {
				t.Errorf("%s (bound %v): %s, want %s", name, bound, got, c.want)
			}
		}
	}
}

// AMB-03 (AGENT-13): the value is in the answer only when the pack binds the role and the source stated it. It is never the principal's own account, whose suffix is 1234 here.
func TestAMB03TheOtherPartysSuffixIsAnAttributeOnlyWhenItIsBoundAndStated(t *testing.T) {
	if _, got := suffixed(t, true, "Ada Obi/3334", "Ada Obi"); got != "3334 -" {
		t.Errorf("bound: %s", got)
	}
	if _, got := suffixed(t, false, "Ada Obi/3334", "Ada Obi"); got != "- -" {
		t.Errorf("not bound: %s", got)
	}
}
