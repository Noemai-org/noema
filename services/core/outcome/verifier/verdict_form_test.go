package verifier_test

// SEC-24 (A2130, A2016; REQ-VER-003, REQ-SEC-005; INV-03, INV-04; AGENT-15): the verifier writes a verdict as outcome-verdict.v2 (signed in the fixed-size digest form) only when the composition says so, that
// is when Outcome's signer is a managed one; otherwise as v1, exactly as before. The version is in the document the Signer is given to sign. SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

func TestAVerdictIsWrittenAsMajorTwoOnlyWhenTheCompositionSaysSo(t *testing.T) {
	for _, tc := range []struct {
		digest bool
		want   string
	}{{false, "1.0"}, {true, "2.0"}} {
		w := newWorld(t)
		cfg := w.config()
		cfg.VerdictDigestForm = tc.digest
		v, err := verifier.New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		w.v = v
		_, wr := w.decided(t)
		if got := wr.Verdict.Document["schema_version"]; got != tc.want {
			t.Errorf("digest form %v: the verdict is major %v, want %v", tc.digest, got, tc.want)
		}
	}
}
