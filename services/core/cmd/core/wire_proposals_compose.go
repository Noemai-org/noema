package main

// BEN-39 P6b, the Architect's rulings A1679 ("mount the routes"; without the settings they fail closed) and A1684 (a permitted proposal reaches an achieved,
// verified outcome through the mounted stack); REQ-TRU-011, REQ-INT-001, REQ-INT-002, REQ-API-001; INV-01, INV-02, INV-12, INV-14, AGENT-16.
//
// This is the composition of Mode 2's admission and run from the core's own parts, and nothing of its own:
//   - the admission (proposalgateway.Admission) builds a proposal into an intent with the deterministic builder of the ONE pack of the session's tenant that
//     registers the proposal's capability (no model, INV-01), admits it at that pack's schema gate (INV-02) and stores it with INTENT_ADMITTED in the tenant's
//     own intent store, over the tenant's orchestrator login and the store timeout of Mode 1's Interpreter (NOEMA_STORE_TIMEOUT_MS). A capability no pack of the
//     tenant registers is the builder's recorded UNKNOWN_CAPABILITY refusal; one that two of its packs register is not admitted at all (no pack is guessed).
//     The intent's subject and epoch are read as Mode 1 reads them: the pack's subject slot and the epoch setup's reader; with no setup, no subject and the
//     creation epoch (wire_epoch.go).
//   - the run is proposalRuns over Mode 1's one bounded pool of investigation workers, its write runner, the proposal journal's run hold and the start setting
//     (NOEMA_INVESTIGATION_START_TIMEOUT_MS). Mode 2 adds no worker and no setting.
//
// Any part missing is an error: the gateway is then not composed, and the mounted routes refuse every request.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/proposalgateway"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
	"github.com/Noemai-org/noema/services/core/understanding/proposal"
)

// proposalPartsIn is what Mode 2's admission and run are composed from: the Understanding half's packs, the orchestrator's Recorder, the Record reader, the
// investigation workers and the write runner of Mode 1, and the proposal journal's run hold.
type proposalPartsIn struct {
	Env     Env
	Clock   clock.Clock
	Packs   *packRegistry
	Rec     *orchestratorRecorder
	Records reconstruct.TenantDBs
	Starter *turnStarter
	Runner  proposalTurnRunner
	Hold    runHold
	// Own is the node's own write as Trust reads it for each tenant (A1390, A2250); nil answers none, and a proposal on a node with no capability slot is then refused.
	Own ownCapabilityOf
}

// errProposalPartsMissing is a composition with a part missing: Mode 2 is then not composed (A1679, fail closed).
var errProposalPartsMissing = errors.New("cmd/core: Mode 2's admission and run need the packs, the orchestrator's Recorder, the Record reader, the investigation workers, the write runner, the run hold and the clock")

// composeProposalParts composes the gateway's Admitter and Runner. Every part and both settings are required; nothing is defaulted (AGENT-16).
func composeProposalParts(in proposalPartsIn) (proposalgateway.Admitter, proposalgateway.Runner, error) {
	if in.Packs == nil || in.Rec == nil || in.Records == nil || in.Starter == nil || in.Runner == nil || in.Hold == nil || in.Clock == nil || in.Env.Getenv == nil {
		return nil, nil, errProposalPartsMissing
	}
	storeTimeout, err := wholeMillis(in.Env, EnvStoreTimeoutMS)
	if err != nil {
		return nil, nil, err
	}
	start, err := wholePositive(in.Env, EnvInvestigationStartTimeoutMS, maxReadTimeoutMS)
	if err != nil {
		return nil, nil, err
	}
	runs, err := newProposalRuns(in.Starter, proposalStarts{rec: in.Rec}, in.Runner, recordRows{dbs: in.Records}, in.Hold, in.Clock, time.Duration(start)*time.Millisecond)
	if err != nil {
		return nil, nil, err
	}
	return proposalAdmission(in.Packs, proposalStores{rec: in.Rec, timeout: storeTimeout}, in.Own), runs, nil
}

// proposalAdmission is the enabled Admission over the tenants' packs and stores. Enabled is true because it is composed only when Mode 2's settings are given
// (A1499); the gateway reads the same switch.
func proposalAdmission(packs *packRegistry, stores proposalgateway.TenantStores, own ownCapabilityOf) proposalgateway.Admission {
	p := &proposalPacks{reg: packs, builders: map[string]*proposal.Builder{}, own: own}
	return proposalgateway.Admission{Enabled: true, Build: p, Gate: p, Stores: stores, Subjects: p}
}

// proposalStores is TenantStores over the orchestrator's Recorder: the tenant's own intent store and gate-refusal recorder, on the tenant's own orchestrator
// login and signer, as Mode 1's Interpreter has them (wire_understanding.go). A tenant with no login has none (INV-12).
type proposalStores struct {
	rec     *orchestratorRecorder
	timeout time.Duration
}

func (s proposalStores) For(tenantID string) (proposalgateway.IntentSaver, proposalgateway.Rejections, error) {
	st, err := s.rec.For(tenantID)
	if err != nil {
		return nil, nil, err
	}
	pool, ok := st.Pool.(*pgxpool.Pool)
	if !ok || pool == nil || st.Appender == nil {
		return nil, nil, ErrNoInterpreterForTenant
	}
	return &intentstore.Store{Pool: pool, Appender: st.Appender, Timeout: s.timeout}, &interpreter.RecordRecorder{Pool: pool, Appender: st.Appender, Timeout: s.timeout}, nil
}

// errProposalPack refuses a proposal whose capability more than one pack of the tenant registers, and an intent that names no pack of the tenant: no pack is
// guessed, and nothing is recorded as the agent's refusal (it is not one).
var errProposalPack = errors.New("cmd/core: the proposal's capability is not registered by exactly one pack of the tenant")

// proposalPacks is the admission's builder, gate and subjects over the packs of the session's tenant (its set's, or the one pack of a tenant with none).
type proposalPacks struct {
	reg      *packRegistry
	mu       sync.Mutex
	builders map[string]*proposal.Builder // by the pack's own reference: a reference names one verified pack
	own      ownCapabilityOf              // the node's own write, as Trust reads it for the tenant (A1390); nil answers none
}

// ownCapabilityOf answers, for a tenant, the one write an intent node asks for by being the node it is: the answer Trust's intents adapter reads for that
// tenant's pack (wire_decisions.go: WithOwnCapability). "" is none.
type ownCapabilityOf func(tenantID, node string) string

// packsOf is the packs a tenant is served by, in reference order: its set's if it is bound to one, otherwise the one pack of NOEMA_PACK_DIR.
func (r *packRegistry) packsOf(tenantID string) []packParts {
	r.mu.RLock()
	defer r.mu.RUnlock()
	set, bound := r.tenants[tenantID]
	if !bound {
		return []packParts{r.legacy}
	}
	out := make([]packParts, 0, len(set))
	for _, tp := range set {
		out = append(out, tp.Parts)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Ref < out[j].Ref })
	return out
}

func (p *proposalPacks) builder(parts packParts) (*proposal.Builder, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if b, ok := p.builders[parts.Ref]; ok {
		return b, nil
	}
	b, err := proposal.NewBuilder(parts.Pack)
	if err != nil {
		return nil, refused("proposal builder", err)
	}
	p.builders[parts.Ref] = b
	return b, nil
}

// Build builds the proposal with the builder of the one pack of the tenant that registers its capability. That builder's answer, an intent or a typed
// refusal, is returned as it is.
func (p *proposalPacks) Build(pr contracts.ActionProposalV1, s understanding.AgentSession, r proposal.Ref) ([]byte, error) {
	var out []byte
	var outErr error
	matched := 0
	for _, parts := range p.reg.packsOf(s.TenantID) {
		b, err := p.builder(parts)
		if err != nil {
			return nil, err
		}
		if p.own != nil {
			tenant := s.TenantID
			b = b.WithOwnCapability(func(node string) string { return p.own(tenant, node) })
		}
		raw, err := b.Build(pr, s, r)
		var refusal *proposal.Error
		if errors.As(err, &refusal) && refusal.Reason == proposal.ReasonUnknownCapability {
			continue
		}
		matched++
		out, outErr = raw, err
	}
	switch matched {
	case 0:
		return nil, &proposal.Error{Reason: proposal.ReasonUnknownCapability}
	case 1:
		return out, outErr
	}
	return nil, errProposalPack
}

// partsOfIntent is the pack of the tenant that the intent names (pack_id@pack_version, as that pack's builder wrote them).
func (p *proposalPacks) partsOfIntent(tenantID, packID, packVersion string) (packParts, bool) {
	for _, parts := range p.reg.packsOf(tenantID) {
		if parts.Ref == packID+"@"+packVersion {
			return parts, true
		}
	}
	return packParts{}, false
}

// AdmitProposal admits the intent at the schema gate of the pack that built it. An intent that names no pack of the tenant is refused before any gate.
func (p *proposalPacks) AdmitProposal(raw []byte, a understanding.AgentSession, correlationID string, enabled bool) (understanding.ProposalIntent, error) {
	var head struct {
		Pack struct {
			PackID      string `json:"pack_id"`
			PackVersion string `json:"pack_version"`
		} `json:"pack"`
	}
	if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&head); err != nil {
		return understanding.ProposalIntent{}, errProposalPack
	}
	parts, ok := p.partsOfIntent(a.TenantID, head.Pack.PackID, head.Pack.PackVersion)
	if !ok || parts.Gate == nil {
		return understanding.ProposalIntent{}, errProposalPack
	}
	return parts.Gate.AdmitProposal(raw, a, correlationID, enabled)
}

// SubjectOf is the intent's subject as Mode 1 reads it (understanding.SubjectOf): the pack's subject slot, RESOLVED, of the pack that built it. A pack with no
// epoch setup has no subject, so the intent has the creation epoch (wire_epoch.go).
func (p *proposalPacks) SubjectOf(obj contracts.IntentObjectV5) (string, bool) {
	parts, ok := p.partsOfIntent(string(obj.TenantId), string(obj.Pack.PackId), string(obj.Pack.PackVersion))
	if !ok || parts.Subject == nil || parts.View == nil {
		return "", false
	}
	node, ok := parts.View.Node(string(obj.IntentNode))
	if !ok || node.SubjectSlot == "" {
		return "", false
	}
	raw, ok := obj.Slots[node.SubjectSlot]
	if !ok {
		return "", false
	}
	var slot contracts.IntentSlotV3ResourceSlot
	if slot.UnmarshalJSON([]byte(raw)) != nil || slot.Status != contracts.IntentSlotV3SlotStatusRESOLVED || slot.ResolvedRef == nil {
		return "", false
	}
	return string(*slot.ResolvedRef), true
}

// errNoEpochReader refuses a subject whose epoch no reader can give: an epoch is never assumed for a subject (A520).
var errNoEpochReader = errors.New("cmd/core: no epoch reader for the proposal's subject")

// EpochOf is the subject's epoch from the epoch setup's reader, which every pack of the composition was given (one setup, wire_understanding_compose.go).
func (p *proposalPacks) EpochOf(ctx context.Context, tenantID, principalID, subjectRef string) (int, error) {
	for _, parts := range p.reg.packsOf(tenantID) {
		if parts.Epochs != nil {
			return parts.Epochs.EpochOf(ctx, tenantID, principalID, subjectRef)
		}
	}
	return 0, errNoEpochReader
}

// modeTwoHandler is the agent API over the ingress with the admission and the run composed from the process's parts: nil without Mode 2's settings, and an
// error, with the routes refusing every request, while any part is missing (A1679).
func modeTwoHandler(in *agentIngress, c Components, surf *Surfaces, env Env, clk clock.Clock, ids proposalIDs) (http.Handler, error) {
	if in == nil {
		return nil, nil
	}
	pin := proposalPartsIn{Env: env, Clock: clk, Packs: c.Understanding.Packs, Records: c.Records, Own: c.ownCapability}
	pin.Rec, _ = c.Ports.Recorder.(*orchestratorRecorder)
	if in.Journal != nil {
		pin.Hold = journalRunHold{in.Journal}
	}
	if surf != nil && surf.Gateway != nil {
		pin.Starter = surf.Gateway.starter
	}
	if surf != nil && surf.Runner != nil { // a nil *WriteRunner in the interface would not be nil: only a built runner is given
		pin.Runner = surf.Runner
	}
	admit, run, err := composeProposalParts(pin)
	if err != nil {
		return nil, err
	}
	return proposalHandler(in, admit, run, ids, ids, clk)
}

// proposalIDs mints the gateway's ids (prp_, int_) and the edge's (the correlation): the process's one id source.
type proposalIDs interface {
	proposalgateway.IDs
	session.IDs
}

// ownCapabilityFrom is the node's own write exactly as Trust reads it (wire_decisions.go): from the pack of the tenant's set that declares the node, through the
// router, for a tenant bound to a set; from the process's one pack otherwise. Any failure to find that pack answers none (fail closed, A1394).
func ownCapabilityFrom(pack *trustpack.Pack, router *packRouter) ownCapabilityOf {
	return func(tenantID, node string) string {
		if router.hasSet(tenantID) {
			rp, err := router.PackOfNode(tenantID, node)
			if err != nil {
				return ""
			}
			tp, err := rp.TrustPack()
			if err != nil || tp == nil {
				return ""
			}
			return tp.OwnCapability(node)
		}
		if pack == nil {
			return ""
		}
		return pack.OwnCapability(node)
	}
}
