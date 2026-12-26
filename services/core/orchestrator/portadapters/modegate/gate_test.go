package modegate_test

// TRU-21 (REQ-TRU-017, REQ-EXE-008; INV-03, INV-12, INV-17; SoT v1.18 §39): the two production gates over one real database. Trust asks before it issues a grant and binds it; Execution asks before it spends
// it. One test per rule of "Downgrade in flight" and "Mode config is versioned data". All data is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

func step(tenant string) recorder.ModeStep {
	return recorder.ModeStep{TenantID: tenant, CapabilityID: capID}
}

// checkGrant asks both of Execution's questions, E6b's and the spend's in its own transaction, and holds that they answer alike.
func checkGrant(w *world, tenant, grantID string) (controller.ModeAnswer, error) {
	w.t.Helper()
	g := controller.Grant{GrantID: grantID, TenantID: tenant, CapabilityID: capID}
	a, err := w.egate[tenant].Check(ctx(w.t), g)
	in, inErr := w.checkIn(tenant, g)
	if in != a || (inErr == nil) != (err == nil) {
		w.t.Errorf("E6b says %q, %v; the spend says %q, %v", a, err, in, inErr)
	}
	return a, err
}

func (w *world) checkIn(tenant string, g controller.Grant) (controller.ModeAnswer, error) {
	w.t.Helper()
	tx, err := w.exec[tenant].BeginTx(ctx(w.t), pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		w.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(w.t)) }()
	return w.egate[tenant].CheckIn(ctx(w.t), tx, g)
}

// countedTx counts the reads made in a transaction.
type countedTx struct {
	pgx.Tx
	reads int
}

func (c *countedTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	c.reads++
	return c.Tx.QueryRow(ctx, sql, args...)
}

// Both reads, the binding's and the setting's, are made in the spend's transaction: one made on the pool would take a second connection while the spend holds the first.
func TestBothReadsOfTheSpendAreInItsTransaction(t *testing.T) {
	w := newWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	id, _, err := w.issue(tenantA)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := w.exec[tenantA].Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	c := &countedTx{Tx: tx}
	if a, err := w.egate[tenantA].CheckIn(ctx(t), c, controller.Grant{GrantID: id, TenantID: tenantA, CapabilityID: capID}); err != nil || a != controller.ModeInForce || c.reads != 2 {
		t.Errorf("%q, %v, %d reads in the transaction; want IN_FORCE from two", a, err, c.reads)
	}
}

// The spend's question is answered from the spend's own transaction: one that is over gives an error, although the tenant's pool could still be read. No transaction is refused.
func TestTheSpendsQuestionIsReadInTheSpendsTransaction(t *testing.T) {
	w := newWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	id, _, err := w.issue(tenantA)
	if err != nil {
		t.Fatal(err)
	}
	g := controller.Grant{GrantID: id, TenantID: tenantA, CapabilityID: capID}
	tx, err := w.exec[tenantA].Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx(t)); err != nil {
		t.Fatal(err)
	}
	if a, err := w.egate[tenantA].CheckIn(ctx(t), tx, g); err == nil || a != "" {
		t.Errorf("a transaction that is over: %q, %v; want an error", a, err)
	}
	if a, err := w.egate[tenantA].CheckIn(ctx(t), nil, g); !errors.Is(err, modegate.ErrConfig) || a != "" {
		t.Errorf("no transaction: %q, %v", a, err)
	}
}

// issue is what Writer.Write does for one step: authorize, insert the grant, bind it.
func (w *world) issue(tenant string) (string, modes.Binding, error) {
	w.t.Helper()
	b, err := w.authorize(tenant, step(tenant))
	if err != nil {
		return "", modes.Binding{}, err
	}
	id := w.grant(tenant)
	return id, b, w.bind(tenant, id, b)
}

// REQ-TRU-017: a capability with no setting is inactive. Nothing issues a grant, and no setting appears by loading anything.
func TestNoSettingNoGrant(t *testing.T) {
	w := newWorld(t)
	_, err := w.authorize(tenantA, step(tenantA))
	if modes.CodeOf(err) != modes.CodeNoConfig || !errors.Is(err, modes.ErrRefused) {
		t.Fatalf("%v", err)
	}
}

// REQ-TRU-017 acceptance 1: only ASSISTED (with its approver) and GOVERNED issue a grant; OFF, READ and SHADOW do not.
func TestOnlyTheWriteModesIssueAGrant(t *testing.T) {
	w := newWorld(t)
	w.set(tenantA, 0, true, modes.WriteShadow)
	_, err := w.authorize(tenantA, step(tenantA))
	if modes.CodeOf(err) != modes.CodeModeInsufficient {
		t.Fatalf("SHADOW: %v", err)
	}
	w.lower(tenantA, true, modes.WriteOff)
	if _, err := w.authorize(tenantA, step(tenantA)); modes.CodeOf(err) != modes.CodeModeInsufficient {
		t.Fatalf("READ: %v", err)
	}
	w.lower(tenantA, false, modes.WriteOff)
	if _, err := w.authorize(tenantA, step(tenantA)); modes.CodeOf(err) != modes.CodeModeInsufficient {
		t.Fatalf("OFF: %v", err)
	}
}

// SoT §39 "Mode config is versioned data": the grant is bound to the version it was issued under, and Execution lets it through while that version stands.
func TestAGrantBoundToTheCurrentVersionDispatches(t *testing.T) {
	w := newWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	id, b, err := w.issue(tenantA)
	if err != nil || b.ConfigVersion != 1 || b.Effective != modes.Governed {
		t.Fatalf("%+v %v", b, err)
	}
	if a, err := checkGrant(w, tenantA, id); err != nil || a != controller.ModeInForce {
		t.Fatalf("%v %v", a, err)
	}
}

// REQ-TRU-017 acceptance 3: a mode change between the grant and the dispatch refuses the dispatch. A lowering, and a later re-raise to the same words, are both another version.
func TestAChangeAfterTheGrantRefusesTheDispatch(t *testing.T) {
	w := newWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	id, _, err := w.issue(tenantA)
	if err != nil {
		t.Fatal(err)
	}
	w.lower(tenantA, true, modes.WriteShadow) // version 2: a downgrade
	if a, err := checkGrant(w, tenantA, id); err != nil || a != controller.ModeChanged {
		t.Fatalf("after the downgrade: %v %v", a, err)
	}
	w.set(tenantA, 2, true, modes.WriteGoverned) // version 3: the same words as version 1
	if a, err := checkGrant(w, tenantA, id); err != nil || a != controller.ModeChanged {
		t.Fatalf("after the re-raise: %v %v", a, err)
	}
}

// SoT §39 "Downgrade in flight": pending grants issued before the downgrade refuse, and the next issuance refuses too.
func TestADowngradeRefusesPendingGrantsAndNewOnes(t *testing.T) {
	w := newWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	var ids []string
	for i := 0; i < 3; i++ {
		id, _, err := w.issue(tenantA)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	w.lower(tenantA, false, modes.WriteOff)
	for _, id := range ids {
		if a, _ := checkGrant(w, tenantA, id); a != controller.ModeChanged {
			t.Errorf("grant %s: %v", id, a)
		}
	}
	if _, err := w.authorize(tenantA, step(tenantA)); modes.CodeOf(err) != modes.CodeModeInsufficient {
		t.Errorf("a new grant after the downgrade: %v", err)
	}
}

// Fail closed: a grant with no binding (issued before the table existed, or by a path that did not bind) is refused; so is a binding of another capability than the grant's.
func TestAGrantWithNoBindingOrAnotherCapabilityIsRefused(t *testing.T) {
	w := newWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	unbound := w.grant(tenantA)
	if a, err := checkGrant(w, tenantA, unbound); err != nil || a != controller.ModeChanged {
		t.Errorf("unbound: %v %v", a, err)
	}
	id, _, err := w.issue(tenantA)
	if err != nil {
		t.Fatal(err)
	}
	a, err := w.egate[tenantA].Check(ctx(t), controller.Grant{GrantID: id, TenantID: tenantA, CapabilityID: "tst.cap.other_write"})
	if err != nil || a != controller.ModeChanged {
		t.Errorf("another capability: %v %v", a, err)
	}
}

// REQ-SEC-004: wrong tenant. One tenant's gate never sees another's grant or setting; the binding of a grant is its own tenant's.
func TestWrongTenant(t *testing.T) {
	w := newWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	w.set(tenantB, 0, true, modes.WriteGoverned)
	idA, _, err := w.issue(tenantA)
	if err != nil {
		t.Fatal(err)
	}
	// tenant B's execution gate asked about tenant A's grant: the row is invisible to it
	if a, err := w.egate[tenantB].Check(ctx(t), controller.Grant{GrantID: idA, TenantID: tenantB, CapabilityID: capID}); err != nil || a != controller.ModeChanged {
		t.Errorf("B's gate on A's grant (named as B's): %v %v", a, err)
	}
	if a, err := w.egate[tenantB].Check(ctx(t), controller.Grant{GrantID: idA, TenantID: tenantA, CapabilityID: capID}); err != nil || a != controller.ModeChanged {
		t.Errorf("B's gate on A's grant (named as A's): %v %v", a, err)
	}
	// tenant A's trust login cannot bind a grant to tenant B's setting, and cannot bind under B's name
	bB, err := w.authorize(tenantB, step(tenantB))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.bind(tenantA, w.grant(tenantA), bB); err == nil {
		t.Error("a binding naming tenant B's setting was stored under tenant A's login")
	}
}

// Forged config version: a binding names a version that exists, of the same tenant, capability and segment. A number nobody wrote is refused by the database.
func TestAForgedVersionCannotBeBound(t *testing.T) {
	w := newWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	b, err := w.authorize(tenantA, step(tenantA))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []int64{0, 2, 99} {
		forged := b
		forged.ConfigVersion = v
		if err := w.bind(tenantA, w.grant(tenantA), forged); err == nil {
			t.Errorf("version %d was bound", v)
		}
	}
	forged := b
	forged.Effective = modes.Shadow // a mode that issues no grant is not a binding
	if err := w.bind(tenantA, w.grant(tenantA), forged); err == nil {
		t.Error("a SHADOW binding was stored")
	}
}

// A binding is never edited or deleted, and a grant has one.
func TestABindingIsImmutableAndSingle(t *testing.T) {
	w := newWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	id, b, err := w.issue(tenantA)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.bind(tenantA, id, b); err == nil {
		t.Error("a second binding of one grant was stored")
	}
	for _, stmt := range []string{`UPDATE grant_mode_binding SET config_version = 1`, `DELETE FROM grant_mode_binding`, `TRUNCATE grant_mode_binding`} {
		if _, err := w.admin.Exec(ctx(t), stmt); err == nil {
			t.Errorf("%s was accepted", stmt)
		}
	}
	if _, err := w.exec[tenantA].Exec(ctx(t), `INSERT INTO grant_mode_binding (tenant_id, grant_id, capability_id, segment, config_version, effective_mode) VALUES ('ten_aa', 'grt_X', 'tst.cap.example_write', '', 1, 'GOVERNED')`); err == nil {
		t.Error("the execution login inserted a binding")
	}
}

// The window closing is a change without a new version: the grant stays bound to its version and the setting is no longer in force.
func TestAClosedWindowRefusesTheDispatch(t *testing.T) {
	w := newWorld(t)
	now := w.clk.Now()
	_, err := w.store.Set(ctx(t), corr, op(tenantA, modes.AssuranceStepUp), modes.Request{CapabilityID: capID, ExpectedVersion: 0, ReadEnabled: true, WriteMode: modes.WriteGoverned,
		Window: modes.Window{NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour)}})
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := w.issue(tenantA)
	if err != nil {
		t.Fatal(err)
	}
	if a, err := checkGrant(w, tenantA, id); err != nil || a != controller.ModeInForce {
		t.Fatalf("inside the window: %v %v", a, err)
	}
	w.clk.Advance(2 * time.Hour)
	if a, err := checkGrant(w, tenantA, id); err != nil || a != controller.ModeInactive {
		t.Errorf("after the window: %v %v", a, err)
	}
}

// A setting that cannot be read is an error, never "in force".
func TestAnUnreadableSettingIsAnError(t *testing.T) {
	w := newWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	id, _, err := w.issue(tenantA)
	if err != nil {
		t.Fatal(err)
	}
	dead, cancel := context.WithCancel(ctx(t))
	cancel()
	if a, err := w.egate[tenantA].Check(dead, controller.Grant{GrantID: id, TenantID: tenantA, CapabilityID: capID}); err == nil || a == controller.ModeInForce {
		t.Errorf("a cancelled read answered %v %v", a, err)
	}
}

// Both constructors refuse a missing part.
func TestTheConstructorsRefuseAMissingPart(t *testing.T) {
	if _, err := modegate.NewExecutionGate(nil, nil); err == nil {
		t.Error("an execution gate with nothing")
	}
	if _, err := modegate.NewTrustGate(nil, nil); err == nil {
		t.Error("a trust gate with nothing")
	}
	w := newWorld(t)
	if _, err := modegate.NewExecutionGate(w.exec[tenantA], nil); err == nil {
		t.Error("an execution gate with no clock")
	}
}

var _ pgx.Tx // the gates run on the caller's transaction
