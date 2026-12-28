package main

// REC-07 / REQ-AUD-007 (A2301 to A2306; PERD 32.4): the verifier the command builds reads the Record's evidence of a correction with the verification login it already holds (record_verify, read-only),
// so a correction the Record holds is honoured and one it does not hold is not. With no port a correction is never honoured, so the wiring is what makes the recovery work at all.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/record/verify"
)

func TestTheCommandsVerifierReadsTheRecordsEvidenceOfACorrection(t *testing.T) {
	r := pgDatabase{}.verifier(nil, nil, nil, nil, nil, nil)
	v, ok := r.(*verify.Verifier)
	if !ok {
		t.Fatalf("the runner is %T, want *verify.Verifier", r)
	}
	if _, ok := v.Corrections.(verify.RecordEvidence); !ok {
		t.Fatalf("Corrections is %T, want verify.RecordEvidence: with no port no correction is ever honoured", v.Corrections)
	}
}

// SR on #1882: the keys pinned outside the database reach the verifier; the command never reads the root of trust from the database it defends.
func TestThePinnedKeysReachTheVerifier(t *testing.T) {
	pin := []verify.PinnedKey{{KeyID: "core-record.ed25519.1", Identity: "core-record", Public: make([]byte, 32)}}
	v, ok := pgDatabase{}.verifier(nil, nil, nil, nil, nil, pin).(*verify.Verifier)
	if !ok || len(v.PinnedCorrectionKeys) != 1 || v.PinnedCorrectionKeys[0].KeyID != "core-record.ed25519.1" {
		t.Fatalf("the verifier holds %+v, want the pinned key it was given", v)
	}
}
