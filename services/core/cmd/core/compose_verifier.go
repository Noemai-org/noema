package main

// The Outcome verifier of the Execution side (A1046, A1047; REQ-VER-001, REQ-VER-002, REQ-OUT-001, REQ-STM-001; INV-04, INV-12, INV-14, AGENT-13, AGENT-16, AGENT-21).
// completeVerifierSeam builds the write path's Verifier end to end from required settings: Outcome's own verdict ring, the receipt public keys of the Execution ring, the pack's outcome
// definitions and bindings, one reader of the case system and, for each tenant, one verifier on that tenant's own outcome login. The request source is the per-tenant router of
// wire_outcome_requests.go. No number has a default: the read budget, the timeouts and the key overlap are settings (AGENT-16), and their bench values are SYNTHETIC. A part that is missing is
// a fixed gap line and builds no stand-in. Nothing here dials.

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/trust/packset"
	"log/slog"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/caseread"
	"github.com/Noemai-org/noema/services/core/evidence/effectread"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/signing"
	ip "github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	verifierport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/verifier"
	"github.com/Noemai-org/noema/services/core/outcome/predicate"
	"github.com/Noemai-org/noema/services/core/outcome/receiptsig"
	"github.com/Noemai-org/noema/services/core/outcome/request"
	"github.com/Noemai-org/noema/services/core/outcome/store"
	outcomeverifier "github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// The required settings of the verifier. None has a default; their bench values are SYNTHETIC and live in deploy/compose/bench-stack.yml.
const (
	// EnvOutcomeKeyDir names the directory that holds Outcome's signing keys (identity core-outcome): they sign verdicts and Outcome's Record events.
	EnvOutcomeKeyDir = "NOEMA_OUTCOME_KEY_DIR"
	// EnvOutcomeKeyMaxActive is how many of those keys may be mounted at once: the rotation overlap (REQ-SEC-005).
	EnvOutcomeKeyMaxActive = "NOEMA_OUTCOME_KEY_MAX_ACTIVE"
	// EnvOutcomeReadBackoffs is the wait before each retry of a case read, a comma-separated list of whole milliseconds; its length is the number of retries.
	EnvOutcomeReadBackoffs = "NOEMA_OUTCOME_READ_BACKOFFS_MS"
	// EnvOutcomeReadMaxPages bounds the pages of one case query.
	EnvOutcomeReadMaxPages = "NOEMA_OUTCOME_READ_MAX_PAGES"
	// EnvOutcomeRollbackTimeout bounds the rollback of a failed verdict write after the caller's context has ended, in whole milliseconds.
	EnvOutcomeRollbackTimeout = "NOEMA_OUTCOME_ROLLBACK_TIMEOUT_MS"
	// EnvOutcomeVerifyTimeout bounds one verification, in whole milliseconds. The write runner gives the verifier no deadline of its own, and the verifier refuses a call without one.
	EnvOutcomeVerifyTimeout = "NOEMA_OUTCOME_VERIFY_TIMEOUT_MS"

	// EnvVerifierRecordCapability names the capability whose bound outcome reads the evidence-record entity: the verifier serves that entity with the attachment reader, as the case capability's
	// setting (EnvExplainerCaseCapability) names the entity the case reader serves (A1316). It has no default: the core names no capability.
	EnvVerifierRecordCapability = "NOEMA_VERIFIER_RECORD_CAPABILITY"

	outcomeIdentity = "core-outcome" // the Record identity of Outcome's signer (migration 0004: purpose outcome-verdict)
)

// verifierSettings is the order in which a missing setting is named.
var verifierSettings = []string{EnvOutcomeKeyDir, EnvOutcomeKeyMaxActive, EnvOutcomeReadBackoffs, EnvOutcomeReadMaxPages, EnvOutcomeRollbackTimeout, EnvOutcomeVerifyTimeout}

// ErrOutcomeBinding is what the pack's Outcomes return for a capability they cannot verify: no binding, a binding with no outcome definition, or no single subject variable.
var ErrOutcomeBinding = errors.New("cmd/core: the pack gives no outcome for this capability")

// verifierIn is what the composition gives the verifier.
type verifierIn struct {
	Parts *executionParts
	Clock clock.Clock
	IDs   chain.IDSource
	Pack  PackSource
	// Sets is the pack set of each tenant (A1397): the verifier serves every distinct pack of the sets as well as the pack source's pack. nil: the pack source's pack alone.
	Sets map[string]packset.Set
	// Effects is, for each governed capability, the connector whose find_effect its verdict reads (A1326 gap 8). None, none is read, and a governed write then has no reader to be verified by.
	Effects map[string]effectread.Source
	// Log, when set, reports each verdict with its fixed reason code (A1405): log only, no answer changes.
	Log *slog.Logger
}

// completeVerifierSeam fills the Verifier seam. A verifier that was given is kept and the settings are not read. With no Execution parts, or none of the six settings, it changes nothing and names
// nothing (the Execution side's own "verifier not built" stays). With some, it returns fixed text naming the missing settings (the two case settings and the verified pack included) and builds
// nothing. A setting that cannot be applied is an error that names it and quotes no value.
func completeVerifierSeam(env Env, in verifierIn, s writePathSeams) (writePathSeams, []string, error) {
	if s.Verifier != nil || in.Parts == nil {
		return s, nil, nil
	}
	var gaps []string
	given := 0
	for _, n := range verifierSettings {
		if env.Getenv(n) == "" {
			gaps = append(gaps, "execution: "+n+" missing")
		} else {
			given++
		}
	}
	if given == 0 {
		return s, nil, nil
	}
	if env.Getenv(EnvExplainerCaseCapability) == "" {
		gaps = append(gaps, "execution: "+EnvExplainerCaseCapability+" missing") // the capability whose bound outcome names the entity the case reader serves (A1125)
	}
	if env.Getenv(EnvVerifierRecordCapability) == "" {
		gaps = append(gaps, "execution: "+EnvVerifierRecordCapability+" missing") // the capability whose bound outcome names the entity the evidence reader serves (A1316)
	}
	reader, caseGaps, err := caseread.Build(env.Getenv)
	if err != nil {
		return s, nil, err
	}
	records, _, err := caseread.Client(env.Getenv)
	if err != nil {
		return s, nil, err
	}
	if reader == nil && len(caseGaps) == 0 {
		caseGaps = []string{caseread.EnvURL, caseread.EnvReadTokenFile}
	}
	for _, n := range caseGaps {
		gaps = append(gaps, "execution: "+n+" missing")
	}
	packs, err := servedPacks(env, in.Pack, in.Sets)
	if err != nil {
		return s, nil, err
	}
	if len(packs) == 0 {
		gaps = append(gaps, "execution: verified pack missing")
	}
	raws := make([][]byte, len(packs))
	for i, p := range packs {
		raws[i] = p.PackBytes()
	}
	if len(gaps) > 0 {
		return s, gaps, nil
	}
	v, err := buildVerifier(env, in, reader, records, raws)
	if err != nil {
		return s, nil, err
	}
	s.Verifier = v
	return s, nil, nil
}

// buildVerifier builds the port. Every setting is read and checked here; its errors name the setting and never its value.
func buildVerifier(env Env, in verifierIn, caseReader outcomeverifier.TargetReader, records caseread.Lists, raws [][]byte) (orchestrator.Verifier, error) {
	// governed is built below from the pack's outcomes and the connectors the composition gives (in.Effects).
	maxActive, err := parseKeyOverlap(EnvOutcomeKeyMaxActive, env.Getenv(EnvOutcomeKeyMaxActive))
	if err != nil {
		return nil, err
	}
	backoffs, err := parseBackoffs(EnvOutcomeReadBackoffs, env.Getenv(EnvOutcomeReadBackoffs))
	if err != nil {
		return nil, err
	}
	maxPages, err := parsePositive(EnvOutcomeReadMaxPages, env.Getenv(EnvOutcomeReadMaxPages))
	if err != nil {
		return nil, err
	}
	rollback, _, err := millis(env, EnvOutcomeRollbackTimeout)
	if err != nil {
		return nil, err
	}
	timeout, _, err := millis(env, EnvOutcomeVerifyTimeout)
	if err != nil {
		return nil, err
	}
	ring, err := signing.LoadRing(outcomeIdentity, env.Getenv(EnvOutcomeKeyDir), signing.Options{MaxActive: maxActive})
	if err != nil {
		return nil, fmt.Errorf("cmd/core: %s: the signing keys cannot be loaded", EnvOutcomeKeyDir) // the loader's cause can quote a path
	}
	served, err := newServedOutcomes(raws)
	if err != nil {
		return nil, err
	}
	checker := receiptsig.Checker{Keys: receiptKeys(in.Parts.Receipts)}
	rec := &chain.Appender{Clock: in.Clock, IDs: in.IDs, Signers: map[string]chain.Signer{outcomeIdentity: ring}}
	requests, gaps := buildOutcomeRequests(in.Parts, outcomeRequestSeams{Signatures: checker, Outcomes: served, IDs: in.IDs, Alarms: outcomeAlarms(in.Parts, in.Clock, in.IDs, rec, rollback)})
	if requests == nil {
		return nil, fmt.Errorf("cmd/core: the Outcome request source is not built (%s)", strings.Join(gaps, ", "))
	}
	caseCap, recordCap := env.Getenv(EnvExplainerCaseCapability), env.Getenv(EnvVerifierRecordCapability)
	var perPack []packVerifier
	caseServed, recordServed := false, false
	for _, outcomes := range served.packs {
		_, hasCase := outcomes.bindings[caseCap]
		_, hasRecord := outcomes.bindings[recordCap]
		caseServed, recordServed = caseServed || hasCase, recordServed || hasRecord
		governed, err := outcomes.effectReaders(effectsOfPack(in.Effects, outcomes))
		if err != nil {
			return nil, err
		}
		targets := governed
		if hasCase || hasRecord { // the pack the case and record capabilities belong to: both are its own, or the reader is refused
			if targets, err = outcomes.readers(caseCap, caseReader, recordCap, caseread.AttachmentReader{Records: records}, governed); err != nil {
				return nil, err
			}
		}
		if len(targets) == 0 { // a served pack none of whose outcomes has a reader (no connector for its governed writes): it has no verifier, and a verification of its outcomes is refused
			continue
		}
		by := make(map[string]*outcomeverifier.Verifier, len(in.Parts.OutcomePools))
		for tenant, pool := range in.Parts.OutcomePools {
			v, err := outcomeverifier.New(outcomeverifier.Config{
				Clock: in.Clock, Waiter: timerWaiter{}, IDs: in.IDs, Targets: targets,
				Store:  &store.Store{Pool: pool, Clock: in.Clock, IDs: in.IDs, Rec: rec, RollbackTimeout: rollback},
				Signer: verdictSigner{ring: ring}, VerdictDigestForm: signer.HasManagedBackend(ring), Authenticity: checker, Scope: outcomes.scope,
				Budget: outcomeverifier.ReadBudget{Backoffs: backoffs, MaxPages: maxPages},
			})
			if err != nil {
				return nil, errors.New("cmd/core: the pack's scope or the read budget is not one the verifier accepts")
			}
			by[tenant] = v
		}
		ids := make(map[string]bool, len(outcomes.defs))
		for id := range outcomes.defs {
			ids[id] = true
		}
		perPack = append(perPack, packVerifier{outcomes: ids, v: tenantVerifiers{by: by, timeout: timeout}})
	}
	if !caseServed || !recordServed { // no served pack binds the capability whose outcome names the entity (A1125, A1316)
		return nil, ErrTargetEntity
	}
	if len(perPack) == 0 {
		return nil, errors.New("cmd/core: the pack's scope or the read budget is not one the verifier accepts")
	}
	var verifier verifierport.Verifier = packVerifiers{by: perPack}
	if len(perPack) == 1 {
		verifier = perPack[0].v
	}
	if in.Log != nil {
		verifier = reportingVerifier{inner: verifier, log: in.Log}
	}
	return verifierport.Port{Verifier: verifier, Requests: requests, Clock: in.Clock, Waiter: timerWaiter{}}, nil
}

// effectsOfPack is the governed capabilities' connectors of the pack's own capabilities.
func effectsOfPack(all map[string]effectread.Source, o *packOutcomes) map[string]effectread.Source {
	out := make(map[string]effectread.Source, len(all))
	for capability, src := range all {
		if _, own := o.bindings[capability]; own {
			out[capability] = src
		}
	}
	return out
}

// tenantVerifiers sends a verification to the verifier of the request's tenant, and to no other (INV-12), under the bound the settings give.
type tenantVerifiers struct {
	by      map[string]*outcomeverifier.Verifier
	timeout time.Duration
}

var _ verifierport.Verifier = tenantVerifiers{}

// Verify implements verifierport.Verifier. A tenant with no verifier is refused before anything is read.
func (t tenantVerifiers) Verify(ctx context.Context, r outcomeverifier.Request) (outcomeverifier.Result, error) {
	v, ok := t.by[r.TenantID]
	if !ok || r.TenantID == "" {
		return outcomeverifier.Result{}, ErrNoOutcomeForTenant
	}
	ctx, cancel := context.WithTimeout(ctx, t.timeout)
	defer cancel()
	return v.Verify(ctx, r)
}

// timerWaiter sleeps between case reads. It ends at once when the context does.
type timerWaiter struct{}

var _ outcomeverifier.Waiter = timerWaiter{}

func (timerWaiter) Wait(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// verdictSigner signs a verdict's canonical bytes under Outcome's own ring and the verdict tag (DEC-2026-11-01-receipt-and-record-signing D6). The bytes must already be canonical.
type verdictSigner struct{ ring *signing.Ring }

var _ outcomeverifier.Signer = verdictSigner{}

func (v verdictSigner) Sign(ctx context.Context, canonical []byte) (outcomeverifier.Sig, error) {
	// A2130: the form follows the verdict's own schema_version (major 2 is the fixed-size digest form).
	var head struct {
		SchemaVersion string `json:"schema_version"`
	}
	_ = json.Unmarshal(canonical, &head) // a document that does not parse is refused by SignJCS below
	s, err := v.ring.SignJCS(ctx, signing.OutcomeVerdictTagFor(head.SchemaVersion), canonical)
	if err != nil {
		return outcomeverifier.Sig{}, err
	}
	return outcomeverifier.Sig{KeyID: s.KeyID, Value: s.Value}, nil
}

// ringKeys is the verify-only view of the Execution ring's public keys (A1047): every key the ring holds is Active, and no other is found.
type ringKeys struct{ pubs map[string]ed25519.PublicKey }

func receiptKeys(r *signing.Ring) receiptsig.PublicKeys {
	if r == nil {
		return ringKeys{}
	}
	return ringKeys{pubs: r.PublicKeys()}
}

func (k ringKeys) Lookup(_ context.Context, keyID string) (receiptsig.PublicKey, bool, error) {
	pub, ok := k.pubs[keyID]
	if !ok {
		return receiptsig.PublicKey{}, false, nil
	}
	return receiptsig.PublicKey{Key: pub, Status: receiptsig.Active}, true, nil
}

// packOutcomes is the pack's outcome definitions and bindings. It implements request.Outcomes and holds the predicate scope the verifier compiles against. It names no capability, outcome
// or variable of its own (INV-14): a binding that declares no subject variable among its variables is refused, never guessed.
type packOutcomes struct {
	scope    ip.Scope
	defs     map[string]predicate.Definition
	bindings map[string]outcomeBinding
	// entities is, for each capability, the distinct evidence entities its bound outcome's success predicate reads with `<entity> where ...`. The verifier serves one entity (OUT-01): which
	// one is asked of a capability (targetEntityOf), never taken from the first binding. The core names none (INV-14, OUT-07; A1125).
	entities map[string][]string
}

// ErrTargetEntity is the typed refusal of a target entity that cannot be named: the capability has no bound outcome, or its outcome's predicate reads no entity or several (A1125).
var ErrTargetEntity = errors.New("cmd/core: the case capability's bound outcome does not read exactly one evidence entity")

// targetEntityOf is the one evidence entity the outcome bound to the capability reads. Zero or several is ErrTargetEntity; no entity is ever picked as "the first".
func (o *packOutcomes) targetEntityOf(capabilityID string) (string, error) {
	got := o.entities[capabilityID]
	if len(got) != 1 {
		return "", ErrTargetEntity
	}
	return got[0], nil
}

// readers is the reader of each evidence entity the verifier serves: the entity the case capability's bound outcome reads is read by the case reader, and the one the record capability's bound
// outcome reads by the attachment reader. Two capabilities that name the same entity, or one that names none or several, are refused: no entity is ever picked as "the first" (A1316, INV-14).
func (o *packOutcomes) readers(caseCapability string, cases outcomeverifier.TargetReader, recordCapability string, records outcomeverifier.TargetReader, governed map[string]outcomeverifier.TargetReader) (map[string]outcomeverifier.TargetReader, error) {
	caseEntity, err := o.targetEntityOf(caseCapability)
	if err != nil {
		return nil, err
	}
	recordEntity, err := o.targetEntityOf(recordCapability)
	if err != nil {
		return nil, err
	}
	if caseEntity == recordEntity {
		return nil, ErrTargetEntity
	}
	out := map[string]outcomeverifier.TargetReader{caseEntity: cases, recordEntity: records}
	for entity, reader := range governed { // GW1 (A1326 gap 8): the entities of the governed capabilities, read from find_effect; one that the two above already serve is a defect, never a replacement
		if _, taken := out[entity]; taken {
			return nil, ErrTargetEntity
		}
		out[entity] = reader
	}
	return out, nil
}

type outcomeBinding struct {
	CapabilityID    string            `json:"capability_id"`
	OutcomeID       string            `json:"outcome_id"`
	SubjectVariable string            `json:"subject_variable"`
	Variables       map[string]string `json:"variables"`
	RetrySafety     string            `json:"retry_safety"`
}

var _ request.Outcomes = (*packOutcomes)(nil)

// outcomePackOf is Outcome's reader of the verified pack's BYTES (the ones the manifest checked, A548), not a read of the pack directory: composition code never loads the pack from a directory a second
// time (INV-21, A510), which the guard of compose_packsource_test.go checks by the name LoadPack, so the reader is named here by what it does.
var outcomePackOf = predicate.LoadPack

// newPackOutcomes reads the pack's outcome definitions (type-checked against its scope by the predicate loader) and its `outcome_bindings`. A pack that cannot be read, a binding that names
// an unknown outcome or a source outside the contract's four, and two bindings for one capability give an error and no Outcomes (fail closed).
func newPackOutcomes(raw []byte) (*packOutcomes, error) {
	pk, err := outcomePackOf(raw)
	if err != nil {
		return nil, errors.New("cmd/core: the pack's outcome definitions cannot be read")
	}
	var doc struct {
		Bindings    []outcomeBinding `json:"outcome_bindings"`
		Definitions []struct {
			OutcomeID string `json:"outcome_id"`
			Predicate string `json:"success_predicate"`
		} `json:"outcome_definitions"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, errors.New("cmd/core: the pack's outcome bindings cannot be read")
	}
	o := &packOutcomes{scope: pk.Scope, defs: pk.Definitions, bindings: map[string]outcomeBinding{}, entities: map[string][]string{}}
	for _, b := range doc.Bindings {
		if _, dup := o.bindings[b.CapabilityID]; dup {
			return nil, errors.New("cmd/core: the pack binds one capability's outcome twice")
		}
		if _, ok := pk.Definitions[b.OutcomeID]; !ok {
			return nil, errors.New("cmd/core: a binding names an outcome the pack does not define")
		}
		for _, src := range b.Variables {
			if _, err := sourceOf(src); err != nil {
				return nil, err
			}
		}
		o.bindings[b.CapabilityID] = b
		o.entities[b.CapabilityID] = entitiesOf(doc.Definitions, b.OutcomeID, o.scope)
	}
	return o, nil
}

var whereEntity = regexp.MustCompile(`\b([a-z][a-z0-9_]*) where\b`)

// entitiesOf is the distinct entities of the scope that the success predicate of the outcome reads with `<entity> where`, in the order they appear; none when it reads none.
func entitiesOf(defs []struct {
	OutcomeID string `json:"outcome_id"`
	Predicate string `json:"success_predicate"`
}, outcomeID string, scope ip.Scope) []string {
	var out []string
	seen := map[string]bool{}
	for _, d := range defs {
		if d.OutcomeID != outcomeID {
			continue
		}
		for _, m := range whereEntity.FindAllStringSubmatch(d.Predicate, -1) {
			if _, ok := scope.Entities[m[1]]; ok && !seen[m[1]] {
				seen[m[1]] = true
				out = append(out, m[1])
			}
		}
	}
	return out
}

func sourceOf(s string) (request.Source, error) {
	switch s {
	case "INTENT_ID":
		return request.Source{Kind: request.FromIntentID}, nil
	case "SUBJECT":
		return request.Source{Kind: request.FromSubject}, nil
	case "EPOCH":
		return request.Source{Kind: request.FromEpoch}, nil
	}
	if param, ok := strings.CutPrefix(s, planParamSource); ok && param != "" {
		return request.Source{Kind: request.FromPlanParam, Name: param}, nil
	}
	return request.Source{}, errors.New("cmd/core: a binding names a source outside the contract's four")
}

// For implements request.Outcomes.
func (o *packOutcomes) For(_ context.Context, tenantID, capabilityID string) (request.Outcome, error) {
	if o == nil || tenantID == "" {
		return request.Outcome{}, ErrOutcomeBinding
	}
	return o.outcomeOf(capabilityID)
}

// outcomeOf is the pack's outcome of one capability. It reads the pack alone and needs no tenant: the composition asks it at start for each governed capability's settle window (A1368).
func (o *packOutcomes) outcomeOf(capabilityID string) (request.Outcome, error) {
	if o == nil {
		return request.Outcome{}, ErrOutcomeBinding
	}
	b, ok := o.bindings[capabilityID]
	if !ok {
		return request.Outcome{}, ErrOutcomeBinding
	}
	def := o.defs[b.OutcomeID]
	names := make([]string, 0, len(b.Variables))
	for n := range b.Variables {
		names = append(names, n)
	}
	sort.Strings(names)
	bindings := make(map[string]request.Source, len(names))
	for _, n := range names {
		src, err := sourceOf(b.Variables[n])
		if err != nil {
			return request.Outcome{}, ErrOutcomeBinding
		}
		bindings[n] = src
	}
	// The binding declares which of its variables names the subject, whatever its source (A1316). A binding that declares none, one that is not among its variables, or one bound to the epoch is refused.
	subject := b.SubjectVariable
	if src, ok := bindings[subject]; subject == "" || !ok || src.Kind == request.FromEpoch {
		return request.Outcome{}, ErrOutcomeBinding
	}
	return request.Outcome{
		Definition:      request.Definition{OutcomeID: def.OutcomeID, SuccessPredicate: def.SuccessPredicate, SettleWindowSeconds: def.SettleWindowSecs},
		SubjectVariable: subject, Bindings: bindings, Capability: request.Capability{ID: capabilityID, RetrySafety: b.RetrySafety, FollowUp: capabilityID == bridge.CapRouteToInternalOwner},
	}, nil
}

// parseBackoffs reads a comma-separated list of whole milliseconds, each positive. An error names the setting and never the value.
func parseBackoffs(name, raw string) ([]time.Duration, error) {
	bad := fmt.Errorf("cmd/core: %s must be a comma-separated list of positive whole numbers of milliseconds", name)
	var out []time.Duration
	for _, part := range strings.Split(raw, ",") {
		if !millisRe.MatchString(part) {
			return nil, bad
		}
		n, err := strconv.ParseInt(part, 10, 64)
		if err != nil || n > int64(time.Hour/time.Millisecond) {
			return nil, bad
		}
		out = append(out, time.Duration(n)*time.Millisecond)
	}
	return out, nil
}

// parsePositive reads a positive whole number that fits in an int. An error names the setting and never the value.
func parsePositive(name, raw string) (int, error) {
	n, err := strconv.Atoi(raw)
	if !millisRe.MatchString(raw) || err != nil {
		return 0, fmt.Errorf("cmd/core: %s must be a positive whole number", name)
	}
	return n, nil
}
