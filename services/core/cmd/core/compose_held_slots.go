package main

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/slotkey"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// compose_held_slots.go gives Trust's T12 its view of the effect slots (EXE-05; REQ-EXE-009, INV-12, INV-31, INV-37). The slot of a step is the one its grant would name: the family the pack declares for
// the capability and the step's own target (compose_slot_facts.go). The read is the Execution side's, over the tenant's own execution login, and changes nothing.

// errHeldSlots is every failure to answer. Trust fails closed on it.
var errHeldSlots = errors.New("cmd/core: whether the effect slot is held cannot be read")

// heldSlots is intake.EffectSlots over the families of the tenant's packs and one slot view per tenant.
type heldSlots struct {
	router   *packRouter       // the tenants' pack sets; nil for the one pack of the process
	families map[string]string // the one pack's slot families, by capability ID
	views    map[string]slotReader
	timeout  time.Duration
}

var _ intake.EffectSlots = (*heldSlots)(nil)

// newHeldSlots reads what Trust needs from the packs; the views are plugged once the Execution side exists (plugHeldSlots). No pack gives nil: there is no slot to hold.
func newHeldSlots(pack *trustpack.Pack, router *packRouter, timeout time.Duration) (*heldSlots, error) {
	if router != nil {
		return &heldSlots{router: router, timeout: timeout}, nil
	}
	if pack == nil {
		return nil, nil
	}
	families, err := slotFamilies(pack.PackBytes())
	if err != nil {
		return nil, err
	}
	return &heldSlots{families: families, timeout: timeout}, nil
}

// plugHeldSlots gives the service the view. With no Execution side there is no slot and no write to send, so nothing is plugged.
func plugHeldSlots(svc *intake.Service, h *heldSlots, views map[string]slotReader) {
	if svc != nil && h != nil && len(views) > 0 {
		h.views = views
		svc.Slots = h
	}
}

// Held answers for the tenant's own slot. A tenant with no view, or a target that forms no key, is an error and never "not held".
func (h *heldSlots) Held(ctx context.Context, tenantID, capabilityID, targetRef string) (bool, error) {
	families := h.families
	if h.router != nil {
		rp, err := h.router.PackOfCapability(tenantID, capabilityID)
		if err != nil {
			return false, err
		}
		if families, err = slotFamilies(rp.Raw); err != nil {
			return false, err
		}
	}
	family, ok := families[capabilityID]
	if !ok {
		return false, nil
	}
	v := h.views[tenantID]
	if v == nil || h.timeout <= 0 {
		return false, errHeldSlots
	}
	key, err := slotkey.Derive(family, targetRef)
	if err != nil {
		return false, errHeldSlots
	}
	ctx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()
	return v.SlotHeld(ctx, tenantID, key)
}
