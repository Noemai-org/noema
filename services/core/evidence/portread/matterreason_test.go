package portread_test

// A2158, OD-P-313 (PERD 27.2; REQ-EXE-005, INV-19): the reason of a case is read from its own row of a whole list, or it is not read. All data is SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/portread"
)

func TestTheReasonOfACaseIsItsOwnOrNone(t *testing.T) {
	row := func(id, reason any) any { return map[string]any{"case_id": id, "reason_code": reason} }
	list := func(complete any, rows ...any) map[string]any {
		return map[string]any{"items": rows, "complete": complete}
	}
	if got, err := portread.ReasonOfMatter(list(true, row("c1", "A"), row("c2", "B")), "c2"); err != nil || got != "B" {
		t.Errorf("%q, %v; want B", got, err)
	}
	for name, c := range map[string]struct {
		payload map[string]any
		id      string
	}{
		"no payload":                {nil, "c1"},
		"no list":                   {map[string]any{"complete": true}, "c1"},
		"not marked complete":       {list(false, row("c1", "A")), "c1"},
		"no marker":                 {map[string]any{"items": []any{row("c1", "A")}}, "c1"},
		"the marker is not true":    {list("true", row("c1", "A")), "c1"},
		"the list is empty":         {list(true), "c1"},
		"another case only":         {list(true, row("c2", "B")), "c1"},
		"no case is named":          {list(true, row("", "A")), ""},
		"the case is there twice":   {list(true, row("c1", "A"), row("c1", "A")), "c1"},
		"no reason":                 {list(true, map[string]any{"case_id": "c1"}), "c1"},
		"an empty reason":           {list(true, row("c1", "")), "c1"},
		"a reason that is a number": {list(true, row("c1", 7)), "c1"},
		"a row that is no object":   {list(true, "c1"), "c1"},
	} {
		if got, err := portread.ReasonOfMatter(c.payload, c.id); !errors.Is(err, portread.ErrMatterReason) || got != "" {
			t.Errorf("%s: %q, %v; want ErrMatterReason and no reason", name, got, err)
		}
	}
}
