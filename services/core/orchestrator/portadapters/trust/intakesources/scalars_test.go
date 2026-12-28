package intakesources_test

// Proves that a rule can read one field of the sealed row of an evidence entity as the variable `<entity>.<field>` (A1391, A1392; REQ-TRU-004, REQ-TRU-005; INV-16, INV-19, INV-14).
// The reader is given the entities it serves; every other dotted variable stays refused by name. A field the row does not give is null, never a guess; an item that is missing, not
// KNOWN, doubled or not the sealed payload is an error and no answer. Fakes only: no database. Everything here is SYNTHETIC (AGENT-25).

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/intakesources"
	"github.com/Noemai-org/noema/services/core/trust/intakeadapters"
	"github.com/Noemai-org/noema/services/core/trust/reconcile/mapping"
)

const (
	scalarTenant = "ten_scalar1"
	scalarSource = "syn.src.system"
	scalarScope  = "syn.row:"
)

type scalarItems struct{ items []intakesources.SnapshotItem }

func (s scalarItems) Items(context.Context, string, string) ([]intakesources.SnapshotItem, error) {
	return s.items, nil
}

type scalarStore map[string][]byte

func (s scalarStore) Read(_ context.Context, _ string, ref string) ([]byte, error) {
	if b, ok := s[ref]; ok {
		return b, nil
	}
	return nil, errors.New("no such payload")
}

type scalarNoList struct{}

func (scalarNoList) ListRows(string, string, map[string]any) ([]predicate.Row, error) {
	return nil, mapping.ErrNoSuchList
}

// scalarRows reads the field `kind` of the payload's member `kind` as an enum, the way a mapping row does; a payload with no such member gives a row with no field.
type scalarRows struct{ entity string }

func (r scalarRows) Rows(source string, payload map[string]any) ([]mapping.Row, error) {
	if source != scalarSource {
		return nil, nil
	}
	row := mapping.Row{Entity: r.entity, Fields: map[string]predicate.Value{}}
	if k, ok := payload["kind"].(string); ok && (k == "ONE" || k == "TWO") {
		row.Fields["kind"] = predicate.Enum(k)
	}
	return []mapping.Row{row}, nil
}

type scalarLogins struct{}

func (scalarLogins) For(string) (intakesources.Querier, error) {
	return nil, errors.New("no database in this test")
}

func scalarWorld(t *testing.T, status string, payload map[string]any, extra ...intakesources.SnapshotItem) *intakesources.Facts {
	t.Helper()
	return scalarWorldOf(t, scalarScope+"R1", status, payload, extra...)
}

func scalarWorldAt(t *testing.T, scope string, payload map[string]any) *intakesources.Facts {
	t.Helper()
	return scalarWorldOf(t, scope, "KNOWN", payload)
}

func scalarWorldOf(t *testing.T, scope, status string, payload map[string]any, extra ...intakesources.SnapshotItem) *intakesources.Facts {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	items := []intakesources.SnapshotItem{{EvidenceID: "evd_1", Source: scalarSource, ResourceScope: scope, Status: status, PayloadRef: "pay_1", PayloadHash: canonHash(t, payload)}}
	items = append(items, extra...)
	lists := intakesources.EvidenceLists{Mapping: scalarNoList{}, Rows: scalarRows{entity: "row"}, Items: scalarItems{items}, Payloads: scalarStore{"pay_1": raw},
		Screen: listCleanScreen{}, Correlation: listCorrelation, Alert: &listAlerts{}, Scalars: map[string]intakesources.ListSpec{"row": {Source: scalarSource, ScopePrefix: scalarScope}}}
	f, err := intakesources.NewFacts(scalarLogins{}, time.Second, intakesources.WithLists(lists))
	if err != nil {
		t.Fatalf("NewFacts: %v", err)
	}
	return f
}

func scalarNeed(names ...string) intakeadapters.FactNeed {
	return intakeadapters.FactNeed{Variables: names}
}

func scalarQuery() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

func TestFactsAScalarVariableIsTheFieldOfTheSealedRow(t *testing.T) {
	f := scalarWorld(t, "KNOWN", map[string]any{"kind": "ONE"})
	ctx, cancel := scalarQuery()
	defer cancel()
	q := listQuery(scalarTenant)
	got, err := f.PolicyFacts(ctx, q, scalarNeed("row.kind"))
	if err != nil {
		t.Fatalf("PolicyFacts: %v", err)
	}
	if v := got.Variables["row.kind"]; v != predicate.Enum("ONE") {
		t.Errorf("row.kind = %+v, want ONE", v)
	}
}

func TestFactsAFieldTheRowDoesNotGiveIsNullAndNotAGuess(t *testing.T) {
	f := scalarWorld(t, "KNOWN", map[string]any{"kind": "THREE"}) // a value the mapping does not list
	ctx, cancel := scalarQuery()
	defer cancel()
	got, err := f.PolicyFacts(ctx, listQuery(scalarTenant), scalarNeed("row.kind"))
	if err != nil {
		t.Fatalf("PolicyFacts: %v", err)
	}
	if v, ok := got.Variables["row.kind"]; !ok || !v.IsNull() {
		t.Errorf("row.kind = %+v (given %v), want a null that was read", v, ok)
	}
}

func TestFactsAScalarNeedsOneKnownItemOfTheSealedPayload(t *testing.T) {
	ok := map[string]any{"kind": "ONE"}
	for name, f := range map[string]*intakesources.Facts{
		"the item is UNKNOWN": scalarWorld(t, "UNKNOWN", ok),
		"the item is stale":   scalarWorld(t, "STALE", ok),
		"two items hold it":   scalarWorld(t, "KNOWN", ok, intakesources.SnapshotItem{EvidenceID: "evd_2", Source: scalarSource, ResourceScope: scalarScope + "R2", Status: "KNOWN", PayloadRef: "pay_1", PayloadHash: canonHash(t, ok)}),
		"no item holds it":    scalarWorldAt(t, "other.row:R1", ok),
	} {
		ctx, cancel := scalarQuery()
		got, err := f.PolicyFacts(ctx, listQuery(scalarTenant), scalarNeed("row.kind"))
		cancel()
		if err == nil || !errors.Is(err, intakesources.ErrListItem) {
			t.Errorf("%s: err = %v, want ErrListItem", name, err)
		}
		noAnswer(t, got)
	}
}

func TestFactsAPayloadThatIsNotTheSealedOneIsRefusedForAScalar(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{"kind": "TWO"})
	items := []intakesources.SnapshotItem{{EvidenceID: "evd_1", Source: scalarSource, ResourceScope: scalarScope + "R1", Status: "KNOWN", PayloadRef: "pay_1", PayloadHash: canonHash(t, map[string]any{"kind": "ONE"})}}
	lists := intakesources.EvidenceLists{Mapping: scalarNoList{}, Rows: scalarRows{entity: "row"}, Items: scalarItems{items}, Payloads: scalarStore{"pay_1": raw},
		Screen: listCleanScreen{}, Correlation: listCorrelation, Alert: &listAlerts{}, Scalars: map[string]intakesources.ListSpec{"row": {Source: scalarSource, ScopePrefix: scalarScope}}}
	g, err := intakesources.NewFacts(scalarLogins{}, time.Second, intakesources.WithLists(lists))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := scalarQuery()
	defer cancel()
	got, err := g.PolicyFacts(ctx, listQuery(scalarTenant), scalarNeed("row.kind"))
	if !errors.Is(err, intakesources.ErrListPayload) {
		t.Errorf("err = %v, want ErrListPayload", err)
	}
	noAnswer(t, got)
}

func TestFactsADottedVariableOfNoServedEntityIsRefusedByName(t *testing.T) {
	f := scalarWorld(t, "KNOWN", map[string]any{"kind": "ONE"})
	ctx, cancel := scalarQuery()
	defer cancel()
	for _, name := range []string{"other.kind", "row.", ".kind", "row.kind.deeper"} {
		got, err := f.PolicyFacts(ctx, listQuery(scalarTenant), scalarNeed(name))
		if !errors.Is(err, intakesources.ErrNoSource) {
			t.Errorf("%s: err = %v, want ErrNoSource", name, err)
		}
		noAnswer(t, got)
	}
}

func TestFactsWithNoScalarEntityRefuseADottedVariableByName(t *testing.T) {
	lists := intakesources.EvidenceLists{Mapping: scalarNoList{}, Items: scalarItems{}, Payloads: scalarStore{}, Screen: listCleanScreen{}, Correlation: listCorrelation, Alert: &listAlerts{},
		Entities: map[string]intakesources.ListSpec{"lst": {Source: scalarSource, ScopePrefix: "syn.lst:"}}}
	f, err := intakesources.NewFacts(scalarLogins{}, time.Second, intakesources.WithLists(lists))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := scalarQuery()
	defer cancel()
	got, err := f.PolicyFacts(ctx, listQuery(scalarTenant), scalarNeed("row.kind"))
	if !errors.Is(err, intakesources.ErrNoSource) {
		t.Errorf("err = %v, want ErrNoSource", err)
	}
	noAnswer(t, got)
}

func TestFactsScalarsNeedARowReader(t *testing.T) {
	lists := intakesources.EvidenceLists{Mapping: scalarNoList{}, Items: scalarItems{}, Payloads: scalarStore{}, Screen: listCleanScreen{}, Correlation: listCorrelation, Alert: &listAlerts{},
		Scalars: map[string]intakesources.ListSpec{"row": {Source: scalarSource, ScopePrefix: scalarScope}}}
	if _, err := intakesources.NewFacts(scalarLogins{}, time.Second, intakesources.WithLists(lists)); !errors.Is(err, intakesources.ErrConfig) {
		t.Errorf("err = %v, want ErrConfig for scalars with no row reader", err)
	}
}
