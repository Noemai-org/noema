package main

// compose_compensation.go puts compensation precedence in front of E7's revalidator (RES-04; A794, A1965; REQ-RES-004, US-13; INV-03, INV-12, INV-16, INV-17, INV-19). The grant's
// target is read again and reconciled just before the spend, through the tenant's own Evidence adapter: never the sealed snapshot, never a model. An observed compensation voids the grant as a changed
// state, whatever the pack lists. Anything that leaves the state in doubt is an error, and the Controller then voids the grant as a revalidation that could not be made. On a target that a contradiction
// freezes, only a step the pack lists for a frozen target goes on (INV-20, A2119); in any other doubt the pack's own case steps go on too, as they did before (A2048).

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// factTargetVersion is the changed fact named when the target's version is no longer the one the grant was issued against.
const factTargetVersion = "target_version"

// The errors carry no tenant, reference, status or payload (AGENT-13).
var (
	errCompensationPack   = errors.New("cmd/core: the grant's pack is not one the write path serves")
	errCompensationSource = fmt.Errorf("cmd/core: a revalidation: %w", controller.ErrNoTargetReader)
	errCompensationPort   = errors.New("cmd/core: the check before a write cannot see the readers behind this evidence port")
	errCompensationState  = errors.New("cmd/core: the state of the grant's target is not settled by a fresh read")
)

// freshTargets reads and reconciles one target now; *readseal.Adapter is the real one.
type freshTargets interface {
	Fresh(ctx context.Context, s orchestrator.Session, correlationID, targetRef string) (readseal.FreshRead, error)
}

// kindReads is the reader of one resource kind.
type kindReads struct {
	kind  string
	reads freshTargets
}

// compensationRevalidator is controller.Precedence bound to each grant: the allow-list is that of the pack the grant names, and the read is of the grant's own target as its own principal.
type compensationRevalidator struct {
	inner   controller.Revalidator
	targets map[string][]kindReads // by tenant
	allowed map[string]doubtSteps  // by pack reference
}

// doubtSteps is the steps of one pack that may go on while the state of their target is in doubt, each list in order.
type doubtSteps struct {
	frozen  []string // on a target that a contradiction freezes: the pack's `allowed_under_freeze`
	unknown []string // in any other doubt: that list and the pack's case steps
}

func (d doubtSteps) equal(o doubtSteps) bool {
	return slices.Equal(d.frozen, o.frozen) && slices.Equal(d.unknown, o.unknown)
}

var _ controller.Revalidator = compensationRevalidator{}

// writePathRevalidatorOf puts the compensation read in front of next. An absent revalidator stays the named gap it is, and with no served pack there is no write path to protect. A tenant whose
// target nothing can read keeps the check: its writes are refused at E7, except the pack's steps for a state that is not known.
func writePathRevalidatorOf(next controller.Revalidator, evidence orchestrator.Evidence, packs []*trustpack.Pack) (controller.Revalidator, error) {
	if absent(next) || len(packs) == 0 {
		return next, nil
	}
	allowed := map[string]doubtSteps{}
	for _, p := range packs {
		steps, err := doubtStepsOf(p)
		if err != nil {
			return nil, err
		}
		if prev, ok := allowed[p.Ref()]; ok && !prev.equal(steps) {
			return nil, errWritePackConflict
		}
		allowed[p.Ref()] = steps
	}
	targets, known := freshTargetsOf(evidence)
	if !known {
		return nil, errCompensationPort
	}
	return compensationRevalidator{inner: next, targets: targets, allowed: allowed}, nil
}

// doubtStepsOf reads both lists from the pack. The case steps are the capabilities it binds to opening, routing and adding evidence to a case (A1949): internal writes that move no money and that a person needs
// most when the state is not known. LOG_REFERENCE is not one of them: it goes out in a doubt only when the pack lists it (A1965).
func doubtStepsOf(p *trustpack.Pack) (doubtSteps, error) {
	frozen, err := allowedOnFrozen(p)
	if err != nil {
		return doubtSteps{}, err
	}
	bound, err := archetypesOf(p.PackBytes())
	if err != nil {
		return doubtSteps{}, err
	}
	slices.Sort(frozen)
	d := doubtSteps{frozen: frozen, unknown: slices.Clone(frozen)}
	for _, kind := range []archetype{opensTarget, routesTarget, addsEvidence} {
		if id, ok := bound[kind]; ok {
			d.unknown = append(d.unknown, id)
		}
	}
	slices.Sort(d.unknown)
	d.unknown = slices.Compact(d.unknown)
	return d, nil
}

// allowedOnFrozen is the pack's one list of steps for a frozen target (`allowed_under_freeze`, A794, A2119). A pack with no limits files, or whose limits name no list, allows nothing.
func allowedOnFrozen(p *trustpack.Pack) ([]string, error) {
	files := p.LimitsFiles()
	if len(files) == 0 {
		return nil, nil
	}
	_, doc, err := trustLimitsOf(packload.Pack{Pack: p.PackBytes(), Limits: files})
	if err != nil || doc.AllowedUnderFreeze == nil {
		return nil, err
	}
	return slices.Clone(*doc.AllowedUnderFreeze), nil
}

// freshTargetsOf gives each tenant's Evidence adapters by the resource kind they read. An absent port has none. A port that is not one of the composed ones is not known: whatever wraps the readers
// must be named here, or the check would have no reader and no one would see it (SR2 on noema#1830).
func freshTargetsOf(evidence orchestrator.Evidence) (map[string][]kindReads, bool) {
	out := map[string][]kindReads{}
	add := func(tenant string, e orchestrator.Evidence) bool {
		if isNilValue(e) {
			return true
		}
		a, ok := e.(*readseal.Adapter)
		if ok {
			out[tenant] = append(out[tenant], kindReads{kind: a.ResourceKind, reads: a})
		}
		return ok
	}
	if isNilValue(evidence) {
		return out, true
	}
	switch e := evidence.(type) {
	case evidenceGate:
		return freshTargetsOf(e.base)
	case tenantEvidence:
		for tenant, a := range e {
			if !add(tenant, a) {
				return nil, false
			}
		}
	case routedEvidence:
		base, known := freshTargetsOf(e.base)
		if !known {
			return nil, false
		}
		out = base
		for tenant, nodes := range e.byNode {
			for _, node := range slices.Sorted(maps.Keys(nodes)) {
				if !add(tenant, nodes[node]) {
					return nil, false
				}
			}
		}
	default:
		return nil, false
	}
	return out, true
}

// kindOf is the resource kind of a reference, `<kind>:<id>`; Fresh checks the whole of it.
func kindOf(ref string) string {
	kind, _, _ := strings.Cut(ref, ":")
	return kind
}

// Revalidate implements controller.Revalidator.
func (r compensationRevalidator) Revalidate(ctx context.Context, g controller.Grant, step controller.PlanStep) (controller.Revalidation, error) {
	allowed, ok := r.allowed[g.PackVersion]
	if !ok {
		return controller.Revalidation{}, errCompensationPack
	}
	read := &targetRead{grant: g, from: r.targets[g.TenantID]}
	return controller.Precedence{Inner: movedTarget{read: read, goesOn: slices.Contains(allowed.unknown, step.CapabilityID), inner: r.inner}, Compensations: read, AllowedFrozen: allowed.frozen, AllowedInDoubt: allowed.unknown}.Revalidate(ctx, g, step)
}

// targetRead is the fresh read of one grant's target.
type targetRead struct {
	grant controller.Grant
	from  []kindReads
	moved bool // the target's version is not the grant's
}

var _ controller.CompensationReader = (*targetRead)(nil)

// Compensated implements controller.CompensationReader for the grant it was built for, and for no other tenant or target (INV-12). Every reader of the target's kind must answer: one that shows the
// compensation is enough to void, and one that leaves a doubt is an error.
func (t *targetRead) Compensated(ctx context.Context, tenantID, targetRef string) (bool, error) {
	if tenantID != t.grant.TenantID || targetRef != t.grant.TargetRef {
		return false, errCompensationSource
	}
	asked, compensated := false, false
	var doubt error
	for _, k := range t.from {
		if k.kind != kindOf(targetRef) {
			continue
		}
		asked = true
		got, err := k.reads.Fresh(ctx, orchestrator.Session{TenantID: tenantID, PrincipalID: t.grant.PrincipalID}, t.grant.CorrelationID, targetRef)
		if errors.Is(err, readseal.ErrNotWired) || errors.Is(err, readseal.ErrNotFreshReader) {
			err = errors.Join(errCompensationSource, err) // it asked nothing, so it is no reader and not a doubt
		}
		if err != nil {
			doubt = errors.Join(doubt, err)
			continue
		}
		seen, err := t.judge(got)
		doubt, compensated = errors.Join(doubt, err), compensated || seen
	}
	switch {
	case compensated:
		return true, nil
	case !asked:
		return false, errCompensationSource
	}
	return false, doubt
}

// judge says whether the read shows the compensation. "No" needs a settled state: no source that failed, is stale or is ambiguous, no open convergence window, a classification that names an
// understood state, and a KNOWN answer from each source the grant's version of this target came from (INV-19). It notes when that version has moved.
func (t *targetRead) judge(got readseal.FreshRead) (bool, error) {
	class, ok := reconcile.ParseClassification(got.Class.Classification)
	if ok && class == reconcile.CompensationConfirmed {
		return true, nil
	}
	if ok && class == reconcile.ContradictoryState {
		return false, errors.Join(errCompensationState, controller.ErrTargetFrozen)
	}
	if !ok || got.Class.WaitUntil != 0 || !settledState(class) {
		return false, errCompensationState
	}
	known := map[string]bool{}
	for _, it := range got.Items {
		switch it.Status {
		case contracts.EnumsV1FactStatusKNOWN:
			known[it.Source] = true
		case contracts.EnumsV1FactStatusUNKNOWN, contracts.EnumsV1FactStatusINFERRED: // cannot satisfy a rule, so the classification does not rest on it
		default:
			return false, errCompensationState
		}
	}
	bound := false
	for _, v := range t.grant.TargetVersions {
		if v.ResourceRef != t.grant.TargetRef {
			continue
		}
		now := got.Versions[v.Source]
		if !known[v.Source] || now == "" {
			return false, errCompensationState
		}
		bound, t.moved = true, t.moved || now != v.VersionToken
	}
	if !bound {
		return false, errCompensationState
	}
	return false, nil
}

// settledState reports a classification that names an understood state with no compensation. The others (a contradiction, an unknown outcome, a possible duplicate, a partial or uncertain order,
// insufficient evidence) and a compensation still pending can each hide one, so the write stops (INV-16).
func settledState(c reconcile.Classification) bool {
	switch c {
	case reconcile.SuccessConfirmed, reconcile.RejectedConfirmed, reconcile.OriginAppliedCounterpartUnconfirmed, reconcile.FinalityPending:
		return true
	}
	return false
}

// movedTarget refuses a write whose target has moved since the seal, and asks the inner revalidator otherwise. A governed write's own revalidator compares that version itself and names the
// pack's facts for it, so it is left to answer; a step that may go on in a doubt does not rest on the target's state, so a move does not stop it.
type movedTarget struct {
	read   *targetRead
	goesOn bool
	inner  controller.Revalidator
}

func (m movedTarget) Revalidate(ctx context.Context, g controller.Grant, step controller.PlanStep) (controller.Revalidation, error) {
	if m.read.moved && !m.goesOn && !step.GovernedWrite {
		return controller.Revalidation{ChangedFacts: []string{factTargetVersion}}, nil
	}
	return m.inner.Revalidate(ctx, g, step)
}
