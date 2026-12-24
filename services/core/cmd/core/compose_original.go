package main

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	reconcileradapter "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/reconciler"
	"github.com/Noemai-org/noema/services/core/trust/finality"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/lattice"
)

// compose_original.go reads the magnitude of the original effect a governed remedy corrects (GW1, A1320; OD-GW1-AMOUNT; REQ-CAP-006, INV-31, INV-02, INV-14). It is the one source of a remedy's amount: the
// verified payload of a sealed evidence item, at the place the pack's lattice file declares, as a whole number in the unit of the pack's governed limits. The requester, a model and an enterprise
// field read outside the sealed snapshot never supply it. A payload that holds none, more than one match, a value that is not a whole number of at least one, or a unit the pack does not declare
// gives no magnitude (the finality gate then escalates): nothing is guessed.

// PayloadSource is the verified payload of an item, read as the tenant (payloadread.Reader's one method).
type PayloadSource interface {
	Payload(ctx context.Context, tenantID string, it layer.Item) (map[string]any, error)
}

type originalReader struct {
	where    lattice.Original
	unit     string
	payloads PayloadSource
}

var _ reconcileradapter.OriginalReader = originalReader{}

// newOriginalReader reads the declaration from the pack's lattice file and the unit from its governed limits; a pack that declares none gives nil, and nil is a valid reader to leave out.
func newOriginalReader(limitsFiles map[string][]byte, payloads PayloadSource) reconcileradapter.OriginalReader {
	if payloads == nil {
		return nil
	}
	var decl lattice.Original
	var haveDecl bool
	var unit string
	for _, raw := range limitsFiles {
		if t, err := lattice.Load(raw); err == nil {
			if o, ok := t.Original(); ok {
				decl, haveDecl = o, true
			}
			continue
		}
		if g, err := finality.ParseLimits(raw); err == nil {
			unit = g.Limits.Unit
		}
	}
	if !haveDecl || unit == "" {
		return nil
	}
	return originalReader{where: decl, unit: unit, payloads: payloads}
}

func (r originalReader) OriginalOf(ctx context.Context, tenantID string, items []layer.Item) (*intake.PlanMagnitude, error) {
	var found []int64
	var refs []*intake.OriginalRef
	for _, it := range items {
		if it.Source != r.where.Source {
			continue
		}
		if it.Status != contracts.EnumsV1FactStatusKNOWN {
			return nil, nil // an answer the source did not call final and whole is no fact, whatever its payload holds (INV-19)
		}
		payload, err := r.payloads.Payload(ctx, tenantID, it)
		if err != nil {
			return nil, err
		}
		list, _ := payload[r.where.List].([]any)
		for _, el := range list {
			obj, ok := el.(map[string]any)
			if !ok || !originalMatches(obj, r.where.Where) {
				continue
			}
			v, ok := originalWholeNumber(obj[r.where.Field])
			if !ok {
				return nil, nil // a value that is not a whole number of at least one is no magnitude
			}
			ref, ok := r.refOf(obj)
			if !ok {
				return nil, nil // the pack declares where the original write is named and this element does not name it whole: nothing is guessed
			}
			found = append(found, v)
			refs = append(refs, ref)
		}
	}
	if len(found) != 1 {
		return nil, nil // none, or two originals for one reference: nothing is chosen between them
	}
	return &intake.PlanMagnitude{Value: found[0], Unit: r.unit, Ref: refs[0]}, nil
}

// refOf reads the original write's key, correlation, capability and target reference from the element, at the member names the pack's lattice declares (A1338). A pack that declares none gives nil
// and true: the magnitude then carries no reference and a remedy is not allowed by the governed gate. A declared member that is missing, not text or empty is false.
func (r originalReader) refOf(obj map[string]any) (*intake.OriginalRef, bool) {
	w := r.where.Watch
	if w == nil {
		return nil, true
	}
	var v [4]string
	for i, field := range []string{w.Key, w.Correlation, w.Capability, w.Target} {
		s, ok := obj[field].(string)
		if !ok || s == "" {
			return nil, false
		}
		v[i] = s
	}
	stated, _ := obj[r.where.Finality].(string) // absent, not text or undeclared in the pack: empty, and the gate reads empty as UNDECLARED (A1353)
	if r.where.Finality == "" {
		stated = ""
	}
	return &intake.OriginalRef{Key: v[0], CorrelationID: v[1], Capability: v[2], TargetRef: v[3], Finality: stated}, true
}

func originalMatches(obj map[string]any, where []lattice.Condition) bool {
	for _, c := range where {
		s, ok := obj[c.Field].(string)
		if !ok || s != c.Equals {
			return false
		}
	}
	return true
}

func originalWholeNumber(v any) (int64, bool) {
	var text string
	switch n := v.(type) {
	case json.Number:
		text = n.String()
	case string:
		text = n
	default:
		return 0, false
	}
	x, err := strconv.ParseInt(text, 10, 64)
	if err != nil || x < 1 || strconv.FormatInt(x, 10) != text {
		return 0, false
	}
	return x, true
}
