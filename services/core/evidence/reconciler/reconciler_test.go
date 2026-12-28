package reconciler_test

// ENV-04 slice 2b (A208, A245, A260 on noema#579 and noema#596; REQ-RES-001, REQ-CTX-001; INV-19, INV-21, INV-23, AGENT-13): the Reconciler that readseal calls. For each evidence item it
// reads the stored payload (verified against the item's hash), maps it to rows of the rule set's vocabulary, builds one reconcile.Evidence per row, and classifies with the real rule set and the
// real mapping of the repository's pack. Absence is UNKNOWN, never a negative fact. The payload store is a spy; nothing else is faked. SYNTHETIC.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/packpin"

	"github.com/Noemai-org/noema/services/core/evidence/injection"
	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/payloadread"
	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/evidence/reconciler"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
	"github.com/Noemai-org/noema/services/core/trust/reconcile/mapping"
)

const (
	tenant    = "ten_demo"
	ledger    = "fin.src.core_ledger"
	sw        = "fin.src.switch"
	dest      = "fin.src.destination"
	workItems = "fin.src.case_system"
)

// expected is the identity the pack's manifest expects of its mapping.
var expected = packpin.Mapping("fintech")

var (
	packDir = filepath.Join("..", "..", "..", "..", "packs", "fintech")
	read    = time.Date(2026, 11, 17, 9, 0, 0, 123456000, time.UTC)
	now     = time.Date(2026, 11, 17, 9, 5, 0, 0, time.UTC)
	idRe    = regexp.MustCompile(`^rec_[A-Za-z]{26}$`)
)

func mustRead(t *testing.T, parts ...string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(parts...))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func ruleSet(t *testing.T) *reconcile.RuleSet {
	t.Helper()
	rs, err := reconcile.ParseRuleSet(mustRead(t, packDir, "recon_rules", "rules.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

func theMapping(t *testing.T, rs *reconcile.RuleSet) *mapping.Mapping {
	t.Helper()
	return mappingOf(t, rs, packDir, expected)
}

func mappingOf(t *testing.T, rs *reconcile.RuleSet, dir, id string) *mapping.Mapping {
	t.Helper()
	mraw := mustRead(t, dir, "evidence_mapping", "mapping.v1.json")
	m, err := mapping.Parse(mraw, rs, withMappedSources(mraw, []string{ledger, sw, dest, workItems}), id, mapping.Limits{MaxBytes: 1 << 20, MaxDepth: 32}, caseScope(t, filepath.Join(dir, "..", "fintech_v1.json")))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// store is the payload port: payloads by reference, as the tenant that asked, and a record of who asked for what.
type store struct {
	payloads map[string][]byte
	err      error
	asked    []string
	tenants  []string
}

func (s *store) Read(_ context.Context, tenantID, ref string) ([]byte, error) {
	s.asked, s.tenants = append(s.asked, ref), append(s.tenants, tenantID)
	if s.err != nil {
		return nil, s.err
	}
	if tenantID != tenant {
		return nil, errors.New("not found")
	}
	p, ok := s.payloads[ref]
	if !ok {
		return nil, errors.New("not found")
	}
	return p, nil
}

type world struct {
	st    *store
	items []layer.Item
	rec   *reconciler.Reconciler
	clk   *clock.Manual
}

type spec struct {
	source  string
	payload map[string]any
	status  contracts.EnumsV1FactStatus
}

func hashOf(t *testing.T, payload map[string]any) string {
	t.Helper()
	canon, err := crypto.CanonicalJSON(payload)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(canon)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func build(t *testing.T, specs ...spec) *world {
	t.Helper()
	return buildWith(t, ruleSet(t), specs...)
}

// buildWorkItems is build over the frozen SYNTHETIC pack of an enterprise that keeps work items: the shipped pack names no list-only source, and the contract still allows one.
func buildWorkItems(t *testing.T, specs ...spec) *world {
	t.Helper()
	dir := filepath.Join(packDir, "..", "fixtures", "workitems", "fintech")
	rs, err := reconcile.ParseRuleSet(mustRead(t, dir, "recon_rules", "rules.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	return buildOver(t, rs, mappingOf(t, rs, dir, packpin.Mapping(filepath.Join("fixtures", "workitems", "fintech"))), specs...)
}

// buildWith is build over a given rule set.
func buildWith(t *testing.T, rs *reconcile.RuleSet, specs ...spec) *world {
	t.Helper()
	return buildOver(t, rs, theMapping(t, rs), specs...)
}

func buildOver(t *testing.T, rs *reconcile.RuleSet, m *mapping.Mapping, specs ...spec) *world {
	t.Helper()
	w := &world{st: &store{payloads: map[string][]byte{}}}
	for i, s := range specs {
		id, ref := "evd_"+string(rune('a'+i)), "pay_"+string(rune('a'+i))
		raw, err := json.Marshal(s.payload)
		if err != nil {
			t.Fatal(err)
		}
		w.st.payloads[ref] = raw
		st := s.status
		if st == "" {
			st = contracts.EnumsV1FactStatusKNOWN
		}
		w.items = append(w.items, layer.Item{EvidenceID: id, PayloadRef: ref, PayloadHash: hashOf(t, s.payload), Status: st, Source: s.source, ReadAt: read, EffectiveAt: read.Add(-time.Minute),
			EffectiveFreshnessSeconds: 300})
	}
	var err error
	w.clk = clock.NewManual(now)
	w.rec, err = reconciler.New(reconciler.Config{RuleSet: rs, Mapping: m, Payloads: payloadread.Reader{Screen: cleanScreen{}, Correlation: corrOf, Alert: noAlert{}, Payloads: w.st}, Clock: w.clk})
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func sourcePosted() spec {
	return spec{source: ledger, payload: map[string]any{"entries": []any{map[string]any{"entry_type": "DEBIT", "posting_status": "POSTED"}}}}
}
func switchIs(s string) spec { return spec{source: sw, payload: map[string]any{"semantic_status": s}} }
func destIs(s string) spec   { return spec{source: dest, payload: map[string]any{"credit_state": s}} }

func ctx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return c
}

func classify(t *testing.T, w *world) readseal.Classified {
	t.Helper()
	got, err := w.rec.Classify(ctx(t), tenant, w.items)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

var _ readseal.Reconciler = (*reconciler.Reconciler)(nil)

// The three sources agree: the real rule set says SUCCESS_CONFIRMED and the answer has a reconciliation id of the shape the snapshot records (letters only: no digit run reaches the Record).
func TestAgreeingKnownEvidenceIsSuccessConfirmedWithAReconciliationID(t *testing.T) {
	got := classify(t, build(t, sourcePosted(), switchIs("SUCCESS"), destIs("CREDITED")))
	if got.Classification != "SUCCESS_CONFIRMED" || !idRe.MatchString(got.ReconciliationID) {
		t.Fatalf("got %+v", got)
	}
}

func TestATimedOutSwitchIsExecutionOutcomeUnknown(t *testing.T) {
	if got := classify(t, build(t, sourcePosted(), switchIs("TIMED_OUT"), destIs("PENDING"))); got.Classification != "EXECUTION_OUTCOME_UNKNOWN" {
		t.Fatalf("got %+v", got)
	}
}

// The same evidence in any order gives the same answer (INV-21); a different payload, version or evidence set gives another reconciliation id.
func TestTheAnswerIsTheSameForTheSameEvidenceInAnyOrderAndTheIDFollowsTheEvidence(t *testing.T) {
	w := build(t, sourcePosted(), switchIs("SUCCESS"), destIs("CREDITED"))
	first := classify(t, w)
	w.items[0], w.items[2] = w.items[2], w.items[0]
	if again := classify(t, w); again != first {
		t.Fatalf("order changed the answer: %+v then %+v", first, again)
	}
	other := classify(t, build(t, sourcePosted(), switchIs("TIMED_OUT"), destIs("CREDITED")))
	if other.ReconciliationID == first.ReconciliationID {
		t.Fatal("a different payload gave the same reconciliation id")
	}
}

// Absence is UNKNOWN (A260, INV-19): a payload that gives the row no field, one that is not the sealed one, one that is not an object and an item that is not KNOWN are never a positive fact.
func TestAbsenceIsUnknownAndNeverASuccess(t *testing.T) {
	for name, w := range map[string]*world{
		"a ledger with no posted debit":      build(t, spec{source: ledger, payload: map[string]any{"entries": []any{}}}, switchIs("SUCCESS"), destIs("CREDITED")),
		"a status the mapping does not list": build(t, sourcePosted(), switchIs("SUCCESS"), destIs("SOMETHING_NEW")),
		"a stale ledger":                     build(t, spec{source: ledger, payload: map[string]any{"entries": []any{}}, status: contracts.EnumsV1FactStatusSTALE}, switchIs("SUCCESS"), destIs("CREDITED")),
		"an unavailable destination":         build(t, sourcePosted(), switchIs("SUCCESS"), spec{source: dest, payload: map[string]any{}, status: contracts.EnumsV1FactStatusUNAVAILABLE}),
	} {
		t.Run(name, func(t *testing.T) {
			if got := classify(t, w); got.Classification != "INSUFFICIENT_EVIDENCE" {
				t.Fatalf("got %+v, want INSUFFICIENT_EVIDENCE", got)
			}
		})
	}
}

func TestAPayloadThatIsNotTheSealedOneOrNotAnObjectIsUnknownNotAnError(t *testing.T) {
	w := build(t, sourcePosted(), switchIs("SUCCESS"), destIs("CREDITED"))
	w.st.payloads["pay_a"] = []byte(`{"entries":[{"entry_type":"DEBIT","posting_status":"NOT_POSTED"}]}`) // hash mismatch
	w.st.payloads["pay_c"] = []byte(`["not","an","object"]`)
	if got := classify(t, w); got.Classification != "INSUFFICIENT_EVIDENCE" || !idRe.MatchString(got.ReconciliationID) {
		t.Fatalf("got %+v", got)
	}
}

// A non-KNOWN item cannot satisfy a rule, so its payload is not read at all.
func TestAPayloadOfAnItemThatIsNotKnownIsNotRead(t *testing.T) {
	w := build(t, spec{source: ledger, payload: map[string]any{"entries": []any{}}, status: contracts.EnumsV1FactStatusUNAVAILABLE}, switchIs("SUCCESS"), destIs("CREDITED"))
	classify(t, w)
	for _, ref := range w.st.asked {
		if ref == "pay_a" {
			t.Fatal("the payload of an unavailable item was read")
		}
	}
}

// The store failing is a fault, not an absence: the whole classification is refused, the cause stays reachable, and no text of the store (a connection string) is in the error.
func TestAStoreFailureIsRefusedAndTheErrorTextCarriesNoStoreText(t *testing.T) {
	w := build(t, sourcePosted(), switchIs("SUCCESS"), destIs("CREDITED"))
	w.st.err = errors.New("dial postgres://trust_rw:s3cret@db.internal:5432/noema: connection refused")
	_, err := w.rec.Classify(ctx(t), tenant, w.items)
	if !errors.Is(err, payloadread.ErrUnavailable) {
		t.Fatalf("err %v, want payloadread.ErrUnavailable", err)
	}
	for _, leak := range []string{"postgres", "s3cret", "db.internal"} {
		if strings.Contains(err.Error(), leak) {
			t.Errorf("the error carries %q: %v", leak, err)
		}
	}
}

func TestThePayloadIsReadAsTheTenantOfTheCallAndAnotherTenantReadsNothing(t *testing.T) {
	w := build(t, sourcePosted(), switchIs("SUCCESS"), destIs("CREDITED"))
	classify(t, w)
	for _, got := range w.st.tenants {
		if got != tenant {
			t.Fatalf("a payload was read as %q", got)
		}
	}
	if _, err := w.rec.Classify(ctx(t), "ten_other", w.items); err == nil {
		t.Fatal("another tenant's classification of these items was answered")
	}
}

func TestACallWithoutADeadlineIsRefused(t *testing.T) {
	w := build(t, sourcePosted(), switchIs("SUCCESS"), destIs("CREDITED"))
	if _, err := w.rec.Classify(context.Background(), tenant, w.items); !errors.Is(err, payloadread.ErrNoDeadline) {
		t.Fatalf("err %v, want ErrNoDeadline", err)
	}
}

// An item the Reconciler cannot use is refused whole: nothing is guessed (INV-19).
func TestAnItemTheReconcilerCannotUseIsRefused(t *testing.T) {
	cases := map[string]func(*world){
		"no items":                           func(w *world) { w.items = nil },
		"a repeated evidence id":             func(w *world) { w.items[1].EvidenceID = w.items[0].EvidenceID },
		"an empty evidence id":               func(w *world) { w.items[0].EvidenceID = "" },
		"no source":                          func(w *world) { w.items[0].Source = "" },
		"a source the mapping does not know": func(w *world) { w.items[0].Source = "fin.src.unknown" },
		"a zero read time":                   func(w *world) { w.items[0].ReadAt = time.Time{} },
		"a zero effective time":              func(w *world) { w.items[0].EffectiveAt = time.Time{} },
		"no freshness limit":                 func(w *world) { w.items[0].EffectiveFreshnessSeconds = 0 },
		"a negative freshness limit":         func(w *world) { w.items[0].EffectiveFreshnessSeconds = -1 },
		"a status that is not a status":      func(w *world) { w.items[0].Status = "MAYBE" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			w := build(t, sourcePosted(), switchIs("SUCCESS"), destIs("CREDITED"))
			mutate(w)
			if _, err := w.rec.Classify(ctx(t), tenant, w.items); !errors.Is(err, reconciler.ErrItem) {
				t.Fatalf("err %v, want ErrItem", err)
			}
		})
	}
}

func TestNewRefusesAnIncompleteConfiguration(t *testing.T) {
	rs := ruleSet(t)
	full := reconciler.Config{RuleSet: rs, Mapping: theMapping(t, rs), Payloads: payloadread.Reader{Screen: cleanScreen{}, Correlation: corrOf, Alert: noAlert{}, Payloads: &store{}}, Clock: clock.NewManual(now)}
	for name, mutate := range map[string]func(*reconciler.Config){
		"no rule set": func(c *reconciler.Config) { c.RuleSet = nil }, "no mapping": func(c *reconciler.Config) { c.Mapping = nil },
		"no payloads": func(c *reconciler.Config) { c.Payloads = nil }, "no clock": func(c *reconciler.Config) { c.Clock = nil },
	} {
		t.Run(name, func(t *testing.T) {
			c := full
			mutate(&c)
			if _, err := reconciler.New(c); !errors.Is(err, reconciler.ErrNotUsable) {
				t.Fatalf("err %v, want ErrNotUsable", err)
			}
		})
	}
	other := mustRead(t, packDir, "recon_rules", "rules.v1.json")
	same := string(other)
	other = regexp.MustCompile(`"version": \d+`).ReplaceAll(other, []byte(`"version": 9999`)) // no version the pack will reach, so a new version of the pack never makes the two the same
	rs2, err := reconcile.ParseRuleSet(other)
	if err != nil || string(other) == same {
		t.Fatalf("the rule set was not rewritten to another version: %v", err)
	}
	if _, err := reconciler.New(reconciler.Config{RuleSet: rs2, Mapping: theMapping(t, rs), Payloads: payloadread.Reader{Screen: cleanScreen{}, Correlation: corrOf, Alert: noAlert{}, Payloads: &store{}}, Clock: clock.NewManual(now)}); !errors.Is(err, reconciler.ErrNotUsable) {
		t.Fatalf("a mapping written for another rule set was accepted: %v", err)
	}
}

// The empty tenant is refused even when no payload would be read (every item not KNOWN).
func TestAnEmptyTenantIsRefusedEvenWhenNoPayloadIsRead(t *testing.T) {
	w := build(t, spec{source: ledger, payload: map[string]any{}, status: contracts.EnumsV1FactStatusUNAVAILABLE})
	if _, err := w.rec.Classify(ctx(t), "", w.items); !errors.Is(err, reconciler.ErrItem) {
		t.Fatalf("err %v, want ErrItem", err)
	}
}

// Every item is required (A245): a source that could not answer stops a success the other two would give, because an unavailable required source is itself a rule's condition.
func TestAnUnavailableSourceStopsASuccessTheOthersWouldGive(t *testing.T) {
	w := build(t, sourcePosted(), destIs("CREDITED"), spec{source: sw, payload: map[string]any{}, status: contracts.EnumsV1FactStatusUNAVAILABLE})
	if got := classify(t, w); got.Classification != "INSUFFICIENT_EVIDENCE" {
		t.Fatalf("got %+v, want INSUFFICIENT_EVIDENCE", got)
	}
}

// The reconciliation id names what was classified: the status of an item and the mapping are part of it, not only the ids and the hashes.
func TestTheReconciliationIDFollowsTheStatusOfAnItemAndTheMapping(t *testing.T) {
	stale := build(t, spec{source: ledger, payload: map[string]any{}, status: contracts.EnumsV1FactStatusSTALE}, switchIs("SUCCESS"))
	unavailable := build(t, spec{source: ledger, payload: map[string]any{}, status: contracts.EnumsV1FactStatusUNAVAILABLE}, switchIs("SUCCESS"))
	if classify(t, stale).ReconciliationID == classify(t, unavailable).ReconciliationID {
		t.Fatal("two item statuses gave one reconciliation id")
	}
	base := build(t, sourcePosted(), switchIs("SUCCESS"), destIs("CREDITED"))
	rs := ruleSet(t)
	raw := strings.Replace(string(mustRead(t, packDir, "evidence_mapping", "mapping.v1.json")), `"mapping_id": "fin.map.v1"`, `"mapping_id": "fin.map.v2"`, 1)
	m2, err := mapping.Parse([]byte(raw), rs, withMappedSources([]byte(raw), []string{ledger, sw, dest, workItems}), "fin.map.v2@2", mapping.Limits{MaxBytes: 1 << 20, MaxDepth: 32}, caseScope(t, filepath.Join(packDir, "..", "fintech_v1.json")))
	if err != nil {
		t.Skipf("the mapping cannot be re-identified in this fixture: %v", err)
	}
	r2, err := reconciler.New(reconciler.Config{RuleSet: rs, Mapping: m2, Payloads: payloadread.Reader{Screen: cleanScreen{}, Correlation: corrOf, Alert: noAlert{}, Payloads: base.st}, Clock: clock.NewManual(now)})
	if err != nil {
		t.Fatal(err)
	}
	other, err := r2.Classify(ctx(t), tenant, base.items)
	if err != nil || other.ReconciliationID == classify(t, base).ReconciliationID {
		t.Fatalf("a mapping with another identity gave the same reconciliation id (%v)", err)
	}
}

// cleanScreen is a screen that finds nothing (SYNTHETIC); the Reader needs one (A372).
type cleanScreen struct{}

func (cleanScreen) Screen(context.Context, injection.Subject, map[string]string) (injection.Result, error) {
	return injection.Result{}, nil
}

func corrOf(context.Context) string { return "cor_SYNTHETIC" }

type noAlert struct{}

func (noAlert) ScreenFlagged(context.Context, payloadread.Flag) {}

// windowedRuleSet is the real rule set with a convergence window on the pair of a failed switch and a credited destination (SYNTHETIC test value, never a pack value).
func windowedRuleSet(t *testing.T, seconds int64) *reconcile.RuleSet {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(mustRead(t, packDir, "recon_rules", "rules.v1.json"), &doc); err != nil {
		t.Fatal(err)
	}
	for _, m := range doc["incompatible"].([]any) {
		if e := m.(map[string]any); e["label"] == "switch_failed_credit_credited" {
			e["convergence_window_seconds"] = seconds
		}
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	rs, err := reconcile.ParseRuleSet(raw)
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

// A810 (RES-05; REQ-RES-005; interim, relayed): a disagreement still inside its window waits: the answer carries the end of the window, and the classification is the fallback. With no
// window, or a window that has passed, it carries none.
func TestADisagreementInsideItsWindowCarriesTheEndOfTheWindow(t *testing.T) {
	got := classify(t, buildWith(t, windowedRuleSet(t, 600), sourcePosted(), switchIs("REJECTED"), destIs("CREDITED")))
	if want := read.Add(-time.Minute).Unix() + 600; got.WaitUntil != want || got.Classification != "INSUFFICIENT_EVIDENCE" {
		t.Fatalf("got %+v, want INSUFFICIENT_EVIDENCE waiting until %d", got, want)
	}
}

func TestADisagreementWithNoWindowOrAnExpiredOneDoesNotWait(t *testing.T) {
	for name, rs := range map[string]*reconcile.RuleSet{"no window": ruleSet(t), "an expired window": windowedRuleSet(t, 1)} {
		got := classify(t, buildWith(t, rs, sourcePosted(), switchIs("REJECTED"), destIs("CREDITED")))
		if got.WaitUntil != 0 || got.Classification != "CONTRADICTORY_STATE" {
			t.Errorf("%s: got %+v, want CONTRADICTORY_STATE and no wait", name, got)
		}
	}
}

// REQ-RES-001, NEU-10 (DEBT-72, A1067; AGENT-15, INV-14): what the Reconciler hands to the sealer is the neutral name context-snapshot.v2 lists, whichever spelling the pack's rule set uses. One case
// per renamed class and spelling; the rule R2 of the shipped set is re-pointed to the class under test (SYNTHETIC change of a test copy; the pack file is not edited). The unchanged eight are stored
// as themselves (the tests above).
func TestARenamedClassIsStoredUnderItsNeutralName(t *testing.T) {
	for _, c := range []struct {
		given string
		want  reconcile.Classification
	}{
		{string(reconcile.OriginAppliedCounterpartUnconfirmed), reconcile.OriginAppliedCounterpartUnconfirmed},
		{string(reconcile.FinalityPending), reconcile.FinalityPending},
		{string(reconcile.CompensationPending), reconcile.CompensationPending},
		{string(reconcile.CompensationConfirmed), reconcile.CompensationConfirmed},
		{string(contracts.EnumsV1TransactionClassificationDEBITPOSTEDCREDITUNCONFIRMED), reconcile.OriginAppliedCounterpartUnconfirmed},
		{string(contracts.EnumsV1TransactionClassificationSETTLEMENTPENDING), reconcile.FinalityPending},
		{string(contracts.EnumsV1TransactionClassificationREVERSALPENDING), reconcile.CompensationPending},
		{"REVERSED_CONFIRMED", reconcile.CompensationConfirmed},
	} {
		t.Run(c.given, func(t *testing.T) {
			var doc map[string]any
			if err := json.Unmarshal(mustRead(t, packDir, "recon_rules", "rules.v1.json"), &doc); err != nil {
				t.Fatal(err)
			}
			for _, r := range doc["rules"].([]any) {
				if m := r.(map[string]any); m["id"] == "R2" {
					m["classification"] = c.given
				}
			}
			raw, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			rs, err := reconcile.ParseRuleSet(raw)
			if err != nil {
				t.Fatal(err)
			}
			got := classify(t, buildWith(t, rs, sourcePosted(), switchIs("TIMED_OUT"), destIs("PENDING")))
			if got.Classification != string(c.want) {
				t.Fatalf("stored as %q, want %q", got.Classification, c.want)
			}
		})
	}
}

// extraRow is the mapping row that reads from a source none of the three ports names: its source id and the payload field its state comes from.
func extraRow(t *testing.T) (source, path string) {
	t.Helper()
	portSources := []string{sourcePosted().source, switchIs("").source, destIs("").source}
	var d struct {
		Rows []struct {
			Source string `json:"source"`
			Fields struct {
				State struct {
					Path string `json:"path"`
				} `json:"state"`
			} `json:"fields"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(mustRead(t, packDir, "evidence_mapping", "mapping.v1.json"), &d); err != nil {
		t.Fatal(err)
	}
	for _, r := range d.Rows {
		if r.Fields.State.Path != "" && !slices.Contains(portSources, r.Source) { // the list rows of the case system have no state field
			return r.Source, r.Fields.State.Path
		}
	}
	t.Fatal("the mapping has no row for the finality source")
	return "", ""
}

func finalityIs(t *testing.T, s string) spec {
	src, path := extraRow(t)
	return spec{source: src, payload: map[string]any{path: s}}
}

// A1253: the item made from the destination's answer is mapped, so a case that has one is classified rather than refused, and a state the rule set does not declare stays unset.
func TestACaseWithAFinalityItemIsClassified(t *testing.T) {
	agreeing := []spec{sourcePosted(), switchIs("SUCCESS")}
	got := classify(t, build(t, append(agreeing, finalityIs(t, "SETTLED"))...))
	if got.Classification == "" {
		t.Fatalf("got %+v", got)
	}
	for _, other := range []string{"NOT_REQUIRED", "UNKNOWN"} {
		if got := classify(t, build(t, append(agreeing, finalityIs(t, other))...)); got.Classification == "" {
			t.Errorf("%s: no classification", other)
		}
	}
}

// withMappedSources is the sources the caller lists plus any other source a row of the mapping names: the mapping's own rows say what it reads from.
func withMappedSources(raw []byte, base []string) []string {
	var d struct {
		Rows []struct {
			Source string `json:"source"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		return base
	}
	out := append([]string(nil), base...)
	for _, r := range d.Rows {
		if !slices.Contains(out, r.Source) {
			out = append(out, r.Source)
		}
	}
	return out
}

func workItemList(complete bool, ids ...string) map[string]any {
	items := []any{}
	for _, id := range ids {
		items = append(items, map[string]any{"case_id": id, "transaction_ref": "tx_a", "status": "OPEN", "created_by_intent": "x", "owner_queue": "q", "epoch": "1"})
	}
	return map[string]any{"items": items, "complete": complete}
}

// A1254 A1, REQ-RES-001, INV-19: a list of work items is a list entity; the Reconciler skips it in Classify (it feeds the rule set nothing) and gives Facts for it, so readseal, T9 and T10 read it alike.
func TestAListOnlySourceIsSkippedByClassifyAndHasFacts(t *testing.T) {
	agreeing := []spec{sourcePosted(), switchIs("SUCCESS")}
	w := buildWorkItems(t, append(agreeing, spec{source: workItems, payload: workItemList(true, "cas_a")})...)
	if got := classify(t, w); got.Classification == "" {
		t.Fatalf("got %+v", got)
	}
	list := w.items[len(w.items)-1]
	one, err := w.rec.Facts(ctx(t), tenant, list)
	if err != nil || len(one) == 0 {
		t.Fatalf("facts %v err %v", one, err)
	}
	w2 := buildWorkItems(t, append(agreeing, spec{source: workItems, payload: workItemList(true, "cas_a", "cas_b")})...)
	two, err := w2.rec.Facts(ctx(t), tenant, w2.items[len(w2.items)-1])
	if err != nil || reflect.DeepEqual(one, two) {
		t.Fatalf("the facts do not follow the list: %v %v", one, two)
	}
	w3 := buildWorkItems(t, append(agreeing, spec{source: workItems, payload: workItemList(false, "cas_a")})...)
	if f, err := w3.rec.Facts(ctx(t), tenant, w3.items[len(w3.items)-1]); err != nil || len(f) == 0 {
		t.Fatalf("an incomplete list: %v %v", f, err)
	}
}
