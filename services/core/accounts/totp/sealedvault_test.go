package totp_test

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/accounts/totp"
	"github.com/Noemai-org/noema/services/core/accounts/totp/seal"
)

type memRows struct {
	mu        sync.Mutex
	sealed    map[string]string
	confirmed map[string]bool
	spent     map[string]bool
}

func newRows() *memRows {
	return &memRows{sealed: map[string]string{}, confirmed: map[string]bool{}, spent: map[string]bool{}}
}
func (r *memRows) PutSealed(_ context.Context, id, sealed, _ string, _ time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.confirmed[id] {
		return false, nil
	}
	r.sealed[id] = sealed
	return true, nil
}
func (r *memRows) GetSealed(_ context.Context, id string) (string, bool, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.sealed[id]
	return s, r.confirmed[id], ok, nil
}
func (r *memRows) ConfirmSealed(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.confirmed[id] = true
	return nil
}
func (r *memRows) SpendCounter(_ context.Context, id string, c uint64) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := id + "/" + string(rune(c))
	if r.spent[k] {
		return false, nil
	}
	r.spent[k] = true
	return true, nil
}

func sealedVault(t *testing.T, rows *memRows) *totp.SealedVault {
	t.Helper()
	s, err := seal.New("k1", map[string][]byte{"k1": bytes.Repeat([]byte{9}, 32)})
	if err != nil {
		t.Fatal(err)
	}
	v, err := totp.NewSealedVault(rows, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// R55: what reaches the database is the sealed value, never the secret; the secret comes back only for the account it was sealed for, and only once confirmed for sign-in.
func TestTheDatabaseOnlyEverSeesTheSealedSecret(t *testing.T) {
	rows := newRows()
	v := sealedVault(t, rows)
	ctx := context.Background()
	if ok, err := v.Stage(ctx, "acc_1", "JBSWY3DPEHPK3PXP", t0); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if strings.Contains(rows.sealed["acc_1"], "JBSWY3DPEHPK3PXP") {
		t.Fatal("the secret was stored in the clear")
	}
	if _, ok, _ := v.Secret(ctx, "acc_1"); ok {
		t.Fatal("a staged secret was readable for sign-in")
	}
	if s, ok, _ := v.Staged(ctx, "acc_1"); !ok || s != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("staged: %q %v", s, ok)
	}
	_ = v.Confirm(ctx, "acc_1")
	if s, ok, _ := v.Secret(ctx, "acc_1"); !ok || s != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("confirmed: %q %v", s, ok)
	}
	if ok, _ := v.Stage(ctx, "acc_1", "OTHER", t0); ok {
		t.Fatal("an enrolled account was re-staged")
	}
}

// A row copied to another account does not open there.
func TestASealedRowMovedToAnotherAccountIsAnError(t *testing.T) {
	rows := newRows()
	v := sealedVault(t, rows)
	ctx := context.Background()
	_, _ = v.Stage(ctx, "acc_1", "JBSWY3DPEHPK3PXP", t0)
	_ = v.Confirm(ctx, "acc_1")
	rows.sealed["acc_2"], rows.confirmed["acc_2"] = rows.sealed["acc_1"], true
	if s, ok, err := v.Secret(ctx, "acc_2"); ok || err == nil || s != "" {
		t.Fatalf("a moved row: %q %v %v", s, ok, err)
	}
}
