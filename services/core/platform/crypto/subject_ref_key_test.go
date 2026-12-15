package crypto_test

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// EXE-17 (N5; SoT §35.5, REQ-EXE-012; SYNTHETIC): the idempotency key's subject field is `SubjectRef`. The derivation is byte-identical to the one that took a transaction ID:
// each row is the key the code produced before the rename, computed independently from the PERD §27.2 recipe (4-byte big-endian length, then the UTF-8 bytes, per field).
var subjectRefKeyVectors = []struct{ tenant, principal, subject, action, reason, scope, epoch, key string }{
	{"ten_a", "usr_1", "TX1", "sim.action.create_case", "CREDIT_MISSING", "sim.pol", "0", "idk_v1_cc824fd1b5348d11bb08dcd8b296c3f7222a4de960f299ca656b2c193a25027b"},
	{"ten_b", "usr_22", "txn_9f3a", "fin.cap.reverse_failed_debit", "DEBIT_FAILED", "fin.pol", "3", "idk_v1_0068aa8be0e3d273d1b4e3a0785f5ff5e1ba156f7c1dde9842685dff2d992785"},
	{"ten_a", "usr_1", "", "ESCALATE_CASE", "", "", "", "idk_v1_b9bcbc26ae6da55a1074c1b6066bfad21a855f766cb4ab4fd429dba02c876ddc"},
	{"ten_é", "usr_1", "txü1", "A:B", "r", "p", "1", "idk_v1_f075f9eeeb390b6dda2af32b9d294bd3995a87f0e25d469e80474db3d435ac1e"},
	{"ten_a", "usr_1", "TX1", "sim.action.create_case", "CREDIT_MISSING", "sim.pol", "1", "idk_v1_d4b35da318a69ca033f473c69944314183d887bd1c9701cce4cc9decf3cab24f"},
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
