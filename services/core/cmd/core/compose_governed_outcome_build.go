package main

// The production parts of the governed Outcome wrapper (GW1, A1326 gap 8; A1330; INV-12, INV-14, INV-29): for each tenant, the grant's facts on the tenant's own outcome login, the finding writer over the
// connector's find_effect (read credential only) and the tenant's FindingStore, the effect slot settler on the tenant's execution login, and the qualification record's in-flight horizon. Nothing is
// dialled here; the pools are the composition's. The settle window comes from the pack's outcome of the capability, the command and connector from its adapter binding. No number has a default.

import (
	"context"
	"errors"
	"fmt"
	"github.com/Noemai-org/noema/services/core/trust/packset"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/evidence/effectread"
	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualstore"
	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/execution/slotsettle"
	"github.com/Noemai-org/noema/services/core/outcome/effectfinding"
	"github.com/Noemai-org/noema/services/core/outcome/request"
	"github.com/Noemai-org/noema/services/core/outcome/store"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/finality"
)

type grantRowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// grantFacts reads the facts of a grant as the tenant: the receipt and capability the verifier reads, and the slot and target the grant itself names (decision-grant.v2).
type grantFacts struct {
	Reader request.Reader
	Pool   grantRowQuerier
}

const grantSlotSQL = `SELECT COALESCE(json->>'slot_key', ''), COALESCE((json->>'slot_epoch')::bigint, 0), COALESCE(json->>'target_ref', ''), COALESCE(json->>'decision_id', '') FROM decision_grant WHERE tenant_id = $1 AND grant_id = $2`

func (g grantFacts) Facts(ctx context.Context, tenantID, grantID string) (governedFacts, error) {
	f, err := g.Reader.Load(ctx, tenantID, grantID)
	if err != nil {
		return governedFacts{}, err
	}
	out := governedFacts{CapabilityID: f.CapabilityID, CorrelationID: f.Receipt.CorrelationID, IdempotencyKey: f.Receipt.IdempotencyKey, DispatchedAt: f.Receipt.DispatchedAt}
	if err := g.Pool.QueryRow(ctx, grantSlotSQL, tenantID, grantID).Scan(&out.SlotKey, &out.SlotEpoch, &out.TargetRef, &out.DecisionID); err != nil {
		return governedFacts{}, fmt.Errorf("the grant's slot cannot be read: %w", err)
	}
	return out, nil
}

// governedCaps reads, for each governed capability of the pack, its connector, command and settle window. A governed capability with no binding or no outcome is an error.
func governedCaps(env Env, src PackSource) (map[string]governedCap, bool, error) {
	return governedCapsFor(env, src, nil)
}

// governedCapsFor is governedCaps over every served pack: the pack source's pack and the packs of the tenants' sets (A1397). Each pack gives its own capabilities' connector, command and settle
// window and the unit and watch window of its own limits; a capability two packs declare is an error.
func governedCapsFor(env Env, src PackSource, sets map[string]packset.Set) (map[string]governedCap, bool, error) {
	packs, err := servedPacks(env, src, sets)
	if err != nil {
		return nil, false, err
	}
	if len(packs) == 0 {
		return nil, true, nil
	}
	out := map[string]governedCap{}
	for _, p := range packs {
		ds, ok := p.DescriptorsV3()
		if !ok {
			continue
		}
		outcomes, err := newPackOutcomes(p.PackBytes())
		if err != nil {
			return nil, false, err
		}
		var unit string
		var window int64
		for _, raw := range p.LimitsFiles() {
			if g, err := finality.ParseLimits(raw); err == nil {
				unit, window = g.Limits.Unit, g.Limits.WatchWindowSeconds
			}
		}
		for i := range ds {
			if ds[i].GovernedWrite == nil {
				continue
			}
			b, err := binding.FromDescriptor(&ds[i])
			if err != nil {
				return nil, false, fmt.Errorf("cmd/core: the governed capability has no usable adapter binding: %w", err)
			}
			o, err := outcomes.outcomeOf(b.CapabilityID)
			if err != nil {
				return nil, false, err
			}
			if _, dup := out[b.CapabilityID]; dup {
				return nil, false, errWritePackConflict
			}
			c := governedCap{ConnectorRef: b.ConnectorRef, Command: b.Operation, SettleWindowSeconds: o.Definition.SettleWindowSeconds}
			if ds[i].GovernedWrite.Archetype == "COMPENSATING" {
				c.Remedy, c.Unit, c.WatchWindowSeconds = true, unit, window
			}
			out[b.CapabilityID] = c
		}
	}
	return out, false, nil
}

// governedOutcomeIn is what the composition gives the wrapper's builder.
type governedOutcomeIn struct {
	Parts    *executionParts
	Clock    clock.Clock
	IDs      chain.IDSource
	Pack     PackSource
	Sets     map[string]packset.Set // the tenants' pack sets (A1397): the governed capabilities of every served pack
	Effects  map[string]effectread.Source
	QualKeys QualKeyLoader
	Watch    *outcomeWatch
	Readers  map[string]*pgxpool.Pool // the tenants' record_read logins
	// Obs, when set, times the Record appends of the governed Outcome and Execution writers (OBS-06). Nil observes nothing.
	Obs *obsMetrics
}

// completeGovernedOutcome wraps the Verifier seam of the write path when governed writes are configured. With none configured, or with no verifier, it changes nothing. A part that is missing is a fixed
// gap line and the Verifier stays the unwrapped one (a governed write is then not settled, and the gap says why).
func completeGovernedOutcome(env Env, in governedOutcomeIn, s writePathSeams) (writePathSeams, []string, error) {
	if len(in.Effects) == 0 || s.Verifier == nil || in.Parts == nil {
		return s, nil, nil
	}
	var reader effectfinding.EffectReader
	for _, e := range in.Effects {
		r, ok := e.(effectfinding.EffectReader)
		if !ok {
			return s, nil, errors.New("cmd/core: the governed connector cannot answer find_effect for a finding")
		}
		reader = r
	}
	caps, gap, err := governedCapsFor(env, in.Pack, in.Sets)
	if err != nil {
		return s, nil, err
	}
	if gap {
		return s, []string{"execution: verified pack missing"}, nil
	}
	var gaps []string
	if in.Readers == nil {
		gaps = append(gaps, "execution: "+EnvRecordReadDSNDir+" missing")
	}
	qv, err := writePathQualKeys(writePathIn{Env: env, QualKeys: in.QualKeys})
	if err != nil {
		return s, nil, err
	}
	if qv == nil {
		gaps = append(gaps, "execution: the connector qualification keys missing")
	}
	if len(gaps) > 0 {
		return s, gaps, nil
	}
	maxActive, err := parsePositive(EnvOutcomeKeyMaxActive, env.Getenv(EnvOutcomeKeyMaxActive))
	if err != nil {
		return s, nil, err
	}
	ring, err := signing.LoadRing(outcomeIdentity, env.Getenv(EnvOutcomeKeyDir), signing.Options{MaxActive: maxActive})
	if err != nil {
		return s, nil, fmt.Errorf("cmd/core: %s: the signing keys cannot be loaded", EnvOutcomeKeyDir)
	}
	rollback, _, err := millis(env, EnvOutcomeRollbackTimeout)
	if err != nil {
		return s, nil, err
	}
	timeout, _, err := millis(env, EnvOutcomeVerifyTimeout)
	if err != nil {
		return s, nil, err
	}
	outRec := in.Obs.appender(&chain.Appender{Clock: in.Clock, IDs: in.IDs, Signers: map[string]chain.Signer{outcomeIdentity: ring}})
	exeRec := in.Obs.appender(&chain.Appender{Clock: in.Clock, IDs: in.IDs, Signers: map[string]chain.Signer{executionWriter: in.Parts.Receipts}})
	tenants := make(map[string]governedTenant, len(in.Parts.OutcomePools))
	for tenant, outPool := range in.Parts.OutcomePools {
		exePool, rr := in.Parts.ExecutionPools[tenant], in.Readers[tenant]
		if exePool == nil || rr == nil {
			return s, nil, fmt.Errorf("cmd/core: tenant %s has no Execution or Record read login for governed writes", tenant)
		}
		fs := &store.FindingStore{Pool: outPool, Reader: rr, Rec: outRec, RollbackTimeout: rollback}
		if in.Watch != nil {
			fs.Watcher = in.Watch.Writers[tenant]
		}
		w, err := effectfinding.New(effectfinding.Config{Clock: in.Clock, Reader: reader, Store: fs})
		if err != nil {
			return s, nil, err
		}
		tenants[tenant] = governedTenant{
			Facts:     grantFacts{Reader: store.Reader{Pool: outPool}, Pool: outPool},
			Originals: planOriginals{Pool: exePool},
			Findings:  w,
			Settler:   &slotsettle.Settler{TenantID: tenant, Pool: exePool, Reader: rr, Rec: exeRec, RollbackTimeout: rollback},
			Horizons:  &qualstore.Reader{Pool: exePool, Verifier: qv},
		}
	}
	s.Verifier = governedOutcome{Inner: s.Verifier, Caps: caps, Tenants: tenants, Timeout: timeout, Reader: reader, Clock: in.Clock}
	return s, nil, nil
}

// planOriginals reads the original write of a remedy from the plan inputs stored with its decision (A1338), on the tenant's own Execution login.
type planOriginals struct{ Pool grantRowQuerier }

const planFactsSQL = `SELECT facts FROM decision_plan_inputs WHERE tenant_id = $1 AND decision_id = $2`

func (p planOriginals) Original(ctx context.Context, tenantID, decisionID string) (originalWrite, bool, error) {
	var raw []byte
	if err := p.Pool.QueryRow(ctx, planFactsSQL, tenantID, decisionID).Scan(&raw); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return originalWrite{}, false, nil
		}
		return originalWrite{}, false, fmt.Errorf("the plan inputs cannot be read: %w", err)
	}
	return parseOriginalWrite(raw)
}
