package export

// A1072, A1067, INV-14: a person's own act is exported under the neutral actor the principal's kind gives. A v1..v4 event stores the end user under its v1..v4 name and the export keeps printing
// exactly that for it; a v5 event will store `end_user` and prints that. An approver reads as an operator and every other kind as the system, as before. SYNTHETIC data.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

func TestTheNeutralActorOfAnEndUserIsTheStoredKindForAnyVersion(t *testing.T) {
	stored := chain.StoredKind(chain.KindEndUser)
	for principal, want := range map[string]string{
		stored + ":usr_synth_014":            stored, // an existing v1..v4 event: the printed value is unchanged
		chain.KindEndUser + ":usr_synth_015": chain.KindEndUser,
		"operator:usr_synth_020":             "operator",
		"approver:usr_synth_021":             "operator",
		"auditor:usr_synth_022":              "system",
		"regulator:usr_synth_023":            "system",
		"admin:usr_synth_024":                "system",
		"":                                   "system",
	} {
		if got := neutralActor("INPUT_RECEIVED", "core-edge", principal); got != want {
			t.Errorf("neutralActor(INPUT_RECEIVED, %q) = %q, want %q", principal, got, want)
		}
	}
}
