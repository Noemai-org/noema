package effectread_test

// EVD-07 (REQ-VER-001; INV-19, INV-37, INV-38): an answer whose class and rows contradict each other is malformed. FOUND with nothing found would otherwise be read as a proven absence.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/effectread"
	outcomeverifier "github.com/Noemai-org/noema/services/core/outcome/verifier"
)

func TestEffectReaderAClassThatContradictsItsRowsIsMalformed(t *testing.T) {
	for name, got := range map[string]effect{
		"found with no row":           {class: effectread.Found},
		"found with an empty list":    {class: effectread.Found, rows: []map[string]any{}},
		"proven absent with a row":    {class: effectread.Absent, rows: found().rows},
		"proven absent, an empty row": {class: effectread.Absent, rows: []map[string]any{{}}},
	} {
		pg, err := effectread.Reader{Entity: "made", Src: &fakeEffects{got: got}}.FindRecords(t.Context(), effectQuery(true))
		var re *outcomeverifier.ReadError
		if !errors.As(err, &re) || re.Kind != outcomeverifier.ReadMalformed || pg.Complete {
			t.Errorf("%s: %+v, %v; want MALFORMED", name, pg, err)
		}
	}
}
