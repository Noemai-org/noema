package operator_test

// UI-08 slice 2 (REQ-TRU-017, INV-12; A2021): the action hash of a mode change, as a token minted before the console existed carries it, stays byte for byte what it was. These bytes were
// computed from the code of the TRU-22 head (53aaf3b, before this slice) and are pinned here: a token minted today must verify tomorrow.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

func TestTheOldModeChangeHashIsPinnedByteForByte(t *testing.T) { // REQ-TRU-017, A2021 ("keep the existing mode-change hash byte for byte for old tokens")
	nb, na := contracts.CommonV2Timestamp("2026-12-25T08:00:00Z"), contracts.CommonV2Timestamp("2026-12-26T08:00:00Z")
	for _, c := range []struct {
		name  string
		req   contracts.ModeChangeRequestV1
		canon string
		hash  string
	}{
		{"plain", contracts.ModeChangeRequestV1{SchemaVersion: "1.0", CapabilityId: "tst.cap.example_write", ExpectedVersion: 3, ReadEnabled: true, WriteMode: "SHADOW"},
			`{"capability_id":"tst.cap.example_write","expected_version":3,"read_enabled":true,"schema_version":"1.0","segment":"","tenant_id":"ten_SYNTH01","write_mode":"SHADOW"}`,
			"sha256:c7558e4002a35e843fed78160c2fd19521abc9f053b0dfdb484f4f9a9db14938"},
		{"window", contracts.ModeChangeRequestV1{SchemaVersion: "1.0", CapabilityId: "tst.cap.example_write", ReadEnabled: false, WriteMode: "OFF", NotBefore: &nb, NotAfter: &na},
			`{"capability_id":"tst.cap.example_write","expected_version":0,"not_after":"2026-12-26T08:00:00Z","not_before":"2026-12-25T08:00:00Z","read_enabled":false,"schema_version":"1.0","segment":"","tenant_id":"ten_SYNTH01","write_mode":"OFF"}`,
			"sha256:24779fabf0360d34ee4e9b7567490bd449ff9906c0365dc7da81c6a2d52f223d"},
	} {
		got, err := operator.ActionHash("ten_SYNTH01", c.req)
		if err != nil || got != c.hash {
			t.Errorf("%s: hash %q (%v), pinned %q", c.name, got, err, c.hash)
		}
		if crypto.Hash([]byte(c.canon)) != c.hash {
			t.Errorf("%s: the pinned text does not hash to the pinned hash", c.name)
		}
	}
}
