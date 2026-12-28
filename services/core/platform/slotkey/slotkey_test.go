package slotkey_test

// A1086 (A1054, A1049; INV-31, INV-03; REQ-EXE-009, REQ-CAP-006): the production derivation of an effect slot's key. It is a function of two values and no others: the slot family the
// capability's descriptor declares and the evidence-resolved subject reference. Request text, the agent, the channel, the capability and the epoch are not arguments, so none can reach the
// key. All values here are SYNTHETIC.

import (
	"errors"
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

// ING-10, A1923 (the design's test 9): the effect identity is the family, the resource and the occurrence. Two occurrences of one resource are two effects; the same occurrence, asked again
// (a retry or a second agent), is the same effect; a resource with no occurrence, or one that cannot form a key, forms no key. All values are SYNTHETIC.
func TestTwoOccurrencesOfOneResourceAreTwoEffects(t *testing.T) {
	first, err1 := slotkey.ForOccurrence("synth.slot.record_channel", "synth.record:R1", "synth.request:Q1")
	again, err2 := slotkey.ForOccurrence("synth.slot.record_channel", "synth.record:R1", "synth.request:Q1")
	second, err3 := slotkey.ForOccurrence("synth.slot.record_channel", "synth.record:R1", "synth.request:Q2")
	other, err4 := slotkey.ForOccurrence("synth.slot.record_channel", "synth.record:R2", "synth.request:Q1")
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
		t.Fatal(err1, err2, err3, err4)
	}
	if first != again {
		t.Errorf("one occurrence asked twice gave %q and %q", first, again)
	}
	if first == second {
		t.Errorf("two occurrences of one resource share the key %q", first)
	}
	if first == other || second == other {
		t.Errorf("two resources share a key: %q %q %q", first, second, other)
	}
	for _, k := range []string{first, second, other} {
		if !contractPattern.MatchString(k) {
			t.Errorf("%q is outside the connector contract's character set", k)
		}
	}
	for name, occ := range map[string]string{"no occurrence": "", "a space": "synth request", "a newline": "Q1\n"} {
		if k, err := slotkey.ForOccurrence("synth.slot.record_channel", "synth.record:R1", occ); err == nil || k != "" {
			t.Errorf("%s: key %q, err %v; want ErrKey", name, k, err)
		}
	}
}

// The resource and the occurrence are recovered from the key, so no two pairs meet at one key: the separator is never inside a resource reference.
func TestNoTwoResourceAndOccurrencePairsMeetAtOneKey(t *testing.T) {
	a, errA := slotkey.ForOccurrence("synth.slot.f", "synth.record:R1", "Q1|Q2")
	b, errB := slotkey.ForOccurrence("synth.slot.f", "synth.record:R1|Q1", "Q2")
	if errA == nil && errB == nil && a == b {
		t.Fatalf("two pairs meet at %q", a)
	}
}

// An occurrence key never meets a key of Derive (the family is followed by `|` here and by `:` there), and an occurrence key past MaxLen forms no key.
func TestAnOccurrenceKeyNeverMeetsADeriveKeyAndIsBounded(t *testing.T) {
	for _, c := range [][3]string{{"synth.slot.f", "R1", "Q1"}, {"synth.slot.f", "synth.record:R1", "Q1"}} {
		o, errO := slotkey.ForOccurrence(c[0], c[1], c[2])
		for _, subject := range []string{c[1] + "|" + c[2], "|" + c[1] + "|" + c[2], c[1]} {
			if d, errD := slotkey.Derive(c[0], subject); errO == nil && errD == nil && d == o {
				t.Errorf("the occurrence key %q meets Derive(%q, %q)", o, c[0], subject)
			}
		}
	}
	long := strings.Repeat("Q", slotkey.MaxLen)
	if k, err := slotkey.ForOccurrence("synth.slot.f", "R1", long); err == nil || k != "" {
		t.Errorf("a key past MaxLen: %q, %v", k, err)
	}
}

// A resource or an occurrence holding the separator forms no key, each on its own, so the three parts are always recovered from the key.
func TestAResourceOrAnOccurrenceHoldingTheSeparatorFormsNoKey(t *testing.T) {
	for name, c := range map[string][2]string{"resource": {"synth.record:R1|Q1", "Q2"}, "occurrence": {"synth.record:R1", "Q1|Q2"}} {
		if k, err := slotkey.ForOccurrence("synth.slot.f", c[0], c[1]); err == nil || k != "" {
			t.Errorf("a separator in the %s: %q, %v; want ErrKey", name, k, err)
		}
	}
}

// SR's condition 3 on noema#1776: the family is checked as Derive checks it, and no part may be empty. An empty family, a family holding `|` or `:`,
// and an empty resource each form no key, so the three parts are always recovered from the key. ING-10, A1923. SYNTHETIC.
func TestAnEmptyOrSeparatorBearingFamilyOrAnEmptyResourceFormsNoKey(t *testing.T) {
	for name, c := range map[string][3]string{
		"an empty family":          {"", "synth.record:R1", "Q1"},
		"a family holding |":       {"synth.slot|f", "synth.record:R1", "Q1"},
		"a family holding :":       {"synth.slot:f", "synth.record:R1", "Q1"},
		"an empty resource":        {"synth.slot.f", "", "Q1"},
		"a family holding a space": {"synth slot", "synth.record:R1", "Q1"},
	} {
		if k, err := slotkey.ForOccurrence(c[0], c[1], c[2]); !errors.Is(err, slotkey.ErrKey) || k != "" {
			t.Errorf("%s: key %q, err %v; want ErrKey and no key", name, k, err)
		}
	}
}
