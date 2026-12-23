package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/Noemai-org/noema/services/core/evidence/epochport"
	interpreterport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/interpreter"
	"github.com/Noemai-org/noema/services/core/trust/packset"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
	"github.com/Noemai-org/noema/services/core/trust/reconcile/mapping"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
	"github.com/Noemai-org/noema/services/core/understanding/resume"
)

// compose_packunderstanding.go makes the Understanding half and the Evidence parts per pack, for a tenant bound to several (A1361; REQ-INT-001, REQ-INT-002, REQ-TRU-016, REQ-CTX-003;
// INV-02, INV-12, INV-14, INV-16; AGENT-09, AGENT-13, AGENT-16).
//
// Until now the half was built from the ONE pack of NOEMA_PACK_DIR. A tenant's pack set holds several verified packs (trust/packset). For each pack of each tenant's set this file builds, from the
// bytes the set verified and from nothing read again, the schema gate (PackView), the required slots, the epoch parts, the reconciliation rule set and the evidence mapping with its scope. The
// pack of a turn is the one the CONVERSATION DECLARED (the `pack_ref` of the start body), checked against the packs the tenant is bound to; it is never taken from the model or from the text.
// A declared pack that is not one of them, and no declaration for a tenant bound to more than one pack, are refused with one error (interpreterport.ErrPackRef) before anything is sent.
//
// A tenant with no set keeps the one pack of NOEMA_PACK_DIR (the legacy half), unchanged. A tenant bound to exactly one pack needs no declaration and is served by that pack.
//
// The set's ref is `<vertical>@<major>`; a pack's own reference is `<id>@<x.y.z>` (the form a compile request and the declaration carry). They are tied here: the pack's id must be the vertical
// and its major version the set's, or the pack is not built.

// packBuildLimits are the bounds a pack is parsed under, from the settings the legacy half reads (NOEMA_PACK_MAX_BYTES, NOEMA_PACK_MAX_DEPTH and the model response bound).
type packBuildLimits struct{ MaxBytes, MaxDepth, GateBytes int }

// packParts is everything Understanding and Evidence need of one pack.
type packParts struct {
	SetRef   string // `<vertical>@<major>`, as the tenant's binding names it; "" for the legacy pack
	Ref      string // `<id>@<x.y.z>`, as the pack file says it
	Pack     []byte
	Required interpreterport.Required
	View     understanding.PackView
	Gate     *understanding.Gate
	Subject  func(understanding.AdmittedIntent) (string, bool)
	Epochs   interpreter.Epochs
	RuleSet  *reconcile.RuleSet
	Mapping  *mapping.Mapping
	Limits   map[string][]byte // the pack's limits files, by the path the manifest pinned, as the set holds them
	// PriorityRouting is the pack's priority routing member as the set holds it; nil when the manifest pins none (TRU-06), and for the legacy pack, whose routing the Trust inputs read from the verified pack.
	PriorityRouting []byte
}

var errPackParts = errors.New("cmd/core: a pack of the tenant's set cannot be built for Understanding")

// loadPackParts builds the parts of one pack of a set. It reads the set's verified members only.
func loadPackParts(set packset.Set, setRef string, lim packBuildLimits, epoch *epochport.Setup) (packParts, error) {
	fail := func(part string, cause error) (packParts, error) {
		return packParts{}, fmt.Errorf("%w: the %s", errPackParts, part) // the cause can quote the pack (AGENT-13): it is kept out of the text
	}
	member := func(name string) ([]byte, bool) { return set.Member(setRef, name) }
	raw, ok := member("pack")
	if !ok {
		return fail("pack file", nil)
	}
	view, err := understanding.NewPackView(raw)
	if err != nil {
		return fail("pack view", err)
	}
	id, version := view.Ref()
	vertical, major, _ := strings.Cut(setRef, "@")
	if id != vertical || !strings.HasPrefix(version, major+".") {
		return fail("reference (the pack names another vertical or major version than its binding)", nil)
	}
	subject, epochs, err := epochParts(view, epoch)
	if err != nil {
		return fail("epoch port", err)
	}
	gate, err := understanding.NewGate(lim.GateBytes, view)
	if err != nil {
		return fail("schema gate", err)
	}
	required, err := interpreterport.RequiredFromPack(raw)
	if err != nil {
		return fail("required slots", err)
	}
	rulesRaw, ok := member("recon_rules")
	if !ok {
		return fail("reconciliation rules", nil)
	}
	ruleSet, err := reconcile.ParseRuleSet(rulesRaw)
	if err != nil {
		return fail("rule set", err)
	}
	sources, err := evidenceSources(raw)
	if err != nil {
		return fail("evidence sources", err)
	}
	scope, err := mapping.ScopeFromDescriptors(raw)
	if err != nil {
		return fail("evidence descriptors", err)
	}
	mapRaw, ok := member("evidence_mapping")
	mapID, okID := member("evidence_mapping_id")
	if !ok || !okID {
		return fail("evidence mapping", nil)
	}
	m, err := mapping.Parse(mapRaw, ruleSet, sources, string(mapID), mapping.Limits{MaxBytes: lim.MaxBytes, MaxDepth: lim.MaxDepth}, mapping.WithScope(scope))
	if err != nil {
		return fail("evidence mapping", err)
	}
	limits := map[string][]byte{}
	for _, name := range set.MemberNames(setRef) {
		if path, isLimits := strings.CutPrefix(name, "limits:"); isLimits {
			limits[path], _ = member(name)
		}
	}
	priorities, _ := member("priority_routing")
	return packParts{SetRef: setRef, Ref: id + "@" + version, Pack: raw, Required: required, View: view, Gate: gate, Subject: subject, Epochs: epochs, RuleSet: ruleSet, Mapping: m, Limits: limits, PriorityRouting: priorities}, nil
}

// tenantPack is the Interpreter (and the parts) of one pack of one tenant.
type tenantPack struct {
	Parts    packParts
	Interp   *interpreter.Interpreter
	Resolver resume.Resolver
}

// packRegistry holds, for each tenant with a set, the packs the tenant is bound to, and the legacy pack of the tenants with none. It is the port's Packs and the Interpreter the port calls: the
// compile request's pack reference picks the instance.
type packRegistry struct {
	mu      sync.RWMutex
	legacy  packParts
	legacyI map[string]*interpreter.Interpreter // the legacy Interpreter of each tenant that has an orchestrator login
	tenants map[string]map[string]tenantPack    // tenant -> full pack ref -> the pack of its set
	setRefs map[string][]string                 // tenant -> the set refs the tenant's set was given, for the diagnostic of a refused declaration
}

var (
	_ interpreterport.Packs       = (*packRegistry)(nil)
	_ interpreterport.Interpreter = (*packRegistry)(nil)
)

func newPackRegistry(legacy packParts) *packRegistry {
	return &packRegistry{legacy: legacy, legacyI: map[string]*interpreter.Interpreter{}, tenants: map[string]map[string]tenantPack{}}
}

// bind builds the packs of each tenant's set (loadPackParts) and gives each its Interpreter with make. It swaps them in whole: on any error nothing changes and the tenants keep what they had.
func (r *packRegistry) bind(sets map[string]packset.Set, lim packBuildLimits, epoch *epochport.Setup, make func(tenant string, p packParts) (tenantPack, error)) error {
	next := map[string]map[string]tenantPack{}
	nextRefs := map[string][]string{}
	for tenant, set := range sets {
		nextRefs[tenant] = set.Refs()
		packs := map[string]tenantPack{}
		for _, ref := range set.Refs() {
			p, err := loadPackParts(set, ref, lim, epoch)
			if err != nil {
				return err
			}
			if _, dup := packs[p.Ref]; dup {
				return errPackParts
			}
			tp, err := make(tenant, p)
			if err != nil {
				return err
			}
			packs[p.Ref] = tp
		}
		if len(packs) == 0 {
			return errPackParts
		}
		next[tenant] = packs
	}
	r.mu.Lock()
	r.tenants, r.setRefs = next, nextRefs
	r.mu.Unlock()
	return nil
}

// Select is the port's choice of pack (interpreterport.Packs).
func (r *packRegistry) Select(tenantID, declared string) (interpreterport.Pack, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if set, bound := r.tenants[tenantID]; bound {
		if declared == "" && len(set) == 1 {
			for _, only := range set {
				return interpreterport.Pack{Ref: only.Parts.Ref, Required: only.Parts.Required}, nil
			}
		}
		if tp, ok := set[declared]; ok && declared != "" {
			return interpreterport.Pack{Ref: tp.Parts.Ref, Required: tp.Parts.Required}, nil
		}
		return interpreterport.Pack{}, interpreterport.ErrPackRef
	}
	if declared == "" || declared == r.legacy.Ref {
		return interpreterport.Pack{Ref: r.legacy.Ref, Required: r.legacy.Required}, nil
	}
	return interpreterport.Pack{}, interpreterport.ErrPackRef
}

// Interpret calls the Interpreter of the tenant's pack that the compile request names (interpreterport.Interpreter).
func (r *packRegistry) Interpret(ctx context.Context, in interpreter.Input) (interpreter.Result, error) {
	r.mu.RLock()
	set, bound := r.tenants[in.Session.TenantID]
	tp, ok := set[in.Request.PackRef]
	legacy := r.legacyI[in.Session.TenantID]
	legacyRef := r.legacy.Ref
	r.mu.RUnlock()
	switch {
	case bound && ok && tp.Interp != nil:
		return tp.Interp.Interpret(ctx, in)
	case !bound && legacy != nil && in.Request.PackRef == legacyRef:
		return legacy.Interpret(ctx, in)
	}
	return interpreter.Result{}, ErrNoInterpreterForTenant
}

// PartsOf gives the parts of the pack of the tenant's set that declares the intent node, for the Evidence and Trust wiring; the legacy pack's for a tenant with no set.
func (r *packRegistry) PartsOf(tenantID, node string) (packParts, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if set, bound := r.tenants[tenantID]; bound {
		for _, tp := range set {
			if _, has := tp.Parts.Required.RequiredSlots(node); has {
				return tp.Parts, true
			}
		}
		return packParts{}, false
	}
	if _, has := r.legacy.Required.RequiredSlots(node); has {
		return r.legacy, true
	}
	return packParts{}, false
}

// PartsOfSetRef gives the parts of the pack with this exact set ref in the tenant's set (`<vertical>@<major>`); a tenant with no set, and a ref that is not in it, give none.
func (r *packRegistry) PartsOfSetRef(tenantID, setRef string) (packParts, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, tp := range r.tenants[tenantID] {
		if tp.Parts.SetRef == setRef {
			return tp.Parts, true
		}
	}
	return packParts{}, false
}
