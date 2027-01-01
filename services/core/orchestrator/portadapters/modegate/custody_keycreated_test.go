package modegate_test

// SEC-24 (A2017, A2131; REQ-SEC-005): the creation time of a key may be read on the caller's own transaction (the Trust login's), so the composition reads the signing_key rows without a login of its
// own. A reader that fails or finds no key leaves the rotation not in force. SYNTHETIC. Written before the fix and seen failing.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

func TestTheKeyCreationIsReadOnTheCallersTransaction(t *testing.T) {
	w := newRealWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	n := w.clk.Now().Add(-time.Minute)
	w.plant(t, tenantA, "OK", "OK", w.clk.Now().Add(-time.Minute), &n)
	var sawTx, sawIdentity bool
	k := w.custody(t, func(c *modegate.KeyCustodyConfig) {
		c.KeyCreated = func(context.Context, string) (time.Time, bool, error) {
			return time.Time{}, false, errors.New("SYNTHETIC: the plain reader must not be asked when the transaction's reader is given")
		}
		c.KeyCreatedIn = func(_ context.Context, tx pgx.Tx, identity string) (time.Time, bool, error) {
			sawTx, sawIdentity = tx != nil, identity == "core-trust" || identity == "core-execution"
			return w.clk.Now().Add(-24 * time.Hour), true, nil
		}
	})
	g := w.gatedBy(t, k, &alerts{})
	if b, err := w.authorizeWith(g, tenantA, ""); err != nil || b.Effective != modes.Governed || b.CustodyLapse {
		t.Fatalf("custody held through the transaction's reader: %+v %v", b, err)
	}
	if !sawTx || !sawIdentity {
		t.Errorf("the reader was not given the transaction and the identity: tx %v, identity %v", sawTx, sawIdentity)
	}
}

func TestAKeyCreationReaderOnTheTransactionThatFailsOrFindsNothingIsNoRotation(t *testing.T) {
	for name, read := range map[string]func(context.Context, pgx.Tx, string) (time.Time, bool, error){
		"fails": func(context.Context, pgx.Tx, string) (time.Time, bool, error) {
			return time.Time{}, false, errors.New("SYNTHETIC outage")
		},
		"no key":     func(context.Context, pgx.Tx, string) (time.Time, bool, error) { return time.Time{}, false, nil },
		"in future":  nil, // set below: a key dated after now is not a fresh key (a clock jump)
		"past limit": nil,
	} {
		w := newRealWorld(t)
		w.set(tenantA, 0, true, modes.WriteGoverned)
		n := w.clk.Now().Add(-time.Minute)
		w.plant(t, tenantA, "OK", "OK", w.clk.Now().Add(-time.Minute), &n)
		switch name {
		case "in future":
			read = func(context.Context, pgx.Tx, string) (time.Time, bool, error) {
				return w.clk.Now().Add(time.Second), true, nil
			}
		case "past limit":
			read = func(context.Context, pgx.Tx, string) (time.Time, bool, error) {
				return w.clk.Now().Add(-90*24*time.Hour - time.Second), true, nil
			}
		}
		g := w.gatedBy(t, w.custody(t, func(c *modegate.KeyCustodyConfig) { c.KeyCreatedIn = read }), &alerts{})
		if _, err := w.authorizeWith(g, tenantA, ""); modes.CodeOf(err) != modes.CodeApprovalRequired {
			t.Errorf("%s: GOVERNED stood: %v", name, err)
		}
	}
	w := newRealWorld(t)
	if _, err := modegate.NewKeyCustody(modegate.KeyCustodyConfig{Clock: w.clk, Timeout: time.Second}); err == nil {
		t.Error("a custody was built with no reader of the keys' creation at all")
	}
}

// The ceiling is exact: a key created exactly one ceiling ago stands, one second past does not (A2146).
func TestAKeyCreatedExactlyAtTheCeilingStandsAndOneSecondPastDoesNot(t *testing.T) {
	for age, held := range map[time.Duration]bool{90 * 24 * time.Hour: true, 90*24*time.Hour + time.Second: false} {
		w := newRealWorld(t)
		w.set(tenantA, 0, true, modes.WriteGoverned)
		n := w.clk.Now().Add(-time.Minute)
		w.plant(t, tenantA, "OK", "OK", w.clk.Now().Add(-time.Minute), &n)
		g := w.gatedBy(t, w.custody(t, func(c *modegate.KeyCustodyConfig) {
			c.KeyCreatedIn = func(context.Context, pgx.Tx, string) (time.Time, bool, error) {
				return w.clk.Now().Add(-age), true, nil
			}
		}), &alerts{})
		b, err := w.authorizeWith(g, tenantA, "cfe_ROLE")
		if err != nil || (b.Effective == modes.Governed) != held {
			t.Errorf("key age %s: %+v %v; want held=%v", age, b, err, held)
		}
	}
}
