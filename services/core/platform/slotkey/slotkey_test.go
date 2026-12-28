package slotkey_test

// A1086 (A1054, A1049; INV-31, INV-03; REQ-EXE-009, REQ-CAP-006): the production derivation of an effect slot's key. It is a function of two values and no others: the slot family the
// capability's descriptor declares and the evidence-resolved subject reference. Request text, the agent, the channel, the capability and the epoch are not arguments, so none can reach the
// key. All values here are SYNTHETIC.

import (
	"regexp"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/slotkey"
)

// the connector contract's character set and length (common.v2 SlotKey, migration 0049).
var contractPattern = regexp.MustCompile(`^[A-Za-z0-9_.:|-]{1,200}$`)

func TestTheKeyIsTheFamilyAndTheSubjectReference(t *testing.T) {
	got, err := slotkey.Derive("synth.slot.original_debit", "synth.transaction:TX88213")
	if err != nil {
		t.Fatal(err)
	}
	if got != "synth.slot.original_debit:synth.transaction:TX88213" {
		t.Fatalf("the key is %q", got)
	}
	if !contractPattern.MatchString(got) {
		t.Fatalf("%q is outside the connector contract's character set", got)
	}
}

func TestTheSameFamilyAndSubjectAlwaysGiveTheSameKey(t *testing.T) {
	a, errA := slotkey.Derive("synth.slot.f", "synth.transaction:T1")
	b, errB := slotkey.Derive("synth.slot.f", "synth.transaction:T1")
	if errA != nil || errB != nil || a != b {
		t.Fatalf("%q %v / %q %v", a, errA, b, errB)
	}
}

func TestADifferentFamilyOrSubjectGivesADifferentKey(t *testing.T) {
	seen := map[string][2]string{}
	families := []string{"synth.slot.a", "synth.slot.b", "a", "a.b"}
	subjects := []string{"synth.transaction:T1", "synth.transaction:T2", "x:y", "x", "x:y:z", "x|y"}
	for _, f := range families {
		for _, s := range subjects {
			k, err := slotkey.Derive(f, s)
			if err != nil {
				t.Fatalf("%q %q: %v", f, s, err)
			}
			if prev, dup := seen[k]; dup {
				t.Fatalf("(%q, %q) and (%q, %q) give the same key %q", prev[0], prev[1], f, s, k)
			}
			seen[k] = [2]string{f, s}
		}
	}
}

func TestAFamilyThatCouldBlurIntoTheSubjectIsRefused(t *testing.T) {
	// A family holding the separator would let ("a:b", "c") and ("a", "b:c") meet at one key.
	if _, err := slotkey.Derive("a:b", "c"); err == nil {
		t.Fatal("a family with the separator was accepted")
	}
}

func TestWhatCannotBeAKeyIsRefusedAndGivesNoKey(t *testing.T) {
	long := strings.Repeat("a", 201)
	for name, c := range map[string][2]string{
		"empty family":           {"", "synth.transaction:T1"},
		"empty subject":          {"synth.slot.f", ""},
		"space in the subject":   {"synth.slot.f", "synth.transaction:T 1"},
		"newline in subject":     {"synth.slot.f", "synth.transaction:T1\n"},
		"slash in the subject":   {"synth.slot.f", "synth.transaction:T/1"},
		"accent in the subject":  {"synth.slot.f", "synth.transaction:Té"},
		"space in the family":    {"synth slot", "synth.transaction:T1"},
		"over 200 characters":    {"synth.slot.f", long},
		"family + subject > 200": {strings.Repeat("f", 100), strings.Repeat("s", 100)},
	} {
		got, err := slotkey.Derive(c[0], c[1])
		if err == nil || got != "" {
			t.Errorf("%s: key %q, err %v; want no key and an error", name, got, err)
		}
	}
}

func TestTheLongestKeyThatFitsIsAccepted(t *testing.T) {
	f := "synth.slot.f"
	s := strings.Repeat("s", 200-len(f)-1)
	k, err := slotkey.Derive(f, s)
	if err != nil || len(k) != 200 || !contractPattern.MatchString(k) {
		t.Fatalf("len %d, err %v", len(k), err)
	}
}
