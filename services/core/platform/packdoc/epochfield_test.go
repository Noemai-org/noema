package packdoc_test

// EXE-18 (A1883, A1858, PERD 27.2; REQ-EXE-002; INV-20; SYNTHETIC): the last field of the idempotency key. Where the destination has a status it is the epoch, exactly as today; where it has none it
// is the investigation id, so a retry finds the first handoff and a new investigation can send its own.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

func handoffKey(t *testing.T, h *packdoc.Handoff, epoch int64, investigation string) string {
	t.Helper()
	field, err := h.EpochField(&epoch, investigation)
	if err != nil {
		t.Fatal(err)
	}
	return crypto.IdempotencyKey(crypto.IdempotencyKeyFields{TenantID: "ten_syn", PrincipalID: "usr_syn", SubjectRef: "syn.thing:T1", LogicalAction: "syn.act.deliver", ReasonCode: "SYN_REASON",
		PolicyScope: "syn.pol", LogicalResolutionEpoch: field})
}

func TestWithNoStatusThereIsOneHandoffPerInvestigation(t *testing.T) { // A1883
	h := &packdoc.Handoff{Connector: true}
	first := handoffKey(t, h, 1, "inv_01SYNA")
	if again := handoffKey(t, h, 1, "inv_01SYNA"); again != first {
		t.Errorf("a retry has another key: %s, %s", first, again)
	}
	if moved := handoffKey(t, h, 2, "inv_01SYNA"); moved != first {
		t.Errorf("the key follows the epoch although the destination has no status")
	}
	if other := handoffKey(t, h, 1, "inv_01SYNB"); other == first {
		t.Errorf("a new investigation reuses the first one's key")
	}
}

func TestWithAStatusTheFieldIsTheEpochAsToday(t *testing.T) { // the key's bytes do not change for a pack in use
	for name, h := range map[string]*packdoc.Handoff{"a pack with no handoff": nil, "a destination with a status": {Connector: true, DestinationHasStatus: true, TerminalStatuses: []string{"Done"}}} {
		for epoch, want := range map[int64]string{0: "0", 1: "1", 12: "12"} {
			if got, err := h.EpochField(&epoch, "inv_01SYNA"); err != nil || got != want {
				t.Errorf("%s, epoch %d: %q %v, want %q", name, epoch, got, err, want)
			}
		}
		if handoffKey(t, h, 1, "inv_01SYNA") != handoffKey(t, h, 1, "inv_01SYNB") {
			t.Errorf("%s: the key follows the investigation", name)
		}
		if handoffKey(t, h, 1, "inv_01SYNA") == handoffKey(t, h, 2, "inv_01SYNA") {
			t.Errorf("%s: the key does not follow the epoch", name)
		}
	}
}

func TestAKeyFieldThatIsNotHeldIsRefusedAndNeverGuessed(t *testing.T) { // INV-20: a guessed field could reuse another handoff's key
	one, below := int64(1), int64(-1)
	silent, with := &packdoc.Handoff{Connector: true}, &packdoc.Handoff{Connector: true, DestinationHasStatus: true, TerminalStatuses: []string{"Done"}}
	for name, call := range map[string]func() (string, error){
		"no epoch":              func() (string, error) { return with.EpochField(nil, "inv_01SYNA") },
		"an epoch below zero":   func() (string, error) { return with.EpochField(&below, "inv_01SYNA") },
		"no epoch, no handoff":  func() (string, error) { return (*packdoc.Handoff)(nil).EpochField(nil, "inv_01SYNA") },
		"no investigation":      func() (string, error) { return silent.EpochField(&one, "") },
		"another kind of id":    func() (string, error) { return silent.EpochField(&one, "int_01SYNA") },
		"a number":              func() (string, error) { return silent.EpochField(&one, "1") },
		"an id with a new line": func() (string, error) { return silent.EpochField(&one, "inv_01SYNA\n") },
	} {
		if got, err := call(); got != "" || !errors.Is(err, packdoc.ErrEpochField) {
			t.Errorf("%s: %q %v, want it refused", name, got, err)
		}
	}
}
