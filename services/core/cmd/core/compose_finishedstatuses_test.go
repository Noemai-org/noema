package main

// EXE-18 (A2035, A2036; REQ-EXE-002, REQ-EXE-003, REQ-STM-001; INV-14, INV-19; SYNTHETIC): the composition hands each reader of a case status the words of the pack it serves, for the deployment's
// case list only.

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/casesource"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// packCaseSource is the source of the shipped pack's case system: the one its create of a case is read back from, as the pack says it.
func packCaseSource(t *testing.T) string {
	t.Helper()
	var d struct {
		Capabilities []struct {
			ID           string `json:"capability_id"`
			Verification struct {
				Source string `json:"source"`
			} `json:"verification"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(tiVerified(t).Pack, &d); err != nil {
		t.Fatal(err)
	}
	for _, c := range d.Capabilities {
		if c.ID == tstCreate {
			return c.Verification.Source
		}
	}
	t.Fatal("the shipped pack has no case create")
	return ""
}

func TestOnlyTheListsOfTheCaseSourceWithAStatusTakeTheWords(t *testing.T) {
	t.Parallel()
	v := tiVerified(t)
	_, m := tiParts(t, v)
	plain, err := listEntitiesFromDescriptors(v.Pack, m)
	if err != nil {
		t.Fatal(err)
	}
	got, err := withStatusWords(plain, v.Pack, m, packCaseSource(t))
	if err != nil {
		t.Fatal(err)
	}
	with := 0
	for name, spec := range got {
		if spec.Status == nil {
			continue
		}
		with++
		if spec.Source != packCaseSource(t) || spec.Status.Finished.Declared() != nil || !slices.Equal(spec.Status.Open, []string{"OPEN", "ROUTED"}) {
			t.Errorf("%s: %+v %+v", name, spec, spec.Status)
		}
	}
	if with != 1 {
		t.Errorf("%d entities took the words, want the case list alone", with)
	}
	for _, source := range []string{"", "syn.src.other"} {
		if other, err := withStatusWords(plain, v.Pack, m, source); err != nil || !reflect.DeepEqual(other, plain) {
			t.Errorf("source %q: %v %v, want the lists as they were", source, other, err)
		}
	}
}

func TestTheOpenWordsLeaveOutWhatAFinishedWordIsMappedTo(t *testing.T) {
	t.Parallel()
	v := tiVerified(t)
	_, m := tiParts(t, v)
	plain, err := listEntitiesFromDescriptors(v.Pack, m)
	if err != nil {
		t.Fatal(err)
	}
	got, err := withStatusWords(plain, declaring(t, v.Pack, "ROUTED"), m, packCaseSource(t))
	if err != nil {
		t.Fatal(err)
	}
	s := got["case"].Status
	if s == nil || !s.Finished.Has("ROUTED") || s.Finished.Has("CLOSED") || slices.Contains(s.Open, "ROUTED") || !slices.Contains(s.Open, "OPEN") {
		t.Errorf("%+v", s)
	}
}

// statusTarget is a SYNTHETIC case system that holds one case of the subject, in the given status, and counts what it is asked to write.
func statusTarget(t *testing.T, status string) (url string, writes *atomic.Int32) {
	t.Helper()
	writes = &atomic.Int32{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writes.Add(1)
		}
		row := map[string]any{"case_id": "case_1", "tenant_id": "ten_aa", "principal_id": "usr_1", "transaction_ref": "syn.transaction:TX1", "reason_code": "R", "status": status, "epoch": 1,
			"idempotency_key": "idk_v1_a", "created_by_intent": "int_1@1", "created_at": "2026-12-24T09:00:00Z", "version_token": "v1", "owner_queue": "q", "priority": "normal", "reference": "CMP-1"}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{row}, "complete": true})
	}))
	t.Cleanup(srv.Close)
	return srv.URL, writes
}

func TestTheRevalidatorTakesTheWordsOfTheServedPackThatDeclaresTheCapability(t *testing.T) { // what E7 does with them: execution/bridge, status_words_test.go
	raw := tiVerified(t).Pack
	for name, tc := range map[string]struct {
		pack     []byte
		status   string
		finished bool
	}{
		"undeclared, closed":       {raw, "CLOSED", true},
		"undeclared, a new word":   {raw, "Done", false},
		"declared, the word":       {declaring(t, raw, "Done"), "Done", true},
		"declared, not CLOSED now": {declaring(t, raw, "Done"), "CLOSED", false},
		"undeclared, on the wire":  {raw, "ROUTED", false},
		"declared, on the wire":    {declaring(t, raw, "ROUTED"), "ROUTED", true},
		"another word, the same":   {declaring(t, raw, "ROUTED"), "OPEN", false},
	} {
		words, err := finishedByCapability([][]byte{tc.pack}, packCaseSource(t))
		if err != nil {
			t.Fatal(err)
		}
		if words(tstCreate).Has(tc.status) != tc.finished {
			t.Errorf("%s: want finished %v", name, tc.finished)
		}
		if tc.status != "OPEN" && tc.status != "ROUTED" { // the case client of this base refuses any other status as malformed: such a read is an error at E7, which passes nothing
			continue
		}
		url, writes := statusTarget(t, tc.status)
		e := caseEnv(t, map[string]string{casesource.EnvURL: url, casesource.EnvExecutionTokenFile: caseToken(t), EnvEvidenceSourceCase: packCaseSource(t)})
		s, _, err := completeCaseSeams(e, packOf(t, tc.pack), nil, clock.System{}, writePathSeams{})
		if err != nil {
			t.Fatal(err)
		}
		got, err := s.Revalidator.Revalidate(endCtx(t), controller.Grant{TenantID: "ten_aa", PrincipalID: "usr_1", TargetRef: "syn.transaction:TX1"},
			controller.PlanStep{CapabilityID: tstCreate, Params: map[string]any{"transaction_ref": "syn.transaction:TX1", "epoch": int64(1)}})
		if err != nil || got.Passed != tc.finished || writes.Load() != 0 {
			t.Errorf("%s: %+v, %v, %d writes; want passed %v and none", name, got, err, writes.Load(), tc.finished)
		}
	}
}

func TestTwoServedPacksThatDisagreeAboutOneCapabilityStopTheBuild(t *testing.T) { // INV-19
	raw := tiVerified(t).Pack
	if _, err := finishedByCapability([][]byte{raw, declaring(t, raw, "Done")}, packCaseSource(t)); !errors.Is(err, errFinishedConflict) {
		t.Errorf("err %v, want errFinishedConflict", err)
	}
	if _, err := finishedByCapability([][]byte{raw, raw}, packCaseSource(t)); err != nil {
		t.Errorf("two packs that agree: %v", err)
	}
	if _, err := finishedByCapability([][]byte{declaring(t, raw, "Done")}, ""); !errors.Is(err, packdoc.ErrStatusSystem) {
		t.Errorf("no case source: %v, want ErrStatusSystem", err)
	}
	words, err := finishedByCapability([][]byte{declaring(t, raw, "Done")}, packCaseSource(t))
	if err != nil {
		t.Fatal(err)
	}
	if w := words("syn.act.unknown"); w.Declared() != nil {
		t.Errorf("a capability no served pack declares: %+v", w)
	}
}

func TestEveryPackOfASetGetsItsListsWithTheStatusWords(t *testing.T) {
	t.Parallel()
	_, reg, _ := packInputsFixture(t)
	parts, ok := reg.PartsOfSetRef("ten_aa", realPacks[0].ref)
	if !ok {
		t.Fatal("no parts")
	}
	lists, err := listEntitiesFor(parts.Pack, parts.Mapping, packCaseSource(t))
	if err != nil || lists["case"].Status == nil {
		t.Errorf("%+v %v, want the case list with its words", lists, err)
	}
}

func TestTheInputsOfAPackOfASetCarryTheCaseSource(t *testing.T) {
	t.Parallel()
	router, reg, _ := packInputsFixture(t)
	parts, _ := reg.PartsOfSetRef("ten_aa", realPacks[0].ref)
	in, err := packInputsIn(trustInputsIn{Tenants: []string{"ten_aa"}, CaseSource: packCaseSource(t)}, router.tenants["ten_aa"].packs[realPacks[0].ref], parts)
	if err != nil || in.ListEntities["case"].Status == nil {
		t.Errorf("%+v %v, want the case list with its words", in.ListEntities, err)
	}
}

// The case seam as the process builds it, over the packs a tenant's set serves: a case that is open stops a new one.
func TestTheCaseSeamOfTheProcessCarriesTheWords(t *testing.T) {
	t.Parallel()
	url, writes := statusTarget(t, "ROUTED")
	e := caseEnv(t, map[string]string{casesource.EnvURL: url, casesource.EnvExecutionTokenFile: caseToken(t), EnvEvidenceSourceCase: packCaseSource(t)})
	s, gaps, err := completeCaseSeams(e, nil, map[string]packset.Set{"ten_aa": realSet(t)}, clock.System{}, writePathSeams{})
	if err != nil || len(gaps) != 0 {
		t.Fatalf("gaps %v, err %v", gaps, err)
	}
	got, err := s.Revalidator.Revalidate(endCtx(t), controller.Grant{TenantID: "ten_aa", PrincipalID: "usr_1", TargetRef: "syn.transaction:TX1"},
		controller.PlanStep{CapabilityID: tstCreate, Params: map[string]any{"transaction_ref": "syn.transaction:TX1", "epoch": int64(1)}})
	if err != nil || got.Passed || len(got.ChangedFacts) == 0 || writes.Load() != 0 {
		t.Fatalf("%+v, %v; want a fact that changed and nothing written", got, err)
	}
	var d struct {
		Handoff struct {
			TerminalStatuses json.RawMessage `json:"terminal_statuses"`
		} `json:"handoff"`
	}
	if err := json.Unmarshal(tiVerified(t).Pack, &d); err != nil || d.Handoff.TerminalStatuses != nil {
		t.Fatalf("the shipped pack declares finished words now (%v): the undeclared cases of these tests need another pack", err)
	}
}
