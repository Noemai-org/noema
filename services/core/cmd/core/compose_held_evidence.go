package main

// compose_held_evidence.go is the Evidence read of a pack whose subject is one record the enterprise holds (GW1, A1396, A1359; REQ-CTX-001, REQ-CTX-004, REQ-AUD-001; INV-11, INV-12, INV-14, INV-19).
// Each tenant bound to such a pack gets, for the pack's held node, one readseal.Adapter over entityread.Reader: the sealed snapshot is read from the pack's own evidence descriptors and sources, as
// the session, through the governed connector, and classified by the pack's own rule set and mapping. The router picks the adapter by the intent's node, read from the tenant's own Trust login,
// never from the request; every other intent is the process's own Evidence, as before.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/evidence/entityread"
	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/evidence/snapshot"
	"github.com/Noemai-org/noema/services/core/evidence/standinsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
)

// heldConnector is the governed connector as the held Evidence read uses it: the list of what a principal holds and one entity of one subject.
type heldConnector interface {
	ownedSource
	entityread.Connector
}

// heldDataSource labels a read that failed and so has no provenance of its own; a read that answered carries the connector's.
const heldDataSource = "governed connector"

var errHeldEvidence = errors.New("cmd/core: the held Evidence read cannot be built")

// heldEvidenceEntities reads, from the pack's bytes, the entities its descriptors name, each with the source its descriptor gives and the scope prefix its items are recorded under (the pack
// id, the entity and a colon: the convention the mapping and the scalar policy variables read).
func heldEvidenceEntities(pack []byte, kind string) ([]entityread.Entity, error) {
	var d struct {
		PackID      string `json:"pack_id"`
		Descriptors []struct {
			Entity string `json:"entity"`
			Source string `json:"source"`
		} `json:"evidence_descriptors"`
	}
	if err := json.Unmarshal(pack, &d); err != nil || d.PackID == "" || len(d.Descriptors) == 0 {
		return nil, fmt.Errorf("%w: the pack names no evidence entity", errHeldEvidence)
	}
	out := make([]entityread.Entity, 0, len(d.Descriptors))
	for _, e := range d.Descriptors {
		src, err := standinsource.SourceOf(pack, e.Source, kind)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errHeldEvidence, err)
		}
		out = append(out, entityread.Entity{Name: e.Entity, ScopePrefix: d.PackID + "." + e.Entity + ":", Source: src})
	}
	return out, nil
}

// heldEvidenceIn is every part of the held Evidence reads.
type heldEvidenceIn struct {
	Src         entityread.Connector
	Router      *packRouter
	Reg         *packRegistry
	Classifiers map[string]readseal.Reconciler // by pack ref
	Trust       map[string]*pgxpool.Pool
	Evidence    tenantInjectionRecorder
	Signer      chain.Signer
	Clock       clock.Clock
	IDs         evidenceIDs
	// The bounds come from settings that have no default (AGENT-16): the Trust login read, the connector read, the seal and the evidence record.
	DBTimeout, ReadTimeout, SealTimeout, RecordTimeout time.Duration
	// Obs is the process's metrics: the sealing appender reports a signing refusal to the outage tracker (SEC-24). Nil observes and reports nothing.
	Obs *obsMetrics
}

// buildHeldEvidence returns, per tenant, the Evidence adapter of each held node of its set. A tenant with no held node has none. Any part that is absent is an error: a held node that is
// served with no read would be a subject that is never read.
func buildHeldEvidence(in heldEvidenceIn) (map[string]map[string]orchestrator.Evidence, error) {
	out := map[string]map[string]orchestrator.Evidence{}
	if in.Router == nil || in.Reg == nil || isNilValue(in.Src) {
		return out, nil
	}
	for tenant, tr := range in.Router.tenants {
		for ref := range tr.packs {
			parts, ok := in.Reg.PartsOfSetRef(tenant, ref)
			if !ok {
				continue
			}
			nodes, err := heldNodesOf(parts.Pack, parts.View)
			if err != nil {
				return nil, err
			}
			for id, n := range nodes {
				ad, err := in.adapter(tenant, ref, parts.Pack, n)
				if err != nil {
					return nil, err
				}
				if out[tenant] == nil {
					out[tenant] = map[string]orchestrator.Evidence{}
				}
				out[tenant][id] = ad
			}
		}
	}
	return out, nil
}

// heldVersions is the connector's own version port when it has one (A1425): the held read then carries the target's version token and the answered marker. A connector with none gives the row alone.
func heldVersions(src entityread.Connector) entityread.Versions {
	if v, ok := src.(entityread.Versions); ok && !isNilValue(src) {
		return v
	}
	return nil
}

func (in heldEvidenceIn) adapter(tenant, ref string, pack []byte, n heldNode) (orchestrator.Evidence, error) {
	classifier, trust := in.Classifiers[ref], in.Trust[tenant]
	login, _ := in.Evidence.Login(tenant)
	switch {
	case isNilValue(classifier), trust == nil, login == nil, in.Evidence.Appender() == nil, isNilValue(in.Signer), isNilValue(in.IDs), isNilValue(in.Clock),
		in.DBTimeout <= 0, in.ReadTimeout <= 0, in.SealTimeout <= 0, in.RecordTimeout <= 0:
		return nil, fmt.Errorf("%w: a part of a held node's read is absent", errHeldEvidence)
	}
	entities, err := heldEvidenceEntities(pack, n.Kind)
	if err != nil {
		return nil, err
	}
	clk := in.Clock
	rec := &layer.Builder{Pool: login, Clock: clk, IDs: in.IDs, Rec: in.Evidence.Appender(), RollbackTimeout: in.RecordTimeout}
	reader := &entityread.Reader{Connector: in.Src, SubjectKind: n.Kind, Entities: entities, Rec: rec, Clock: clk, ReadBy: "TRUST", ReadTimeout: in.ReadTimeout, DataSource: heldDataSource, Versions: heldVersions(in.Src)}
	trustRec := in.Obs.appender(&chain.Appender{Clock: clk, IDs: in.IDs, Signers: map[string]chain.Signer{trustRecordIdentity: in.Signer}})
	return &readseal.Adapter{TenantID: tenant, TransactionSlot: n.Slot, ResourceKind: n.Kind, Intents: &intentstore.Reader{Pool: trust, Timeout: in.DBTimeout}, Transactions: readseal.EntityReads{Reader: reader},
		Reconciler: classifier, Sealer: &snapshot.Sealer{Rec: trustRec, Clock: clk, IDs: in.IDs}, Tx: trust, Timeout: in.SealTimeout}, nil
}

// routedEvidence is the Evidence port with held reads: the intent's node picks the held adapter of the session's tenant, and every other intent is the base's.
type routedEvidence struct {
	base   orchestrator.Evidence
	nodes  intentNodes
	byNode map[string]map[string]orchestrator.Evidence // by tenant, then node
}

var _ orchestrator.Evidence = routedEvidence{}

func (r routedEvidence) Read(ctx context.Context, s orchestrator.Session, intentRef string) (orchestrator.EvidenceRef, error) {
	if held := r.byNode[s.TenantID]; len(held) > 0 {
		id, version, err := contracts.ParseIntentRef(intentRef)
		if err == nil {
			node, err := r.nodes.NodeOfIntent(ctx, s.TenantID, id, version)
			if err != nil {
				return orchestrator.EvidenceRef{}, fmt.Errorf("cmd/core: the intent's node: %w", err)
			}
			if ev, ok := held[node]; ok {
				return ev.Read(ctx, s, intentRef)
			}
		}
	}
	if isNilValue(r.base) {
		return orchestrator.EvidenceRef{}, ErrNoEvidenceForTenant
	}
	return r.base.Read(ctx, s, intentRef)
}
