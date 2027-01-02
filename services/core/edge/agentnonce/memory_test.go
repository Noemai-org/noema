package agentnonce_test

// ING-01 release 2 (design v4.3 §5.3 "Replay"; A2068, A2248; REQ-SEC-004; INV-12, INV-30): the Postgres nonce memory behind edge/proposalsig's Verifier. Every value is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/agentnonce"
	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
)

func TestMain(m *testing.M) { testpg.Main(m) }

const (
	key   = "agk_01JSYNTHETICKEY000000000"
	nonce = "c3ludGhldGljLW5vbmNlLTAwMDAwMQ" // SYNTHETIC
)

var until = time.Date(2026, 12, 26, 18, 0, 0, 0, time.UTC) // SYNTHETIC

func memories(t *testing.T) (a, b *agentnonce.Memory) {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if _, err := db.Migrate(c, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(c, `INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A'), ('ten_b', 'B')`); err != nil {
		t.Fatal(err)
	}
	return &agentnonce.Memory{Pool: testpg.EmitterLogin(t, admin, dsn, "ten_a", "core-edge"), Timeout: 10 * time.Second},
		&agentnonce.Memory{Pool: testpg.EmitterLogin(t, admin, dsn, "ten_b", "core-edge"), Timeout: 10 * time.Second}
}

func TestAPairIsClaimedOnceAndASecondClaimIsTheVerifiersReplay(t *testing.T) {
	a, b := memories(t)
	if err := a.Claim(context.Background(), key, nonce, until); err != nil {
		t.Fatalf("the first claim: %v", err)
	}
	if err := a.Claim(context.Background(), key, nonce, until); !errors.Is(err, proposalsig.ErrNonceUsed) {
		t.Fatalf("the second claim = %v, want ErrNonceUsed", err)
	}
	if err := b.Claim(context.Background(), key, nonce, until); err != nil {
		t.Fatalf("another tenant's claim of the same pair: %v (the tenant is the login's)", err)
	}
}

func TestAMemoryThatCannotAnswerIsNeverAnAcceptanceNorAReplay(t *testing.T) {
	a, _ := memories(t)
	a.Pool.Close()
	err := a.Claim(context.Background(), key, nonce, until)
	if err == nil || errors.Is(err, proposalsig.ErrNonceUsed) {
		t.Fatalf("a closed pool = %v, want an error that is not ErrNonceUsed (the Verifier answers ErrUnavailable)", err)
	}
	if err := (&agentnonce.Memory{Timeout: time.Second}).Claim(context.Background(), key, nonce, until); err == nil {
		t.Fatal("a memory with no pool accepted a claim")
	}
	if err := (&agentnonce.Memory{Pool: a.Pool}).Claim(context.Background(), key, nonce, until); err == nil {
		t.Fatal("a memory with no timeout accepted a claim")
	}
}
