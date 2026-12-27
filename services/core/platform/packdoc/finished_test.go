package packdoc_test

// EXE-18 (A2035, A2036, A1858; REQ-EXE-002; INV-14, INV-19; SYNTHETIC): which statuses of a system are finished, and that every other one counts as open.

import (
	"errors"
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

const destination = "syn.src.destination" // the source the fixture's delivery is read back from

func finished(t *testing.T, raw []byte, source string) packdoc.FinishedStatuses {
	t.Helper()
	f, err := packdoc.FinishedOf(raw, source)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestTheWordsDescribeTheSystemTheDeliveryIsReadBackFrom(t *testing.T) { // A2035
	raw := handoffPack(t, func(d doc) { handoffIn(d)["terminal_statuses"] = []any{"Done", "Declined"} })
	mine := finished(t, raw, destination)
	if !slices.Equal(mine.Declared(), []string{"Done", "Declined"}) || !mine.Has("Done") || !mine.Has("Declined") || mine.Has("CLOSED") {
		t.Errorf("the destination: %+v", mine)
	}
	apart := handoffPack(t, func(d doc) { // the evidence step writes somewhere else: the words are not that system's
		capOf(d, "syn.act.add_evidence")["verification"].(doc)["source"] = "syn.src.evidence"
	})
	if f := finished(t, apart, "syn.src.evidence"); f.Declared() != nil {
		t.Errorf("the system of another step: %+v, want none declared", f)
	}
	other := finished(t, raw, "syn.src.other")
	if other.Declared() != nil || other.Has("Done") || !other.Has("CLOSED") {
		t.Errorf("another system: %+v, want today's word alone", other)
	}
	mine.Declared()[0] = "OPEN"
	if mine.Has("OPEN") || !mine.Has("Done") {
		t.Error("a caller can change the declared list")
	}
}

func TestADestinationWithNoStatusAndAConsoleDeclareNothingForAnySystem(t *testing.T) { // A2035
	silent := handoffPack(t, func(d doc) { handoffIn(d)["destination_has_status"] = false; delete(handoffIn(d), "terminal_statuses") })
	console := handoffPack(t, func(d doc) {
		d["handoff"] = doc{"steps": []any{}, "destinations": []any{"CONSOLE"}, "destination_has_status": true, "terminal_statuses": []any{"OPEN"}}
	})
	for name, raw := range map[string][]byte{"no status": silent, "the console's own words": console, "no handoff": handoffPack(t, func(d doc) { delete(d, "handoff") })} {
		for _, source := range []string{destination, "syn.src.other", ""} {
			if f := finished(t, raw, source); f.Declared() != nil || !f.Has("CLOSED") || f.Has("OPEN") {
				t.Errorf("%s, %q: %+v, want today's word alone", name, source, f)
			}
		}
	}
}

func TestAStatusThatIsNotDeclaredFinishedCountsAsOpen(t *testing.T) { // A2036
	declared := finished(t, handoffPack(t, func(d doc) { handoffIn(d)["terminal_statuses"] = []any{"Done"} }), destination)
	for name, f := range map[string]packdoc.FinishedStatuses{"declared": declared, "undeclared": {}} {
		for _, status := range []string{"", " ", "OPEN", "ROUTED", "In progress", "done", "DONE", "Done ", " Done", "closed", "Closed", "CLOSED ", "CLOSED\n", "Not Done", "Done,CLOSED"} {
			if f.Has(status) {
				t.Errorf("%s: %q reads as finished", name, status)
			}
		}
	}
}

func TestDeclaredWordsWithNoSystemToApplyThemToAreRefused(t *testing.T) { // INV-19: never today's word for a pack that declares its own
	if _, err := packdoc.FinishedOf(handoffPack(t, func(doc) {}), ""); !errors.Is(err, packdoc.ErrStatusSystem) {
		t.Errorf("no source: %v, want ErrStatusSystem", err)
	}
	if _, err := packdoc.FinishedOf([]byte(`{"schema_version":"3.1"}`), destination); err == nil {
		t.Error("a pack that does not decode was read")
	}
}
