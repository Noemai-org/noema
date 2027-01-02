package main

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	evidencereconciler "github.com/Noemai-org/noema/services/core/evidence/reconciler"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

// compose_recorder_facts.go gives the Recorder its two seams (A788; REQ-TRU-009, REQ-RES-002; INV-16, INV-17, INV-19, INV-20): the Record login, which is the tenants' own Trust logins, and the
// sealed facts: the sealed snapshots, the policy of the verified pack, and the step source whose Permission comes from the T10 Reconciler adapter and the freeze row over the Record read
// login. Any part that is absent leaves both seams nil, and the Recorder names them: nothing is defaulted, and a missing freeze reader is a freeze.

// trustBegin opens a transaction as the tenant's own Trust login.
type trustBegin map[string]*pgxpool.Pool

func (b trustBegin) Begin(ctx context.Context, tenantID string) (pgx.Tx, error) {
	p, ok := b[tenantID]
	if !ok {
		return nil, trustpg.ErrNoPool
	}
	return p.Begin(ctx)
}

// recordReadsOf gives each tenant's own Record read login to the freeze row; nil for a tenant that has none.
func recordReadsOf(reads reconstruct.TenantDBs) func(tenantID string) chain.Queryer {
	return func(tenantID string) chain.Queryer {
		db, err := reads.For(tenantID)
		if err != nil {
			return nil
		}
		q, _ := db.(chain.Queryer)
		return q
	}
}

// buildRecordFacts builds the Begin, the facts of the Recorder and the core-trust ring they sign under, or none when a part is absent.
func buildRecordFacts(in trustWiringIn, ti trustInputsIn, inputs trustInputs, routed *routedTrust) (trustport.TxBeginner, trustport.RecordFactSource, chain.Signer, readseal.Reconciler, error) {
	if len(in.Pools) == 0 || isNilValue(in.RecordReads) || isNilValue(inputs.Reconciler) || !ti.screened() || in.Pack == nil || ti.Mapping == nil || ti.RuleSet == nil ||
		isNilValue(in.Clock) || absent(in.Signer) {
		return nil, nil, nil, nil, nil
	}
	ring, missing, err := decisionSigningRing(in.Env)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if ring == nil || len(missing) > 0 {
		return nil, nil, nil, nil, nil
	}
	var head struct {
		Policy struct {
			ID string `json:"policy_id"`
		} `json:"policy"`
	}
	if err := json.Unmarshal(in.Pack.PackBytes(), &head); err != nil || head.Policy.ID == "" {
		return nil, nil, nil, nil, inputsFail("the pack's policy id cannot be read", err)
	}
	pools, err := ti.pools()
	if err != nil {
		return nil, nil, nil, nil, err
	}
	snapshots, err := trustport.NewSealedSnapshots(txLogins{pools}, ti.Timeout)
	if err != nil {
		return nil, nil, nil, nil, inputsFail("the sealed snapshot reader cannot be built", err)
	}
	payloads, err := buildScreenedPayloads(ti.Payloads, ti.Screen)
	if err != nil {
		return nil, nil, nil, nil, inputsFail("the payload reader cannot be built", err)
	}
	facts, err := evidencereconciler.New(evidencereconciler.Config{RuleSet: ti.RuleSet, Mapping: ti.Mapping, Payloads: payloads, Clock: in.Clock})
	if err != nil {
		return nil, nil, nil, nil, inputsFail("the Reconciler's facts cannot be built", err)
	}
	begin := trustBegin(in.Pools)
	freeze := trustport.NewFreezeRow(trustport.FreezeRowConfig{
		Begin:    begin,
		Reads:    recordReadsOf(in.RecordReads),
		Appender: in.Obs.appender(&chain.Appender{Clock: in.Clock, IDs: ids.New(in.Clock, nil), Signers: map[string]chain.Signer{trustRecordIdentity: ring}}),
	})
	steps, err := trustport.NewSealedSteps(trustport.SealedStepsConfig{Mapping: ti.Mapping, Payloads: payloads, Reconciler: inputs.Reconciler, Freeze: freeze})
	if err != nil {
		return nil, nil, nil, nil, inputsFail("the step source cannot be built", err)
	}
	stepSource, err := stepSourceOf(steps, in, routed)
	if err != nil {
		return nil, nil, nil, nil, inputsFail("the slot families cannot be read", err)
	}
	sealed, err := trustport.NewSealedFacts(trustport.SealedFactsConfig{Snapshots: snapshots, PolicyID: head.Policy.ID, Steps: stepSource, Facts: facts})
	if err != nil {
		return nil, nil, nil, nil, inputsFail("the sealed facts cannot be built", err)
	}
	return begin, sealed, ring, facts, nil
}

// stepSourceOf adds the slot of a governed step to the facts the inner source gives. With routed Trust ports (a pack set) the slot family is read from the pack of the snapshot's tenant that
// declares the step's capability, and a tenant with no set is refused (A1161); otherwise from the one pack of the process, as before.
func stepSourceOf(inner trustport.StepFactSource, in trustWiringIn, routed *routedTrust) (trustport.StepFactSource, error) {
	if routed != nil {
		return routedSlotSteps{Inner: inner, Router: routed.router}, nil
	}
	families, err := slotFamilies(in.Pack.PackBytes())
	if err != nil {
		return nil, err
	}
	return slotSteps{Inner: inner, Families: families}, nil
}
