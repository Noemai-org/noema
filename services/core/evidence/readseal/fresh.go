package readseal

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/orchestrator"
)

// readByRevalidation labels an evidence item that was read at E7, between the grant and the dispatch (evidence-item.v1 `read_by`).
const readByRevalidation = "EXECUTION_REVALIDATION"

// The two members of a stored payload that the readers of this layer write (A706, A1425): the target's version token, and whether the read answered.
const (
	payloadToken    = "version_token"
	payloadComplete = "complete"
)

// ErrNotFreshReader is returned when the adapter's reader is not one this package can point at a revalidation.
var ErrNotFreshReader = errors.New("readseal: the reader cannot read for a revalidation")

// FreshRead is one target read now: the recorded items, their reconciliation, and the version token of each source that gave one with a complete read.
type FreshRead struct {
	Items    []layer.Item
	Class    Classified
	Versions map[string]string
}

// Fresh reads the target of a write again, now, as the grant's own principal, and reconciles it (REQ-RES-004, US-13; INV-12, INV-17). It uses the same sources, bounds and rule set as Read, but
// opens no sealed snapshot and seals none. Each item is recorded with its EVIDENCE_READ event, as read for a revalidation, before it is used (EC-E16). A source that cannot answer is an item that
// says so (INV-19): what that means for the write is the caller's to judge. Another tenant's session and a target of another kind are refused before any read.
func (a *Adapter) Fresh(ctx context.Context, s orchestrator.Session, correlationID, targetRef string) (FreshRead, error) {
	if err := a.configured(); err != nil {
		return FreshRead{}, err
	}
	if _, ok := ctx.Deadline(); !ok {
		return FreshRead{}, ErrNoDeadline
	}
	if s.TenantID == "" || s.PrincipalID == "" {
		return FreshRead{}, orchestrator.ErrNoSession
	}
	if s.TenantID != a.TenantID {
		return FreshRead{}, ErrTenant
	}
	id, found := strings.CutPrefix(targetRef, a.ResourceKind+":")
	if !found || !recordIDRe.MatchString(id) || strings.Contains(id, "..") {
		return FreshRead{}, ErrNoTransaction
	}
	tap := &versionTap{tokens: map[string]string{}}
	reads, err := forRevalidation(a.Transactions, tap)
	if err != nil {
		return FreshRead{}, err
	}
	items, err := reads.ReadTransaction(ctx, scopeOf(s), correlationID, id)
	if err != nil {
		return FreshRead{}, fmt.Errorf("readseal: read the target: %w", err)
	}
	class, err := a.Reconciler.Classify(ctx, s.TenantID, items)
	if err != nil {
		return FreshRead{}, fmt.Errorf("readseal: classify: %w", err)
	}
	return FreshRead{Items: items, Class: class, Versions: tap.tokens}, nil
}

// forRevalidation is the adapter's own reader, copied, with its items labelled as read for a revalidation and its version tokens kept. The reader the adapter holds is not changed.
func forRevalidation(t Transactions, tap *versionTap) (Transactions, error) {
	switch r := t.(type) {
	case portread.PortScoped:
		if r.Reader != nil {
			c := *r.Reader
			tap.next, c.Rec, c.ReadBy = r.Reader.Rec, tap, readByRevalidation
			return portread.PortScoped{Reader: &c}, nil
		}
	case EntityReads:
		if r.Reader != nil {
			c := *r.Reader
			tap.next, c.Rec, c.ReadBy = r.Reader.Rec, tap, readByRevalidation
			return EntityReads{Reader: &c}, nil
		}
	}
	return nil, ErrNotFreshReader
}

// versionTap passes every observation to the real recorder and keeps the version token of a source whose read was complete. A payload with no token, or not marked complete, gives none (INV-19).
type versionTap struct {
	next   portread.Recorder
	tokens map[string]string
}

func (v *versionTap) Record(ctx context.Context, o layer.Observation) (layer.Item, error) {
	if p, ok := o.Payload.(map[string]any); ok {
		done, _ := p[payloadComplete].(bool)
		if token, _ := p[payloadToken].(string); done && token != "" {
			v.tokens[o.Source] = token
		}
	}
	if v.next == nil {
		return layer.Item{}, ErrNotWired
	}
	return v.next.Record(ctx, o)
}
