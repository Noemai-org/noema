package main

// EXE-18 (A2035, A2036; REQ-EXE-002, REQ-EXE-003, REQ-STM-001; INV-14, INV-19; SYNTHETIC): the composition hands each reader of a case status the words of the pack it serves, for the deployment's
// case list only.

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

const finCaseSource = "fin.src.case_system"

func TestOnlyTheListsOfTheCaseSourceWithAStatusTakeTheWords(t *testing.T) {
	v := tiVerified(t)
	_, m := tiParts(t, v)
	plain, err := listEntitiesFromDescriptors(v.Pack, m)
	if err != nil {
		t.Fatal(err)
	}
	got, err := withStatusWords(plain, v.Pack, m, finCaseSource)
	if err != nil {
		t.Fatal(err)
	}
	with := 0
	for name, spec := range got {
		if spec.Status == nil {
			continue
		}
		with++
		if spec.Source != finCaseSource || spec.Status.Finished.Declared() != nil || !slices.Equal(spec.Status.Open, []string{"OPEN", "ROUTED"}) {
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
	got, err := withStatusWords(plain, declaring(t, v.Pack, "ROUTED"), m, finCaseSource)
	if err != nil {
		t.Fatal(err)
	}
	s := got["case"].Status
	if s == nil || !s.Finished.Has("ROUTED") || s.Finished.Has("CLOSED") || slices.Contains(s.Open, "ROUTED") || !slices.Contains(s.Open, "OPEN") {
		t.Errorf("%+v", s)
	}
}

// caseListStub answers every read with one case in a status.
type caseListStub struct {
	adapters.Case
	status string
}

func (c caseListStub) FindCases(context.Context, adapters.CaseQuery) (adapters.CasePage, error) {
	return adapters.CasePage{Complete: true, Items: []adapters.CaseRecord{{Status: c.status, Epoch: 1}}}, nil
}

func TestTheRevalidatorTakesTheWordsOfTheServedPackThatDeclaresTheCapability(t *testing.T) {
	raw := tiVerified(t).Pack
	create := controller.PlanStep{CapabilityID: bridge.CapCreateEscalationCase, Params: map[string]any{"transaction_ref": "TX1", "epoch": int64(1)}}
	for name, tc := range map[string]struct {
		pack   []byte
		status string
		passed bool
	}{
		"undeclared, closed":       {raw, "CLOSED", true},
		"undeclared, a new word":   {raw, "Done", false},
		"declared, the word":       {declaring(t, raw, "Done"), "Done", true},
		"declared, not CLOSED now": {declaring(t, raw, "Done"), "CLOSED", false},
	} {
		words, err := finishedByCapability([][]byte{raw, tc.pack}[1:], finCaseSource)
		if err != nil {
			t.Fatal(err)
		}
		r := withFinishedWords(bridge.CaseRevalidator{Case: caseListStub{status: tc.status}}, words)
		got, err := r.Revalidate(context.Background(), controller.Grant{TenantID: "ten_aa", PrincipalID: "usr_aa"}, create)
		if err != nil || got.Passed != tc.passed {
			t.Errorf("%s: %+v %v, want passed %v", name, got, err, tc.passed)
		}
	}
	st := sideStub{}
	if withFinishedWords(st, nil) != controller.Revalidator(st) {
		t.Error("a revalidator that is not the case one was changed")
	}
}

func TestTwoServedPacksThatDisagreeAboutOneCapabilityStopTheBuild(t *testing.T) { // INV-19
	raw := tiVerified(t).Pack
	if _, err := finishedByCapability([][]byte{raw, declaring(t, raw, "Done")}, finCaseSource); !errors.Is(err, errFinishedConflict) {
		t.Errorf("err %v, want errFinishedConflict", err)
	}
	if _, err := finishedByCapability([][]byte{raw, raw}, finCaseSource); err != nil {
		t.Errorf("two packs that agree: %v", err)
	}
	if _, err := finishedByCapability([][]byte{declaring(t, raw, "Done")}, ""); !errors.Is(err, packdoc.ErrStatusSystem) {
		t.Errorf("no case source: %v, want ErrStatusSystem", err)
	}
	words, err := finishedByCapability([][]byte{declaring(t, raw, "Done")}, finCaseSource)
	if err != nil {
		t.Fatal(err)
	}
	if w := words("syn.act.unknown"); w.Declared() != nil {
		t.Errorf("a capability no served pack declares: %+v", w)
	}
}

// The composition as the process runs it: the governed route stands in front of the case revalidator, and the words reach it all the same.
func TestTheCaseSeamOfTheProcessCarriesTheWords(t *testing.T) {
	r := withFinishedWords(bridge.CaseRevalidator{}, func(string) packdoc.FinishedStatuses { return packdoc.FinishedWords("Done") })
	c, ok := r.(bridge.CaseRevalidator)
	if !ok || c.Finished == nil || !c.Finished("any").Has("Done") {
		t.Fatalf("%T %+v", r, r)
	}
	var d map[string]any
	if err := json.Unmarshal(tiVerified(t).Pack, &d); err != nil || d["handoff"] != nil {
		t.Fatalf("the shipped pack declares a handoff now (%v): the undeclared cases of these tests need another pack", err)
	}
}
