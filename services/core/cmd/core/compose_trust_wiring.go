package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/evidence/standinsource"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/plangraphs"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/intakesources"
	ownershipport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/ownership"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// compose_trust_wiring.go is the part of the final composition that does not need the events route (STM-01; A643, A550, A551, A612, A512, interim, relayed, not yet committed; REQ-STM-001,
// REQ-TRU-009, REQ-INT-001; INV-12, INV-14, INV-16; AGENT-13, AGENT-16). It builds the Trust inputs of lane 2 (buildTrustInputs) and the decisions of lane 3 (buildDecisions) over the ONE
// manifest-verified pack and the ONE set of Trust logins the composition opens, and says what is still missing. A part whose input is absent is a named gap with fixed text and no value
// (A469, A486); a part whose input is present and invalid stops the process. No setting is added: it reads the settings the lanes already name.

// The fixed texts of the gaps that this file names itself (the decisions lane's are in wire_decisions.go). They say what an adapter lacks, never a value.
const (
	needWriteRule       = "the pack's write rule over the stored intent's slot values (not on main)"
	needEvidenceMapping = "the evidence mapping and the rule set of the Understanding half"
	needScreen          = "the injection screen of the payload reader (screen, correlation source, alert)"
	needListEntities    = "the list entities of the evidence mapping (none is listed, or the pack and the mapping are absent)"
	needReconcilerData  = "the pack's escalation reason of a classification and the capabilities allowed under a freeze"
	needClockRoutes     = "the clock routes and the anchor events of the pack"
	// needTrustLimits is the Clocks gap's reason. The limits file (A612, interim, relayed, not yet committed) holds numbers the Clocks adapter needs, and its loader is noema#910, which is
	// not on main. Until it merges Clocks is a named gap. When the loader lands, a refused result must stop the start or leave Clocks a named gap that FAILS CLOSED: never a default and
	// never a number written here (AGENT-16). TestTheLimitsFileIsANamedGapThatFailsClosedAndNeverADefault pins this comment.
	needTrustLimits = "the Trust limits file (trust_limits.json: no loader on main)"
)

// wiredAdapters are the TrustAdapters fields this wiring is responsible for, in the order of the struct.
var wiredAdapters = []string{"Intents", "Writes", "Candidates", "Ownership", "Evidence", "Reconciler", "Policies", "Clocks", "Confirmations", "Planner", "Recorder"}

// trustWiringIn is everything the composition hands to the wiring. Pools is the one set of per-tenant Trust logins (trust_rw), opened once by the composition and shared with Trust
// itself. The parts production does not have yet (the enterprise read, the injection screen, the list convention, the Record write login, the sealed-facts source) are left zero, and the
// adapters that need them are named gaps; a test passes SYNTHETIC ones through the same fields.
type trustWiringIn struct {
	Env   Env
	Clock clock.Clock
	// Obs, when set, times the Record appends of the Trust decision writer (OBS-06). Nil observes nothing.
	Obs     *obsMetrics
	Pack    *trustpack.Pack
	Tenants []string
	Pools   map[string]*pgxpool.Pool
	Signer  grants.Signer // Trust's signer (SEC-20)
	// CustodySigners are the signers the process composed and signs with, by identity (a managed signer from managedSignerOf), for the key-custody check (SEC-24; A2017). They must be the signers in use:
	// the check reads their backend. Trust's own (Signer) is added by its key ID. An identity with none is not managed, and a real tenant's GOVERNED then reads ASSISTED.
	CustodySigners map[string]signer.Signer
	// Understanding is what buildUnderstanding made (the rule set and the one evidence mapping, A333): the Reconciler's own, never a second mapping.
	Understanding   UnderstandingParts
	OwnershipReader ownershipport.ScopedReader
	// Read is the principal-scoped candidate search of the one tenant it serves (A935: the stand-in, for G1); Candidates and Ownership are built over it. Nil: a named gap.
	Read *standinsource.Source
	// MoreReads are the sources of the other tenants of a deployment with one stand-in per tenant (A1402); each is served by its own scoped read and never by another's. Empty: the one tenant of Read.
	MoreReads []*standinsource.Source
	// ReadReport, when set, is told what each candidate read asked and got, by names and counts only (A1401). Nil says nothing.
	ReadReport func(kind string, filters []string, candidates int, err error)
	// ReadMissing names the settings of the source that are absent when some are given.
	ReadMissing []string
	// CandidateIntents reads the stored intent. Nil: the intent store over the Read tenant's Trust login.
	CandidateIntents trustport.CandidateIntents
	Screen           ScreenDeps
	// Verified is the one verified load the pack was built from, with the bytes of every file the manifest pins (A722): the Clocks adapter reads the limits file from it.
	Verified packload.Pack
	// RecordReads is the Record's per-tenant read login, through which the freeze row and the Recorder's facts read the chain. Nil: a named gap.
	RecordReads  reconstruct.TenantDBs
	ListEntities map[string]intakesources.ListSpec
	Begin        trustport.TxBeginner
	Facts        trustport.RecordFactSource
	// Unopenable is the process's one counter of the handoffs nobody can open (EXE-18, A2121).
	Unopenable *unopenableHandoffs
}

// trustWired is what the wiring built and why the rest is not.
type trustWired struct {
	Inputs    trustInputs
	Decisions decisionParts
	// signer is the core-trust Record ring the freeze row signs under, read only through TrustSigner (A1022).
	signer chain.Signer
	// classifier is the Evidence reconciler built over the same rule set and mapping, read only through Classifier (A1022).
	classifier readseal.Reconciler
	// read is Candidates and what the one candidate read still lacks (compose_candidates.go).
	read composedRead
	// PackSets is the pack set of each tenant that has bindings (TRU-19, A1141), built and recorded (PACK_LOADED) when NOEMA_PACK_SET_ROOT is given; nil without it. The consumers still take the one pack.
	PackSets map[string]packset.Set
	// Locales gives an explanation the locale its tenant is bound to, and refuses a tenant with none (A1195); the explanation composition takes it as its rowreader.Locales.
	Locales tenantLocales
	// Routed answers the Trust ports that read a pack (Capabilities, Scope, Authority, Writes) from the pack of the session's tenant (A1174, A1161); nil without a pack set, and then the single pack answers.
	Routed *routedTrust
	// RoutedInputs answers Ownership, Evidence, Reconciler, Policies and Clocks from the pack of the session's tenant that declares the intent node (GW1, A1359); nil without a pack set, and then the single pack answers.
	RoutedInputs *routedInputs
	// RoutedDecisions answers Intents, Planner, Confirmations and Recorder the same way (GW1, A1359).
	RoutedDecisions *routedDecisions
	// HeldCandidates is, for each tenant with a node whose subject is the one the principal holds, the T7 read of that list (GW1, A1396); empty otherwise.
	HeldCandidates map[string]heldRanker
	// HeldSource and HeldClassifiers are what the held Evidence read needs from the Trust wiring (A1396): the enterprise's connector and the classifier of each pack by ref.
	HeldSource      ownedSource
	HeldClassifiers map[string]readseal.Reconciler
	// HeldSource and HeldClassifiers are what the held Evidence read needs from the Trust wiring (A1396): the enterprise's connector and the classifier of each pack by ref.
	Reasons map[string][]string
}

// givenSetting reports whether a setting is present; a present one is read by read, and an invalid one is an error that names the setting and never the value (A469).
func givenSetting[T any](env Env, name string, read func(Env, string) (T, error)) (v T, given bool, err error) {
	if env.Getenv == nil || env.Getenv(name) == "" {
		return v, false, nil
	}
	v, err = read(env, name)
	return v, err == nil, err
}

func wholeBytes(env Env, name string) (int64, error) { return wholeNumber(env, name, " of bytes") }

// planTextUpperLimit is the largest the Planner's text bound may be set (A758). A bound above it is refused, not clamped.
const planTextUpperLimit = 4096

func planTextBytes(env Env, name string) (int64, error) {
	n, err := wholeBytes(env, name)
	if err != nil {
		return 0, err
	}
	if n > planTextUpperLimit {
		return 0, fmt.Errorf("cmd/core: %s must be a whole positive number of bytes no greater than %d", name, planTextUpperLimit)
	}
	return n, nil
}

// wireTrustInputs builds the Trust inputs and the decisions from what the composition has. It dials nothing. An absent input leaves its adapter nil and named in Reasons; an invalid one
// is an error whose text names the setting or the part and carries no value, tenant or word of the pack.
func wireTrustInputs(in trustWiringIn) (trustWired, error) {
	timeout, timeoutGiven, err := givenSetting(in.Env, EnvTrustDBTimeout, recorderSettingMS)
	if err != nil {
		return trustWired{}, err
	}
	bound, boundGiven, err := givenSetting(in.Env, EnvPayloadMaxBytes, wholeBytes)
	if err != nil {
		return trustWired{}, err
	}
	reconcileTimeout, reconcileGiven, err := givenSetting(in.Env, EnvTrustReconcileTimeout, recorderSettingMS)
	if err != nil {
		return trustWired{}, err
	}
	planBound, planGiven, err := givenSetting(in.Env, EnvPlanTextMaxBytes, planTextBytes) // A705: required, no default; an invalid value stops the process and names no value
	if err != nil {
		return trustWired{}, err
	}
	read, err := composeCandidates(&in, timeout) // before the Trust inputs: it gives Ownership its reader
	if err != nil {
		return trustWired{}, err
	}
	lists := in.ListEntities
	if lists == nil && in.Pack != nil && in.Understanding.Mapping != nil {
		if lists, err = listEntitiesFromDescriptors(in.Pack.PackBytes(), in.Understanding.Mapping); err != nil { // A545: from the mapping and the pack's descriptors
			return trustWired{}, err
		}
	}
	ti := trustInputsIn{
		Pack: in.Pack, Tenants: in.Tenants, Pools: in.Pools, Timeout: timeout, Clock: in.Clock, RuleSet: in.Understanding.RuleSet, Mapping: in.Understanding.Mapping,
		Screen: in.Screen, ListEntities: lists, NoLists: in.ListEntities == nil && lists != nil && len(lists) == 0, OwnershipReader: in.OwnershipReader, ReconcileTimeout: reconcileTimeout,
	}
	switch {
	case len(in.Verified.Pack) > 0:
		ti.Verified = in.Verified // the one verified load, with the limits file the manifest pinned (A722)
	case in.Pack != nil:
		ti.Verified = packload.Pack{Pack: in.Pack.PackBytes()} // the one source of the pack's bytes (A548, INV-16)
	}
	if timeoutGiven && boundGiven && len(in.Pools) > 0 {
		ti.Payloads = &trustPayloads{pools: in.Pools, maxBytes: bound} // over the shared logins: no second set
	}
	if ti.PolicyVersions, err = policyVersions(in.Env); err != nil {
		return trustWired{}, err
	}
	inputs, err := buildTrustInputs(ti)
	if err != nil {
		return trustWired{}, err
	}
	sets, err := wirePackSets(in, timeout, timeoutGiven)
	if err != nil {
		return trustWired{}, err
	}
	if len(sets) > 0 && in.Understanding.BindPacks != nil { // A1361: each pack of each tenant's set gets its own Understanding parts and Interpreter, from the bytes the set verified
		if err := in.Understanding.BindPacks(sets); err != nil {
			return trustWired{}, err
		}
	}
	routed, err := buildRoutedTrust(in, sets, timeout)
	if err != nil {
		return trustWired{}, err
	}
	var routedIns *routedInputs
	var routedDec *routedDecisions
	loaded := [][]byte{ti.Verified.Pack}
	var heldCands map[string]heldRanker
	var heldSrc ownedSource
	var heldClass map[string]readseal.Reconciler
	if routed != nil && in.Understanding.Packs != nil { // GW1, A1359: the inputs that read about a target are built per pack of each tenant's set and routed by the intent node
		var own map[string]trustInputsIn
		if routedIns, own, err = buildRoutedInputs(ti, routed.router, in.Understanding.Packs); err != nil {
			return trustWired{}, err
		}
		for _, o := range own {
			loaded = append(loaded, o.Verified.Pack)
		}
		pd := packDecisionsIn{In: in, Base: ti, Inputs: routedIns.byRef, Own: own, Routed: routed}
		if planGiven {
			pd.PlanText = int(planBound)
		}
		var herr error
		if heldSrc, herr = heldSourceFrom(in.Env); herr != nil {
			return trustWired{}, herr
		}
		if heldCands, herr = applyHeld(heldSrc, routed.router, in.Understanding.Packs, routedIns.byRef); herr != nil {
			return trustWired{}, herr
		}
		if !isNilValue(heldSrc) {
			if heldClass, herr = heldClassifiers(own); herr != nil {
				return trustWired{}, herr
			}
		}
		if routedDec, err = buildRoutedDecisions(pd, routed.router); err != nil {
			return trustWired{}, err
		}
	}
	if err := servesAPolicy(ti.PolicyVersions, loaded); err != nil {
		return trustWired{}, err
	}
	di, err := decisionInputsFrom(in)
	if err != nil {
		return trustWired{}, err
	}
	var ring chain.Signer
	var classifier readseal.Reconciler
	if isNilValue(in.Begin) && isNilValue(in.Facts) { // A788: the seams are built here from the Record reads; a caller that gives its own keeps them
		if b, f, r, cl, ferr := buildRecordFacts(in, ti, inputs, routed); ferr != nil {
			return trustWired{}, ferr
		} else if b != nil && f != nil {
			di.Begin, di.Facts, ring, classifier = b, f, r, cl
		}
	}
	if planGiven {
		di.PlanTextMaxBytes = int(planBound)
	}
	decisions, err := buildDecisions(di)
	if err != nil {
		return trustWired{}, err
	}
	w := trustWired{Inputs: inputs, Decisions: decisions, PackSets: sets, Locales: newTenantLocales(sets), Routed: routed, RoutedInputs: routedIns, RoutedDecisions: routedDec, HeldCandidates: heldCands, HeldSource: heldSrc, HeldClassifiers: heldClass, Reasons: map[string][]string{}, signer: ring, classifier: classifier, read: read}
	w.reasons(in, timeoutGiven, boundGiven, len(lists) > 0, reconcileGiven)
	return w, nil
}

// reasons fills Reasons for every adapter that is still unbuilt.
func (w *trustWired) reasons(in trustWiringIn, timeoutGiven, boundGiven, haveLists, reconcileGiven bool) {
	for _, g := range w.Decisions.Gaps {
		if slices.Contains(wiredAdapters, g.Adapter) {
			w.Reasons[g.Adapter] = slices.Clone(g.Missing)
		}
	}
	unbuilt := w.Unbuilt()
	add := func(adapter string, texts ...string) {
		if slices.Contains(unbuilt, adapter) {
			w.Reasons[adapter] = append(w.Reasons[adapter], texts...)
		}
	}
	var read []string // what the two database-backed inputs share
	if in.Pack == nil {
		read = append(read, needPack)
	}
	if in.Understanding.Mapping == nil || in.Understanding.RuleSet == nil {
		read = append(read, needEvidenceMapping)
	}
	if !screenGiven(in.Screen) {
		read = append(read, needScreen)
	}
	if len(in.Pools) == 0 {
		read = append(read, needTrustLogins)
	}
	if !timeoutGiven {
		read = append(read, EnvTrustDBTimeout)
	}
	if !boundGiven {
		read = append(read, EnvPayloadMaxBytes)
	}
	add("Writes", needWriteRule)
	add("Candidates", w.read.missingForCandidate...)
	add("Ownership", w.read.missingRead...)
	add("Evidence", read...)
	rec := []string{needReconcilerData}
	if !reconcileGiven {
		rec = append(rec, EnvTrustReconcileTimeout)
	}
	add("Reconciler", rec...)
	policies := slices.Clone(read)
	if !haveLists {
		policies = append(policies, needListEntities)
	}
	add("Policies", policies...)
	add("Clocks", needTrustLimits, needClockRoutes)
}

func screenGiven(d ScreenDeps) bool {
	return !isNilValue(d.Screen) && !isNilValue(d.Alert) && d.Correlation != nil
}

// fill sets every adapter of the wiring that was built on a and leaves every other field as it was.
func (w trustWired) fill(a TrustAdapters) TrustAdapters {
	a = w.Decisions.fill(w.Inputs.fill(a))
	if w.read.candidates != nil {
		a.Candidates = w.read.candidates
	}
	if len(w.HeldCandidates) > 0 { // GW1, A1396: the held list is asked first for its own nodes; every other node is the process's own
		a.Candidates = routedCandidates{base: w.read.candidates, held: w.HeldCandidates}
	}
	if w.Routed != nil { // the tenant's own set answers; the single pack's adapters are dropped, never mixed with it (A1161)
		a.Capabilities, a.Scope, a.Authority, a.Writes = w.Routed, w.Routed, w.Routed, w.Routed
		a.RateLimits = w.Routed.router // T11's limit too (REQ-TRU-012): the descriptor of the tenant's own pack, never the single pack's
	}
	if w.RoutedDecisions != nil { // an adapter the single pack built is replaced by the routed one; one it could not build stays a named gap
		if w.Decisions.Intents != nil {
			a.Intents = w.RoutedDecisions
		}
		if w.Decisions.Planner != nil {
			a.Planner = w.RoutedDecisions
		}
		if w.Decisions.Confirmations != nil {
			a.Confirmations = w.RoutedDecisions
		}
		if w.Decisions.Recorder != nil {
			a.Recorder = w.RoutedDecisions
		}
	}
	if w.RoutedInputs != nil { // likewise for the inputs that read about a target: each pack's own, never the single pack's. An input the single pack could not build (a part it needs is absent) stays a named gap.
		if w.Inputs.Ownership != nil || len(w.HeldCandidates) > 0 { // a held pack's Ownership is built by the routed inputs, not by the single pack
			a.Ownership = w.RoutedInputs
		}
		if w.Inputs.Evidence != nil {
			a.Evidence = w.RoutedInputs
		}
		if w.Inputs.Reconciler != nil {
			a.Reconciler = w.RoutedInputs
		}
		if w.Inputs.Policies != nil {
			a.Policies = w.RoutedInputs
		}
		if w.Inputs.Clocks != nil {
			a.Clocks = w.RoutedInputs
		}
	}
	return a
}

// Unbuilt names, in the order of TrustAdapters, the adapters of the wiring that are not built.
func (w trustWired) Unbuilt() []string {
	var out []string
	for _, n := range unsetAdapters(w.fill(TrustAdapters{})) {
		if slices.Contains(wiredAdapters, n) {
			out = append(out, n)
		}
	}
	return out
}

// memoPackSource makes the pack source answer once: the pack is loaded and verified one time for the whole composition, and every caller gets that one answer, a failure included (A548,
// INV-16). A second read of the directory could give another pack than the one the Trust adapters were built from.
func memoPackSource(src PackSource) PackSource {
	var once sync.Once
	var pack *trustpack.Pack
	var err error
	return func(env Env) (*trustpack.Pack, error) {
		once.Do(func() { pack, err = src(env) })
		return pack, err
	}
}

// stillUnbuilt keeps the names of an UnbuiltAdaptersError that are not yet built: a name that is a field of TrustAdapters stays only while the field is unset; any other name (the pack's
// own gaps) stays.
func stillUnbuilt(names []string, a TrustAdapters) []string {
	unset := unsetAdapters(a)
	fields := unsetAdapters(TrustAdapters{})
	var out []string
	for _, n := range names {
		if !slices.Contains(fields, n) || slices.Contains(unset, n) {
			out = append(out, n)
		}
	}
	return out
}

// planContextsFromRequest is plangraphs.PlanContexts over the fields of the intake's PlanRequest (A550): the capabilities to plan now, the winning PERMIT rule's params as T11 read them,
// the facts a continuation learned from verified results and the evidence packet, copied and nothing else. It reads no store and no pack.
type planContextsFromRequest struct{}

var _ plangraphs.PlanContexts = planContextsFromRequest{}

func (planContextsFromRequest) PlanContext(ctx context.Context, r intake.PlanRequest) (plangraphs.PlanContext, error) {
	if err := ctx.Err(); err != nil {
		return plangraphs.PlanContext{}, err
	}
	pc := plangraphs.PlanContext{Runnable: slices.Clone(r.Capabilities), Facts: maps.Clone(r.Facts), EvidencePacket: r.EvidencePacket}
	if r.PolicyParams != nil {
		pc.PolicyParams = make(map[string]map[string]string, len(r.PolicyParams))
		for capability, params := range r.PolicyParams {
			pc.PolicyParams[capability] = maps.Clone(params)
		}
	}
	return pc, nil
}

// decisionInputsFrom is what the decisions lane consumes from the wiring: the process inputs, the shared Trust logins and the pack's confirmation TTL ceiling (A561, A724).
func decisionInputsFrom(in trustWiringIn) (decisionInputs, error) {
	di := decisionInputs{Env: in.Env, Clock: in.Clock, Pack: in.Pack, Signer: in.Signer, Begin: in.Begin, Facts: in.Facts, Obs: in.Obs, RecordReads: in.RecordReads, Unopenable: in.Unopenable}
	if len(in.Pools) > 0 {
		di.Pools = trustport.PoolsOf(in.Pools)
	}
	di.RequestPools = in.Pools
	ceiling, err := confirmationTTLCeiling(in.Pack)
	if err != nil {
		return decisionInputs{}, err
	}
	di.ConfirmationTTLCeiling = ceiling
	signers := custodySignersOf(in.Signer)
	maps.Copy(signers, in.CustodySigners)
	custody, err := custodyFactsOf(custodyIn{Env: in.Env, Clock: in.Clock, Signers: signers})
	switch {
	case errors.Is(err, errCustodyUnset): // no setting at all: no custody is composed, and a real tenant's GOVERNED reads ASSISTED (A2017)
	case err != nil:
		return decisionInputs{}, err
	default:
		di.Custody = custody
	}
	return di, nil
}

// confirmationTTLCeiling is the pack's `confirmation_ttl_ceiling_ms` as a duration, read from the verified trust limits the pack kept (trustlimits, A612; no number of this package, AGENT-16).
// A pack that kept no limits files, and no pack, give zero: the Writer then writes no CONFIRM request (fail closed) and the Confirmations gap stays named. Limits that are kept and do
// not load are an error, as the Clocks adapter's are.
func confirmationTTLCeiling(p *trustpack.Pack) (time.Duration, error) {
	if p == nil || len(p.LimitsFiles()) == 0 {
		return 0, nil
	}
	limits, _, err := trustLimitsOf(packload.Pack{Pack: p.PackBytes(), Limits: p.LimitsFiles()})
	if err != nil {
		return 0, err
	}
	ms, err := limits.ConfirmationTTLCeilingMS()
	if err != nil {
		return 0, inputsFail("the pack's confirmation TTL ceiling cannot be read", err)
	}
	return time.Duration(ms) * time.Millisecond, nil
}
