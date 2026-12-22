// Package ownedsubject is the Trust intake's Ownership (T8; REQ-TRU-002, REQ-TRU-003; INV-11, INV-12, INV-19; AGENT-13, AGENT-16) for a node whose target is one subject the principal holds,
// where the enterprise lists what a principal holds: T8 asks whether the stored intent's target is among the references of the node's kind that the session's principal holds, and answers from
// that list and from nothing else. A node that has no entry has no ownership slot and is owned. A target that is not a reference of the node's kind is not owned, with no read; another
// principal's subject and an absent one are the same answer, false with no error. A read that fails, or a context that has expired, is an error, never false (INV-19). Every error has fixed
// text; the cause stays reachable and is never part of it.
//
// May import: the standard library, internal/contracts and trust/intake.
//
// Must never: write, call a model, take the tenant or the principal from anything but the session, read for a tenant it was not built for, or put a reference, a tenant or a cause into an error.
package ownedsubject

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

const prefix = "ownedsubject: "

// Errors of the adapter. Callers compare with errors.Is. Every text is fixed.
var (
	ErrConfig     = errors.New(prefix + "the adapter is not configured")
	ErrNoDeadline = errors.New(prefix + "the context needs a deadline")
	ErrSession    = errors.New(prefix + "the session is not usable")
	ErrTenant     = errors.New(prefix + "the session is not of this adapter's tenant")
	ErrIntent     = errors.New(prefix + "the intent is not usable for this session")
	ErrRead       = errors.New(prefix + "the ownership could not be read")
)

type opError struct{ kind, cause error }

func (e *opError) Error() string { return e.kind.Error() }
func (e *opError) Unwrap() []error {
	if e.cause == nil {
		return []error{e.kind}
	}
	return []error{e.kind, e.cause}
}

// Holder lists the subjects of one kind a principal holds, each as `<kind>:<id>`, as the tenant asked for. native.Connector's Owned, through effectsource, is the real one.
type Holder interface {
	Owned(ctx context.Context, tenant contracts.CommonV1TenantId, kind, principal string) ([]string, error)
}

// Node is the pack's data for one intent node whose target is a held subject: the `<vertical>.<kind>` of it.
type Node struct{ ResourceKind string }

// Config is everything the adapter needs. None of it has a default.
type Config struct {
	TenantID string
	Holder   Holder
	Nodes    map[string]Node
}

// Ownership implements intake.Ownership for one tenant. The zero value refuses every call.
type Ownership struct {
	tenantID string
	holder   Holder
	nodes    map[string]Node
	ready    bool
}

var _ intake.Ownership = Ownership{}

var (
	tenantShape    = regexp.MustCompile(`\Aten_[0-9A-Za-z]{2,32}\z`)
	principalShape = regexp.MustCompile(`\Ausr_[0-9A-Za-z]{2,32}\z`)
	corrShape      = regexp.MustCompile(`\Acorr_[0-9A-Za-z]{2,32}\z`)
	kindShape      = regexp.MustCompile(`\A[a-z][a-z0-9]*\.[a-z][a-z0-9_]*\z`)
	refIDShape     = regexp.MustCompile(`\A[A-Za-z0-9_.-]{1,64}\z`)
)

// New builds the adapter. A missing part, a tenant off its shape, no node and a resource kind off its shape are ErrConfig. The pack's data is copied.
func New(cfg Config) (Ownership, error) {
	if !tenantShape.MatchString(cfg.TenantID) || cfg.Holder == nil || len(cfg.Nodes) == 0 {
		return Ownership{}, ErrConfig
	}
	nodes := make(map[string]Node, len(cfg.Nodes))
	for id, n := range cfg.Nodes {
		if id == "" || !kindShape.MatchString(n.ResourceKind) {
			return Ownership{}, ErrConfig
		}
		nodes[id] = n
	}
	return Ownership{tenantID: cfg.TenantID, holder: cfg.Holder, nodes: nodes, ready: true}, nil
}

// OwnsTarget is the T8 read.
func (o Ownership) OwnsTarget(ctx context.Context, tenantID, principalID string, a intake.AdmittedIntent) (bool, error) {
	if !o.ready {
		return false, ErrConfig
	}
	if _, ok := ctx.Deadline(); !ok {
		return false, ErrNoDeadline
	}
	if !tenantShape.MatchString(tenantID) || !principalShape.MatchString(principalID) {
		return false, ErrSession
	}
	if tenantID != o.tenantID {
		return false, ErrTenant
	}
	if a.TenantID != tenantID || a.PrincipalID != principalID || a.IntentID == "" || a.Version < 1 || !corrShape.MatchString(a.CorrelationID) {
		return false, &opError{kind: ErrIntent}
	}
	node, ok := o.nodes[a.IntentNode]
	if !ok {
		return true, nil
	}
	if id, found := strings.CutPrefix(a.TargetRef, node.ResourceKind+":"); !found || !refIDShape.MatchString(id) || strings.Contains(id, "..") {
		return false, nil
	}
	held, err := o.holder.Owned(ctx, contracts.CommonV1TenantId(tenantID), node.ResourceKind, principalID)
	if err != nil {
		return false, &opError{kind: ErrRead, cause: err}
	}
	for _, ref := range held {
		if ref == a.TargetRef {
			return true, nil
		}
	}
	return false, nil
}
