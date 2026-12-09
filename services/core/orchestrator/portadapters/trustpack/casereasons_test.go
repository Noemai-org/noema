package trustpack_test

// STM-01 (A916, A1046; REQ-STM-001, REQ-EXE-001; INV-14, INV-16): the pack gives its case-reason catalogue, the one source of the idempotency key's reason code. The fixture is the
// committed synthetic pack at 1.x and at 2.x; a nil or zero Pack gives none.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
)

func TestCaseReasonsAnswerForAPackOfEitherMajor(t *testing.T) {
	for name, p := range map[string]*trustpack.Pack{"v1": loadReal(t), "v2": loadV2(t)} {
		reasons, err := p.CaseReasons()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !reasons.Has("PAYMENT_STATUS_QUERY") {
			t.Fatalf("%s: a code of the pack's case_reasons is not in the catalogue", name)
		}
		if reasons.Has("NOT_A_REASON") || reasons.Has("") {
			t.Fatalf("%s: a code the pack does not list is in the catalogue", name)
		}
	}
}

func TestCaseReasonsRefuseAnUnusablePack(t *testing.T) {
	var none *trustpack.Pack
	if _, err := none.CaseReasons(); !errors.Is(err, trustpack.ErrConfig) {
		t.Fatalf("a nil pack must refuse with ErrConfig, got %v", err)
	}
}
