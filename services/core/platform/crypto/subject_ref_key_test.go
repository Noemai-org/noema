package crypto_test

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// EXE-17 (N5; SoT §35.5, REQ-EXE-012; SYNTHETIC): the idempotency key's subject field is `SubjectRef`. The derivation is byte-identical to the one that took a transaction ID:
// each row is the key the code produced before the rename, computed independently from the PERD §27.2 recipe (4-byte big-endian length, then the UTF-8 bytes, per field).
var subjectRefKeyVectors = []struct{ tenant, principal, subject, action, reason, scope, epoch, key string }{
	{"ten_a", "usr_1", "TX1", "sim.action.create_case", "REASON_MISSING", "sim.pol", "0", "idk_v1_9398dbdce5167a8e8c5edda5b11eb2bb17d07176603cd3ce6e0dcd9813493509"},
	{"ten_b", "usr_22", "txn_9f3a", "zz.cap.act_one", "STEP_FAILED", "zz.pol", "3", "idk_v1_b9be558cfae6b9e96ca46c309b791f8769039ae810b21b79faebc3d759df690c"},
	{"ten_a", "usr_1", "", "ESCALATE_CASE", "", "", "", "idk_v1_b9bcbc26ae6da55a1074c1b6066bfad21a855f766cb4ab4fd429dba02c876ddc"},
	{"ten_é", "usr_1", "txü1", "A:B", "r", "p", "1", "idk_v1_f075f9eeeb390b6dda2af32b9d294bd3995a87f0e25d469e80474db3d435ac1e"},
	{"ten_a", "usr_1", "TX1", "sim.action.create_case", "REASON_MISSING", "sim.pol", "1", "idk_v1_d854187d00f84271f23cc3973a0b364a2568de60beb0cdd6b23b29bb15051449"},
}

func TestTheKeyIsByteIdenticalAfterTheSubjectRefRename(t *testing.T) {
	for _, v := range subjectRefKeyVectors {
		got := crypto.IdempotencyKey(crypto.IdempotencyKeyFields{TenantID: v.tenant, PrincipalID: v.principal, SubjectRef: v.subject, LogicalAction: v.action,
			ReasonCode: v.reason, PolicyScope: v.scope, LogicalResolutionEpoch: v.epoch})
		if got != v.key {
			t.Errorf("%q: got %s, want %s", v.subject, got, v.key)
		}
	}
}
