package predicate

// EXE-18 (A2036; REQ-RES-001; INV-19): a field whose exact value is not known, only that it is one of several. A comparison is answered when the answer is the same for all of them, and is an
// evaluation error (UNKNOWN) otherwise, never a guess.

import (
	"errors"
	"testing"
)

func oneOfEval(t *testing.T, src string, rows ...Row) (bool, error) {
	t.Helper()
	enum := EnumOf("OPEN", "ROUTED", "CLOSED")
	p, err := Compile(src, Scope{Entities: map[string]map[string]Type{"item": {"status": enum, "was": enum, "n": Integer}}})
	if err != nil {
		t.Fatal(err)
	}
	return p.EvalBool(Env{Entities: map[string][]Row{"item": rows}})
}

func TestAValueKnownOnlyAsOneOfSeveral(t *testing.T) {
	open := OneOf("OPEN", "ROUTED")
	for src, want := range map[string]string{
		"exists(item where item.status in ['OPEN','ROUTED'])":          "true",
		"not exists(item where item.status in ['OPEN','ROUTED'])":      "false",
		"exists(item where item.status in ['ROUTED','OPEN','CLOSED'])": "true",
		"exists(item where item.status in ['CLOSED'])":                 "false",
		"exists(item where item.status in ['OPEN'])":                   "unknown",
		"exists(item where item.status in ['OPEN','CLOSED'])":          "unknown",
		"exists(item where item.status == 'CLOSED')":                   "false",
		"exists(item where 'CLOSED' == item.status)":                   "false",
		"exists(item where item.status != 'CLOSED')":                   "true",
		"exists(item where item.status == 'OPEN')":                     "unknown",
		"exists(item where 'OPEN' == item.status)":                     "unknown",
		"exists(item where item.status != 'OPEN')":                     "unknown",
		"exists(item where item.status == item.was)":                   "unknown",
		"exists(item where item.status == null)":                       "false",
		"exists(item where item.status != null)":                       "true",
		"count(item where item.status in ['OPEN','ROUTED']) == 1":      "true",
	} {
		got, err := oneOfEval(t, src, Row{"status": open, "was": open})
		var e *Error
		switch {
		case want == "unknown":
			if !errors.As(err, &e) || e.Code != CodeNullOperand {
				t.Errorf("%s: %v %v, want UNKNOWN", src, got, err)
			}
		case err != nil || got != (want == "true"):
			t.Errorf("%s: %v %v, want %s", src, got, err, want)
		}
	}
}

func TestOneOfOneIsThatValueAndOneOfNoneIsNeverAnswered(t *testing.T) {
	if got, err := oneOfEval(t, "exists(item where item.status == 'OPEN')", Row{"status": OneOf("OPEN")}); err != nil || !got {
		t.Errorf("one of one: %v %v", got, err)
	}
	for _, src := range []string{"exists(item where item.status in ['OPEN','ROUTED','CLOSED'])", "exists(item where item.status == 'OPEN')", "exists(item where item.status != 'OPEN')"} {
		if got, err := oneOfEval(t, src, Row{"status": OneOf()}); err == nil {
			t.Errorf("%s of none: %v, want UNKNOWN", src, got)
		}
	}
}

func TestOneOfKeepsItsOwnList(t *testing.T) {
	list := []string{"OPEN"}
	v := OneOf(list...)
	list[0] = "CLOSED"
	if got, err := oneOfEval(t, "exists(item where item.status == 'OPEN')", Row{"status": v}); err != nil || !got {
		t.Errorf("a list changed after the fact: %v %v", got, err)
	}
	if v.IsNull() || v.Kind != KindEnum {
		t.Errorf("%+v, want an Enum value", v)
	}
}
