package controller_test

// EXE-14 slice 2 (A943, A890, A888; REQ-EXE-009; INV-03, INV-17, INV-31, INV-37). SYNTHETIC data only.
//
// Execution refuses a grant for a capability that declares `governed_write` (capability-descriptor.v3) when the grant has no `slot_key` or no `slot_epoch`. Only a grant of
// decision-grant.v2 carries them, so Execution also verifies a v2 grant under its own signing label (A889). A governed write reserves its slot in the spend transaction, and a slot
// that is not free is never dispatched.

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/signing/signingtest"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

func governedWorld(t *testing.T) (*World, *controller.Controller) {
	t.Helper()
	w := NewWorld([]byte("synthetic-simulation-key-not-a-secret"))
	w.GovernedWrite = true
	w.Qual = &connector.Qualification{Tier: connector.TierA, ExpiresAt: w.Clock.Now().Add(time.Hour)} // EXE-15: a governed write needs a current tier A qualification
	c := &controller.Controller{Clock: w.Clock, Keys: w.Registry(), Receipts: signingtest.Ring(t, 1), Grants: w, Bind: w, Reval: w, Ledger: w, Out: w, IDs: w, Quals: w}
	return w, c
}

// A943: a governed write whose grant lacks the slot key or the slot epoch is voided as a binding mismatch, with nothing spent and nothing dispatched; a v1 grant has neither.
func TestAGovernedWriteGrantWithoutASlotKeyOrEpochIsVoidedAsABindingMismatch(t *testing.T) {
	for _, tc := range []struct {
		name  string
		grant func(w *World, nb, exp time.Time) controller.SignedGrant
	}{
		{"a v1 grant, which has no slot", func(w *World, nb, exp time.Time) controller.SignedGrant { return w.IssueGrant(1, nb, exp) }},
		{"a v2 grant with no slot key and no epoch", func(w *World, nb, exp time.Time) controller.SignedGrant { return w.IssueSlotGrant(1, nb, exp, "", 0) }},
		{"a v2 grant with a slot key and no epoch", func(w *World, nb, exp time.Time) controller.SignedGrant {
			return w.IssueSlotGrant(1, nb, exp, "orig:TX1", 0)
		}},
		{"a v2 grant with an epoch and no slot key", func(w *World, nb, exp time.Time) controller.SignedGrant { return w.IssueSlotGrant(1, nb, exp, "", 1) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, c := governedWorld(t)
			now := w.Clock.Now()
			g := tc.grant(w, now.Add(-time.Minute), now.Add(10*time.Minute))
			w.Store(g)
			out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
			if err != nil || out.Void != controller.VoidBindingMismatch {
				t.Fatalf("void %q err %v, want %q", out.Void, err, controller.VoidBindingMismatch)
			}
			if s := w.Snapshot(); len(s.Dispatches) != 0 || len(s.Spent) != 0 || len(s.Effects) != 0 {
				t.Fatalf("a refused governed write is never spent or dispatched: %+v", s)
			}
		})
	}
}

// A943: a governed write with a slot key and a slot epoch goes through, and the spend command tells the Ledger to reserve the slot in its transaction.
func TestAGovernedWriteGrantWithASlotKeyAndEpochIsSpentOnceWithTheSlotReservation(t *testing.T) {
	w, c := governedWorld(t)
	now := w.Clock.Now()
	g := w.IssueSlotGrant(1, now.Add(-time.Minute), now.Add(10*time.Minute), "orig:TX1", 1)
	w.Store(g)
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || out.Receipt == nil || out.Void != "" {
		t.Fatalf("%+v %v", out, err)
	}
	if len(w.SpendCmds) != 1 || !w.SpendCmds[0].GovernedWrite || w.SpendCmds[0].Grant.SlotKey != "orig:TX1" || w.SpendCmds[0].Grant.SlotEpoch != 1 {
		t.Fatalf("the spend names the governed write and the grant's slot: %+v", w.SpendCmds)
	}
	if s := w.Snapshot(); len(s.Dispatches) != 1 {
		t.Fatalf("one dispatch: %+v", s)
	}
}

// A943: a capability that is not a governed write is not asked for a slot (a v1 grant stays valid), and the slot members exist only on schema major 2: a v1 grant that carries them is no grant.
func TestASlotIsAskedOnlyOfAGovernedWriteAndOnlyAV2GrantCarriesOne(t *testing.T) {
	w, c, g := setup(t)
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || out.Receipt == nil {
		t.Fatalf("a v1 grant for a capability that is not governed needs no slot: %+v %v", out, err)
	}
	if len(w.SpendCmds) != 1 || w.SpendCmds[0].GovernedWrite {
		t.Fatalf("an ordinary write does not reserve a slot: %+v", w.SpendCmds)
	}
	w2, c2, g2 := setup(t)
	g2.Grant.SlotKey, g2.Grant.SlotEpoch = "orig:TX1", 1 // schema_version stays 1.0
	g2 = w2.Resign(g2)
	w2.Store(g2)
	out, err = c2.Execute(ctx(t), TenantID, g2.Grant.GrantID)
	if err != nil || out.Void != controller.VoidBindingMismatch {
		t.Fatalf("a v1 grant that carries a slot is void: %q %v", out.Void, err)
	}
}

// A889: a grant is verified under the label of its own major. A v2 grant signed under the v1 label, a v1 grant signed under the v2 label and a grant of an unknown major verify as nothing.
func TestAGrantIsVerifiedUnderTheSigningLabelOfItsOwnMajor(t *testing.T) {
	for _, tc := range []struct {
		name string
		make func(w *World, nb, exp time.Time) controller.SignedGrant
	}{
		{"a v2 grant signed under the v1 label", func(w *World, nb, exp time.Time) controller.SignedGrant {
			g := w.IssueSlotGrant(1, nb, exp, "orig:TX1", 1)
			return w.SignWithMessage(g, crypto.GrantSigningMessage)
		}},
		{"a v1 grant signed under the v2 label", func(w *World, nb, exp time.Time) controller.SignedGrant {
			return w.SignWithMessage(w.IssueGrant(1, nb, exp), crypto.GrantV2SigningMessage)
		}},
		{"a grant of major 3", func(w *World, nb, exp time.Time) controller.SignedGrant {
			g := w.IssueSlotGrant(1, nb, exp, "orig:TX1", 1)
			g.Grant.SchemaVersion = "3.0"
			return w.SignWithMessage(g, crypto.GrantV2SigningMessage)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, c := governedWorld(t)
			now := w.Clock.Now()
			g := tc.make(w, now.Add(-time.Minute), now.Add(10*time.Minute))
			w.Store(g)
			out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
			if err != nil || out.Void != controller.VoidSignatureInvalid {
				t.Fatalf("void %q err %v, want %q", out.Void, err, controller.VoidSignatureInvalid)
			}
		})
	}
}

// A888, INV-37: when the slot is not free (taken by another holder, or held with the same key and to be verified by it, or already corrected) nothing is written, the grant is not
// voided and not spent, and nothing is dispatched.
func TestAGovernedWriteWhoseSlotIsNotFreeIsNeverDispatched(t *testing.T) {
	for _, answer := range []string{"REMEDY_SLOT_TAKEN", "VERIFY_BY_KEY", "ALREADY_CORRECTED"} {
		t.Run(answer, func(t *testing.T) {
			w, c := governedWorld(t)
			now := w.Clock.Now()
			g := w.IssueSlotGrant(1, now.Add(-time.Minute), now.Add(10*time.Minute), "orig:TX1", 1)
			w.Store(g)
			w.SlotAnswer = answer
			out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
			if err != nil || out.SlotHeld != answer || out.Void != "" || out.Receipt != nil {
				t.Fatalf("%+v %v, want SlotHeld %s and nothing else", out, err, answer)
			}
			if s := w.Snapshot(); len(s.Dispatches) != 0 || len(s.Spent) != 0 || len(s.Effects) != 0 {
				t.Fatalf("a held slot means no spend and no dispatch: %+v", s)
			}
			if len(w.Recovery) != 0 {
				t.Fatalf("a held slot is not a void grant: %v", w.Recovery)
			}
		})
	}
}
