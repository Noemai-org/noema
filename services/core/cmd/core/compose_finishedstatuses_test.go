package main

// EXE-18 (A2035, A2036; REQ-EXE-002, REQ-EXE-003, REQ-STM-001; INV-14, INV-19; SYNTHETIC): the composition hands each reader of a case status the words of the pack it serves, for the deployment's
// case list only.

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/casesource"
	"github.com/Noemai-org/noema/services/core/execution/controller"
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
		if c.ID == bridge.CapCreateEscalationCase {
			return c.Verification.Source
		}
	}
	t.Fatal("the shipped pack has no case create")
	return ""
}

func TestOnlyTheListsOfTheCaseSourceWithAStatusTakeTheWords(t *testing.T) {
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

func TestTheRevalidatorTakesTheWordsOfTheServedPackThatDeclaresTheCapability(t *testing.T) { // what E7 does with them: execution/bridge, status_words_test.go
	raw := undeclared(t, tiVerified(t).Pack)
	for name, tc := range map[string]struct {
		pack     []byte
		status   string
		finished bool
	}{
		"undeclared, closed":       {raw, "CLOSED", true},
		"undeclared, a new word":   {raw, "Done", false},
		"declared, the word":       {declaring(t, raw, "Done"), "Done", true},
		"declared, not CLOSED now": {declaring(t, raw, "Done"), "CLOSED", false},
	} {
		words, err := finishedByCapability([][]byte{tc.pack}, packCaseSource(t))
		if err != nil {
			t.Fatal(err)
		}
		r, ok := withFinishedWords(bridge.CaseRevalidator{}, words).(bridge.CaseRevalidator)
		if !ok || r.Finished == nil || r.Finished(bridge.CapCreateEscalationCase).Has(tc.status) != tc.finished {
			t.Errorf("%s: want finished %v", name, tc.finished)
		}
	}
	st := sideStub{}
	if withFinishedWords(st, nil) != controller.Revalidator(st) {
		t.Error("a revalidator that is not the case one was changed")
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
	router, reg, _ := packInputsFixture(t)
	parts, _ := reg.PartsOfSetRef("ten_aa", realPacks[0].ref)
	in, err := packInputsIn(trustInputsIn{Tenants: []string{"ten_aa"}, CaseSource: packCaseSource(t)}, router.tenants["ten_aa"].packs[realPacks[0].ref], parts)
	if err != nil || in.ListEntities["case"].Status == nil {
		t.Errorf("%+v %v, want the case list with its words", in.ListEntities, err)
	}
}

// The case seam as the process builds it, over the pack a tenant's set serves.
func TestTheCaseSeamOfTheProcessCarriesTheWords(t *testing.T) {
	e := caseEnv(t, map[string]string{casesource.EnvURL: "http://case.invalid:8080", casesource.EnvExecutionTokenFile: caseToken(t), EnvEvidenceSourceCase: packCaseSource(t)})
	s, gaps, err := completeCaseSeamsFor(e, nil, map[string]packset.Set{"ten_aa": realSet(t)}, writePathSeams{})
	if err != nil || len(gaps) != 0 {
		t.Fatalf("gaps %v, err %v", gaps, err)
	}
	if c, ok := s.Revalidator.(bridge.CaseRevalidator); !ok || c.Finished == nil || !c.Finished(bridge.CapCreateEscalationCase).Has("CLOSED") {
		t.Fatalf("%T %+v", s.Revalidator, s.Revalidator)
	}
}

// undeclared is the pack without its handoff member: a pack that declares no closing words.
func undeclared(t *testing.T, raw []byte) []byte {
	t.Helper()
	var d map[string]json.RawMessage
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	delete(d, "handoff")
	out, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
