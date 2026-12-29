package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/handoffbind"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/trust/exposure"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// wire_decisions.go is the decisions lane of the G1 final composition (STM-01; A537, interim, relayed, recorded in docs#229; REQ-STM-001, REQ-TRU-002, REQ-TRU-008, REQ-TRU-009;
// INV-03, INV-16, AGENT-16): Intents, the Recorder, the Confirmations path and the Planner. It builds what can be built from what is on main, and names the rest as gaps.

// The fixed texts of a gap: what an adapter lacks, never a value (A469, A486). They are the only words a gap uses.
const (
	needTrustLogins    = "the Trust logins (NOEMA_TRUST_DSN_DIR)"
	needPack           = "the verified pack"
	needGrantKeys      = "the grant keys"
	needRecordLogin    = "the Record write login of the core-trust identity"
	needSealedFacts    = "the sealed-facts source (snapshot reader, step facts, policy id)"
	needRequestRead    = "a read of a confirmation request by its id (the store has Latest only)"
	needRequestEvents  = "the Record events of the confirmation store (no confirm-request or confirm-event contract)"
	needConfirmPolicy  = "the pack's confirmation expiry and the capability an intent confirms (the pack gives the approver requirement only)"
	needRunnableAdapt  = "an intake.Runnable adapter over the pack's graph conditions"
	needHandoffAdapter = "an intake.Handoffs adapter over the pack's handoff routes"
)

// The settings of the core-trust Record signing keys (A548, interim, relayed, not yet committed): the decision records are signed on the Go side and verified by the database
// (migrations 0012 and 0019). Both are required with the other Recorder inputs and neither has a default (A330).
const (
	// EnvTrustKeyDir names the directory that holds the signing keys of the identity core-trust (core-trust.ed25519.<n>.key, mode 0400; execution/signing.LoadRing).
	EnvTrustKeyDir = "NOEMA_TRUST_KEY_DIR"
	// EnvTrustKeyMaxActive is how many keys of that identity may be mounted at once: the rotation overlap (REQ-SEC-005). A positive integer.
	EnvTrustKeyMaxActive = "NOEMA_TRUST_KEY_MAX_ACTIVE"
)

// Adapter names of the gaps that are not a TrustAdapters field: fields of intake.Service.
const (
	gapServiceRunnable = "Service.Runnable"
	gapServiceHandoffs = "Service.Handoffs"
)

// decisionGap names one thing of the decisions lane that is not built and what it lacks. Adapter is a TrustAdapters field name (or a Service field); Missing is fixed text.
type decisionGap struct {
	Adapter string
	Missing []string
}

// decisionInputs are what the lane consumes from the process and from the other lanes. Each one that is absent is named in a gap; none has a default.
type decisionInputs struct {
	Env     Env
	Clock   clock.Clock
	Pools   trustport.TenantPools
	Pack    *trustpack.Pack
	Signer  grants.Signer // Trust's signer from trust/custody (SEC-20): the issuer of grants and the signer of Decision Records
	Begin   trustport.TxBeginner
	Facts   trustport.RecordFactSource
	Entropy io.Reader
	// PlanTextMaxBytes is the bound of every string a slot gives the Planner (plangraphs.Adapter.MaxTextBytes), from NOEMA_PLAN_TEXT_MAX_BYTES (A705): zero is the gap.
	PlanTextMaxBytes int
	// ConfirmationTTLCeiling is the pack's confirmation_ttl_ceiling_ms as a duration (A561). Zero: the Writer writes no CONFIRM request.
	ConfirmationTTLCeiling time.Duration
	// RequestPools are the Trust logins of the tenants as pools: the confirmation store is the Trust login of one tenant (A710). Empty: the store is not built.
	RequestPools map[string]*pgxpool.Pool
	// Obs, when set, times the Record appends of the Trust decision writer (OBS-06). Nil observes nothing.
	Obs *obsMetrics
	// RecordReads is the Record's per-tenant read login, through which the Recorder reads a target's freeze row (RES-02). Nil: a decision that freezes its target is refused.
	RecordReads reconstruct.TenantDBs
	// Unopenable counts the handoffs that nobody can open and alerts on the ones of a live tenant (EXE-18, A2121). One for the process, whatever packs a tenant has.
	Unopenable *unopenableHandoffs
	// TenantPacks are the packs of each tenant's set (GW1, A1359): a handoff about no capability is open when any of them is live (EXE-18, A2121). A nil one could not be decoded. Empty for the process's one pack.
	TenantPacks map[string][]*trustpack.Pack
	// Custody is the source of the key-custody facts (SEC-24; A2017, A2131), composed from the settings of the key custody. Nil: none is composed and a real tenant's GOVERNED reads ASSISTED.
	Custody modegate.CustodyFacts
}

// decisionParts is what the lane built. A nil adapter is in Gaps.
type decisionParts struct {
	Intents       intake.Intents
	Recorder      intake.Recorder
	Planner       intake.Planner
	Confirmations intake.Confirmations
	// RequestStores is each tenant's confirmation store, over that tenant's own Trust login, with the Record events of the store (A710, A724). It is not the Confirmations adapter, which
	// still lacks the request read and the confirm policy. Nil when a part it needs is absent.
	RequestStores map[string]*trustpg2.Requests
	Gaps          []decisionGap
}

// buildDecisions builds the adapters of the lane from its inputs and returns them with the gaps. A setting or an input that is absent is a gap (A486: the process starts, /readyz names
// the adapter); a present setting that is invalid, pack bytes the adapter cannot trust and an escalation graph the pack lacks are errors that name the setting and never a value (A469,
// INV-16). No setting has a default (A330). The adapters it cannot build at all are gaps that always appear: Confirmations, Planner and the two Service fields.
func buildDecisions(in decisionInputs) (decisionParts, error) {
	var p decisionParts
	intents, intentsMissing, err := decisionIntents(in)
	if err != nil {
		return decisionParts{}, err
	}
	rec, stores, recMissing, err := decisionRecorderAndStores(in)
	if err != nil {
		return decisionParts{}, err
	}
	p.Intents, p.Recorder, p.RequestStores = intents, rec, stores
	add := func(adapter string, missing []string) {
		if len(missing) > 0 {
			p.Gaps = append(p.Gaps, decisionGap{Adapter: adapter, Missing: missing})
		}
	}
	add("Intents", intentsMissing)
	planner, plannerMissing, err := decisionPlanner(in, intents)
	if err != nil {
		return decisionParts{}, err
	}
	p.Planner = planner
	confirmations, confirmMissing, err := decisionConfirmations(in, p.RequestStores, planner)
	if err != nil {
		return decisionParts{}, err
	}
	p.Confirmations = confirmations
	if len(p.RequestStores) == 0 {
		confirmMissing = append([]string{needRequestEvents}, confirmMissing...) // no store means no Record events of the store either
	}
	add("Confirmations", confirmMissing) // the gaps follow the order of the TrustAdapters fields: Confirmations before Planner
	add("Planner", plannerMissing)
	add("Recorder", recMissing)
	add(gapServiceRunnable, []string{needRunnableAdapt})
	add(gapServiceHandoffs, []string{needHandoffAdapter})
	return p, nil
}

// fill sets the adapters this lane built on a TrustAdapters and leaves every other field as it is: a gap leaves its field unset, and an unset field is named by /readyz.
func (p decisionParts) fill(a TrustAdapters) TrustAdapters {
	if p.Intents != nil {
		a.Intents = p.Intents
	}
	if p.Recorder != nil {
		a.Recorder = p.Recorder
	}
	if p.Planner != nil {
		a.Planner = p.Planner
	}
	if p.Confirmations != nil {
		a.Confirmations = p.Confirmations
	}
	return a
}

// absent is true for a nil input, a typed nil inside an interface included (no quiet nil, INV-03).
func absent(v any) bool {
	if v == nil {
		return true
	}
	r := reflect.ValueOf(v)
	switch r.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan, reflect.Interface:
		return r.IsNil()
	}
	return false
}

// decisionIntents builds the admitted-intent store adapter (REQ-TRU-003): the verified pack's bytes, the tenant's own Trust login and the read bound of EnvTrustDBTimeout.
func decisionIntents(in decisionInputs) (intake.Intents, []string, error) {
	var missing []string
	if absent(in.Pools) {
		missing = append(missing, needTrustLogins)
	}
	if in.Pack == nil {
		missing = append(missing, needPack)
	}
	var timeout time.Duration
	if in.Env.Getenv(EnvTrustDBTimeout) == "" {
		missing = append(missing, EnvTrustDBTimeout)
	} else {
		var err error
		if timeout, err = recorderSettingMS(in.Env, EnvTrustDBTimeout); err != nil {
			return nil, nil, err
		}
	}
	if len(missing) > 0 {
		return nil, missing, nil
	}
	si, err := trustport.NewStoredIntents(in.Pools, in.Pack.PackBytes(), timeout) // the Pack is the one source of the pack's bytes (A548, INV-16)
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: the admitted-intent store adapter: %w", err)
	}
	return si.WithOwnCapability(in.Pack.OwnCapability), nil, nil // GW1 (A1390): a write node that names no capability slot asks for its own graph's write
}

// decisionPlanner builds the Planner (compose_planner.go) from the pack, the Intents adapter above and the tenant's Trust login with the same read bound; the text bound has no
// source, so with PlanTextMaxBytes zero it is the one gap that remains once the rest is present.
func decisionPlanner(in decisionInputs, intents intake.Intents) (intake.Planner, []string, error) {
	var docs slotDocuments
	if !absent(in.Pools) && in.Env.Getenv(EnvTrustDBTimeout) != "" {
		timeout, err := recorderSettingMS(in.Env, EnvTrustDBTimeout)
		if err != nil {
			return nil, nil, err
		}
		if docs, err = newPoolDocuments(in.Pools, timeout); err != nil {
			return nil, nil, fmt.Errorf("cmd/core: the Planner's document reader: %w", err)
		}
	}
	return buildPlanner(plannerInputs{Pack: in.Pack, Intents: intents, Docs: docs, MaxTextBytes: in.PlanTextMaxBytes})
}

// decisionRecorderAndStores builds the Decision Record writer (REQ-TRU-008, REQ-TRU-010) from decisionRecorderConfig and, over the same core-trust appender, each tenant's confirmation
// store with the Record events of the store (A710, A724): the store appends in its own transaction, so a row and its event commit together (PERD 32.4). The DeclinedRequestID mapping
// is noema#892's: nothing here touches it. With the configuration incomplete there is no Recorder and no store (fail closed); with no tenant logins there are no stores.
func decisionRecorderAndStores(in decisionInputs) (intake.Recorder, map[string]*trustpg2.Requests, []string, error) {
	cfg, missing, err := decisionRecorderConfig(in)
	if err != nil || len(missing) > 0 {
		return nil, nil, missing, err
	}
	ra, err := trustport.NewRecorderAdapter(cfg)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("cmd/core: the Recorder: %w", err)
	}
	gen, ok := cfg.IDs.(*ids.Generator)
	if !ok || len(in.RequestPools) == 0 {
		return ra, nil, nil, nil
	}
	// A2276: the stores verify the signature Trust put on a request, with Trust's public key directory. A store without the two settings is not built (the answers would all be refused).
	verifier, verr := newRequestVerifier(in.Env)
	if verr != nil {
		return ra, nil, []string{"the request verifier: " + verr.Error()}, nil
	}
	stores := make(map[string]*trustpg2.Requests, len(in.RequestPools))
	for tenant, pool := range in.RequestPools {
		if pool == nil {
			continue
		}
		stores[tenant] = &trustpg2.Requests{Pool: pool, IDs: gen, Events: trustpg2.RecordEvents{Appender: cfg.Appender}, Verifier: verifier}
	}
	return ra, stores, nil, nil
}

// decisionRecorderConfig is the Recorder's configuration: the three lifetimes of loadRecorderSettings and the seams no adapter on
// main fills. With anything absent it returns the names of what is absent and no configuration.
func decisionRecorderConfig(in decisionInputs) (trustport.RecorderConfig, []string, error) {
	var missing []string
	present := 0
	for _, n := range []string{EnvTrustGrantLifetimeMS, EnvTrustRecordLifetimeMS, EnvTrustTxTimeoutMS} {
		if in.Env.Getenv(n) == "" {
			missing = append(missing, n)
			continue
		}
		present++
		if _, err := recorderSettingMS(in.Env, n); err != nil {
			return trustport.RecorderConfig{}, nil, err
		}
	}
	ring, keyMissing, err := decisionSigningRing(in.Env)
	if err != nil {
		return trustport.RecorderConfig{}, nil, err
	}
	var cfg trustport.RecorderConfig
	for _, need := range []struct {
		absent bool
		text   string
	}{{in.Pack == nil, needPack}, {absent(in.Signer), needGrantKeys}, {absent(in.Begin), needRecordLogin}, {absent(in.Facts), needSealedFacts}} {
		if need.absent {
			missing = append(missing, need.text)
		}
	}
	missing = append(missing, keyMissing...)
	if present == 3 {
		s, err := loadRecorderSettings(in.Env) // grant at most record (A503)
		if err != nil {
			return trustport.RecorderConfig{}, nil, err
		}
		cfg.GrantLifetime, cfg.RecordLifetime, cfg.TxTimeout = s.GrantLifetime, s.RecordLifetime, s.TxTimeout
	}
	if len(missing) > 0 {
		return trustport.RecorderConfig{}, missing, nil
	}
	if absent(in.Clock) {
		return trustport.RecorderConfig{}, nil, errors.New("cmd/core: the Recorder needs the clock: it is not configured")
	}
	entropy := in.Entropy
	if entropy == nil {
		entropy = rand.Reader
	}
	cfg.Begin, cfg.Facts, cfg.Signer, cfg.Clock, cfg.IDs, cfg.Entropy = in.Begin, in.Facts, in.Signer, in.Clock, ids.New(in.Clock, entropy), entropy
	cfg.ConfirmationTTLCeiling = in.ConfirmationTTLCeiling
	cfg.RateLimits = trustport.OnePackLimits{Pack: in.Pack} // T11's limit counted again in the grant-issue transaction (TRU-11, A1675): this decisions instance's own pack, the tenant's under routing
	cfg.Appender = in.Obs.appender(&chain.Appender{Clock: in.Clock, IDs: cfg.IDs, Signers: map[string]chain.Signer{trustRecordIdentity: ring}})
	cfg.Reserver = &exposure.Meter{Rec: cfg.Appender} // the exposure meter inside the Recorder's own transaction (A1130): ReserveIn needs the appender and the caller's deadline only
	if in.Unopenable == nil {                         // a matter that is lost to every operator must not be lost in silence
		return trustport.RecorderConfig{}, nil, errors.New("cmd/core: the Recorder needs the counter of the handoffs nobody can open: it is not configured")
	}
	cfg.Unopenable = in.Unopenable
	cfg.Handoffs = handoffbind.Binder{} // EXE-18: each ESCALATE is bound to the tenant's handoff setting
	var custody *custodyWiring
	if in.Custody != nil { // A2017: the key custody, asked at grant issuance and when a handoff names the mode; none composed means every real tenant's GOVERNED reads ASSISTED
		alerts, err := newCustodyAlerts(custodyAlertsIn{Begin: in.Begin, Appender: cfg.Appender, Timeout: cfg.TxTimeout})
		if err != nil {
			return trustport.RecorderConfig{}, nil, err
		}
		custody = &custodyWiring{Facts: in.Custody, Alerts: alerts}
	}
	gate, err := modeGateWith(in.Pack, in.Clock, custody)
	if err != nil { // TRU-21: no Recorder is built without the mode gate
		return trustport.RecorderConfig{}, nil, err
	}
	cfg.Modes = gate
	if cfg.HandoffModes, err = handoffGateOf(gate, in.TenantPacks, in.Clock, custody); err != nil { // EXE-18: an ESCALATE names the mode in force, by the same rules
		return trustport.RecorderConfig{}, nil, err
	}
	cfg.Holds = modegate.HoldRecorder{Appender: cfg.Appender} // A2121: a stored GOVERNED held at ASSISTED is on the Record before the decision
	if !isNilValue(in.RecordReads) {
		cfg.Freezes = trustport.NewFreezeRow(trustport.FreezeRowConfig{Begin: in.Begin, Reads: recordReadsOf(in.RecordReads), Appender: cfg.Appender})
	}
	return cfg, nil, nil
}

// trustRecordIdentity is the Record identity of Trust (the emitter of the decision records): the database checks each record's signature under an ACTIVE key of the written_by
// identity (migrations 0012 and 0019).
const trustRecordIdentity = "core-trust"

// decisionSigningRing reads the core-trust Record signing keys (A548, interim, relayed, not yet committed) through the shared key loader, execution/signing.LoadRing, as the
// orchestrator's and the edge's keys are read. Both settings are required together: an absent one is named and gives no ring; a present one that is invalid is fatal. An error names
// the setting and never the value or the path.
func decisionSigningRing(env Env) (*signing.Ring, []string, error) {
	var missing []string
	dir, overlap := env.Getenv(EnvTrustKeyDir), env.Getenv(EnvTrustKeyMaxActive)
	if dir == "" {
		missing = append(missing, EnvTrustKeyDir)
	}
	if overlap == "" {
		missing = append(missing, EnvTrustKeyMaxActive)
	}
	maxActive := 0
	if overlap != "" {
		n, err := parseKeyOverlap(EnvTrustKeyMaxActive, overlap)
		if err != nil {
			return nil, nil, err
		}
		maxActive = n
	}
	if len(missing) > 0 {
		return nil, missing, nil
	}
	ring, err := signing.LoadRing(trustRecordIdentity, dir, signing.Options{MaxActive: maxActive})
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: %s: the signing keys cannot be loaded (core-trust.ed25519.<n>.key files: regular, mode 0400, owned by this user, no more than %s)", EnvTrustKeyDir, EnvTrustKeyMaxActive)
	}
	return ring, nil, nil
}
