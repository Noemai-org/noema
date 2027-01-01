package candidates_api_test

// A1108 (INV-14, AGENT-04): the reader fills a field because of its role, never because of its name. All data is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/candidates_api"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields/fieldstest"
)

// renamed is the test table with every key replaced by one no pack uses.
func renamed(t *testing.T) candidatefields.Table {
	t.Helper()
	pack := fieldstest.Pack
	for i, key := range []string{"amount_minor", "currency", "occurred_at", "counterparty_ordinal", "counterparty", "direction", "account_last4"} {
		pack = strings.ReplaceAll(pack, `"`+key+`"`, `"x`+string(rune('a'+i))+`"`)
	}
	tb, err := candidatefields.Parse([]byte(pack))
	if err != nil {
		t.Fatal(err)
	}
	return tb
}

func TestTheReaderFillsTheFieldsByRoleWhateverTheyAreCalled(t *testing.T) {
	r, err := candidates_api.New(candidates_api.Config{Source: via(world()), SourceID: tSource, Matcher: &tokenMatcher{}, ReadTimeout: time.Second, ResourceKind: tKind, Fields: renamed(t)})
	if err != nil {
		t.Fatal(err)
	}
	req := fieldstest.Request(request())
	req.Filters = map[string]contracts.CandidatesRequestV2Filter{"xc": req.Filters["occurred_at"]}
	res, err := r.Read(context.Background(), req)
	if err != nil || len(res.Candidates) != 3 {
		t.Fatalf("read: %d candidates, %v", len(res.Candidates), err)
	}
	var keys []string
	for _, a := range res.Candidates[0].Attributes {
		keys = append(keys, string(a.Key))
	}
	sort.Strings(keys)
	if got := strings.Join(keys, ","); got != "xa,xb,xd,xf,xg" {
		t.Fatalf("attribute keys = %s, want the renamed table's filled fields", got)
	}
}

// A filter the reader cannot apply is a refusal before the source is asked: ignoring it would answer a wider question than was asked.
func TestAFilterTheReaderCannotApplyIsRefused(t *testing.T) {
	window := fieldstest.Request(request()).Filters["occurred_at"]
	text := contracts.CandidatesRequestV2Filter(`{"kind":"TEXT","text":"x"}`)
	for name, filters := range map[string]map[string]contracts.CandidatesRequestV2Filter{
		"a field the pack has not":       {"occurred_at": window, "colour": text},
		"a kind the field does not take": {"occurred_at": window, "amount_minor": text},
		"a field with no filter":         {"occurred_at": window, "account_last4": text},
		"a window on another field":      {"counterparty": window},
		"no window":                      {"counterparty": text},
	} {
		s := world()
		req := fieldstest.Request(request())
		req.Filters = filters
		if _, err := reader(t, s).r.Read(context.Background(), req); !errors.Is(err, candidates_api.ErrRequest) || len(s.got) != 0 {
			t.Errorf("%s: err %v, source calls %d", name, err, len(s.got))
		}
	}
}

// An equality filter holds the answer to the value asked for.
func TestAnEqualityFilterKeepsOnlyTheRowsWithThatValue(t *testing.T) {
	s := world()
	s.rows[tTenant+"|"+tPrincipal][0].Direction = "INCOMING"
	req := fieldstest.Request(request())
	req.Filters["direction"] = contracts.CandidatesRequestV2Filter(`{"kind":"EQUALS","value":"INCOMING"}`)
	res, err := reader(t, s).r.Read(context.Background(), req)
	if err != nil || len(res.Candidates) != 1 {
		raw, _ := json.Marshal(res)
		t.Fatalf("%v: %s", err, raw)
	}
}

// Codex P2 on noema#1467 (reader.go:264), REQ-AMB-002: an equality value outside the pack's closed set for the field is a refused request, never a complete empty answer, and nothing is read.
func TestAnEqualityValueOutsideThePacksValueSetIsRefusedNotAnEmptyAnswer(t *testing.T) {
	for _, value := range []string{"SIDEWAYS", "incoming", ""} {
		s := world()
		req := fieldstest.Request(request())
		req.Filters["direction"] = contracts.CandidatesRequestV2Filter(`{"kind":"EQUALS","value":"` + value + `"}`)
		if _, err := reader(t, s).r.Read(context.Background(), req); !errors.Is(err, candidates_api.ErrRequest) || len(s.got) != 0 {
			t.Errorf("value %q: err %v, source calls %d", value, err, len(s.got))
		}
	}
}

// A pack may declare a filter on a field whose role the reader has no way to filter by. Asking with it is refused, not skipped (A1153: this case catches that fault).
func TestADeclaredFilterTheReaderHasNoWayToApplyIsRefused(t *testing.T) {
	const bare = `{"key":"account_last4","value_type":"STRING","source_role":"CONTAINER_SUFFIX"}`
	pack := strings.Replace(fieldstest.Pack, bare, `{"key":"account_last4","value_type":"STRING","filter":"EQUALS","source_role":"CONTAINER_SUFFIX"}`, 1)
	tb, err := candidatefields.Parse([]byte(pack))
	if err != nil || pack == fieldstest.Pack {
		t.Fatalf("the table: %v", err)
	}
	s := world()
	r, err := candidates_api.New(candidates_api.Config{Source: via(s), SourceID: tSource, Matcher: &tokenMatcher{}, ReadTimeout: time.Second, ResourceKind: tKind, Fields: tb})
	if err != nil {
		t.Fatal(err)
	}
	req := fieldstest.Request(request())
	req.Filters["account_last4"] = contracts.CandidatesRequestV2Filter(`{"kind":"EQUALS","value":"4321"}`)
	if _, err := r.Read(context.Background(), req); !errors.Is(err, candidates_api.ErrRequest) || len(s.got) != 0 {
		t.Errorf("err %v, source calls %d", err, len(s.got))
	}
}
