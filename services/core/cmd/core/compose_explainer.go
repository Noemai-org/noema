package main

// The composition of the template explainer (EXP-01; A155, A787; REQ-EXP-002, REQ-AUD-002, REQ-RES-003; AGENT-16, INV-11, INV-14). It plugs together what other tasks built:
// the Explainer, the row reader over the tenants' Trust logins, the movement facts and the Record-backed recorder over the tenants' core-explainer logins. Every setting has no default.
// Nothing here is a stand-in: an input that has no real source yet (the pinned templates, the candidate reader, the locale rule) is a seam, and without it /readyz names it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields"
	"github.com/Noemai-org/noema/services/core/trust/packset"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/answer"
	"github.com/Noemai-org/noema/services/core/explanation/factsource"
	"github.com/Noemai-org/noema/services/core/explanation/factsource/rowreader"
	explrecorder "github.com/Noemai-org/noema/services/core/explanation/recorder"
	explainerport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/explainer"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// The explainer's settings. The first three are the login and key of A787 (the bench Compose file already gives them); the others are this composition's, and have no default in code.
const (
	EnvExplainerDSNDir         = "NOEMA_EXPLAINER_DSN_DIR"
	EnvExplainerKeyFile        = "NOEMA_EXPLAINER_KEY_FILE"
	EnvExplainerKeyMaxActive   = "NOEMA_EXPLAINER_KEY_MAX_ACTIVE"
	EnvExplainerTimeout        = "NOEMA_EXPLAINER_TIMEOUT_MS"
	EnvExplainerSourceLabel    = "NOEMA_EXPLAINER_SOURCE_LABEL"
	EnvExplainerZone           = "NOEMA_EXPLAINER_ZONE"
	EnvExplainerQueueParam     = "NOEMA_EXPLAINER_QUEUE_PARAM"
	EnvExplainerNoWriteOutcome = "NOEMA_EXPLAINER_NO_WRITE_OUTCOME"
)

// explainerIdentity is the explainer's own Record identity (A787): it signs and writes EXPLANATION_RENDERED and EXPLANATION_BLOCKED.
const explainerIdentity = "core-explainer"

// explainerSeams are the parts that no merged code supplies yet. A nil one is a named gap, never a stand-in.
type explainerSeams struct {
	// Templates gives the pack's templates and each locale's forbidden-claim list, from the manifest-verified pack. The manifest pins no template file yet, so nothing reads them verified.
	Templates func(Env) (explanation.Templates, map[string][]string, error)
	// TemplatesOfSets gives the templates of every pack of the tenants' sets, merged by locale, from the loader's verified members (A1538). It is used when the tenants have pack sets and replaces Templates.
	TemplatesOfSets func(map[string]packset.Set) (explanation.Templates, map[string][]string, error)
	// Candidates reads the candidate item of the resolved transaction (the movement facts' source).
	Candidates factsource.CandidateReader
	// Facts builds the facts source's Config (kinds, units, locale formats, zone, owner queues) from the verified pack bytes. No pack member holds the fact kinds yet (status/EXP-07.md), so
	// nothing supplies it and the explainer is a named gap until a pack and a ruling do.
	Facts func(env Env, pack []byte, locale string, zone *time.Location) (factsource.Config, error)
	// Locales gives the locale of the conversation an explanation answers; no rule for it is ruled.
	Locales rowreader.Locales
}

// explainerIn is what buildExplainer needs from the rest of the composition.
type explainerIn struct {
	Env         Env
	Clock       clock.Clock
	IDs         chain.IDSource
	TrustLogins map[string]*pgxpool.Pool
	// SubjectSlot is the pack's intent slot that holds the transaction (A1000), the one the Evidence adapter reads.
	SubjectSlot string
	// Pack is the verified pack document: the advice the facts carry is its data (REQ-RES-003).
	Pack []byte
	// PackSets is the pack set of each tenant (A1174): its bound locale is the one the explanation is told in.
	PackSets map[string]packset.Set
	Seams    explainerSeams
}

// errNoExplainerLogin is the answer for a tenant that has no explainer login: it borrows no other tenant's.
var errNoExplainerLogin = errors.New("cmd/core: no explainer login for this tenant")

// tenantExplainer routes a call to that tenant's own Explainer, which holds that tenant's recorder (INV-11). The composition reaches a recorder only through an Explainer: nothing here
// calls AppendExplanation, because only the Explainer may, after the validator has passed the text (TestOnlyTheExplainerCallsAppendExplanation).
type tenantExplainer map[string]*explanation.Explainer

// ExplainsReject routes the question to that tenant's own Explainer (A1650).
func (t tenantExplainer) ExplainsReject(ctx context.Context, s explanation.Subject, decisionID string) (bool, error) {
	ex, ok := t[s.TenantID]
	if !ok {
		return false, errNoExplainerLogin
	}
	return ex.ExplainsReject(ctx, s, decisionID)
}

func (t tenantExplainer) Explain(ctx context.Context, s explanation.Subject, decisionID string) (explanation.Explanation, error) {
	ex, ok := t[s.TenantID]
	if !ok {
		return explanation.Explanation{}, errNoExplainerLogin
	}
	out, err := ex.Explain(ctx, s, decisionID)
	logBlocked(out)
	logNoAnswer(out)
	logKeptClaim(out)
	logNotNamed(out)
	return out, err
}

// logBlocked leaves the rule codes of a blocked explanation in the log: fixed upper-case words (the Record's own `rules`), never the text (A1310, AGENT-13).
func logBlocked(ex explanation.Explanation) {
	if ex.Blocked {
		slog.Info("explanation blocked", "rules", strings.Join(ex.Rules, ","))
	}
}

// logNoAnswer leaves the fixed code of an explanation that was recorded without its structured answer: the event stream then has no answer to serve (A1957).
func logNoAnswer(ex explanation.Explanation) {
	if ex.NoAnswer != "" {
		slog.Warn("explanation recorded without a structured answer", "reason", ex.NoAnswer)
	}
}

func gapOf(name string) string { return "explainer: " + name + " missing" }

// buildExplainer builds the explainer when every input is there. With none of its settings it returns nothing and no gap (/readyz names "explainer" only). With some it returns the lines
// that name what is missing, in a fixed order, and opens nothing. A setting that is present and invalid is an error that names it and never the value (A469). Nothing is dialled here.
func buildExplainer(ctx context.Context, in explainerIn) (explainerport.Explainer, []string, func(), error) {
	get := func(name string) string {
		if in.Env.Getenv == nil {
			return ""
		}
		return in.Env.Getenv(name)
	}
	required := []string{EnvExplainerDSNDir, EnvExplainerKeyFile, EnvExplainerKeyMaxActive, EnvExplainerTimeout, EnvExplainerSourceLabel, EnvExplainerZone}
	asked := get(EnvExplainerQueueParam) != "" || get(EnvExplainerNoWriteOutcome) != ""
	for _, n := range required {
		asked = asked || get(n) != ""
	}
	if !asked {
		return nil, nil, nil, nil
	}
	var timeout time.Duration
	var overlap int
	var zone *time.Location
	var err error
	if get(EnvExplainerTimeout) != "" {
		if timeout, err = recorderSettingMS(in.Env, EnvExplainerTimeout); err != nil {
			return nil, nil, nil, err
		}
	}
	if get(EnvExplainerKeyMaxActive) != "" {
		if overlap, err = parseKeyOverlap(EnvExplainerKeyMaxActive, get(EnvExplainerKeyMaxActive)); err != nil {
			return nil, nil, nil, err
		}
	}
	if get(EnvExplainerZone) != "" {
		if zone, err = time.LoadLocation(get(EnvExplainerZone)); err != nil {
			return nil, nil, nil, fmt.Errorf("cmd/core: %s is not a time zone name", EnvExplainerZone)
		}
	}
	var gaps []string
	for _, n := range required {
		if get(n) == "" {
			gaps = append(gaps, gapOf(n))
		}
	}
	if in.SubjectSlot == "" {
		gaps = append(gaps, gapOf(EnvEvidenceTransactionSlot))
	}
	if len(in.TrustLogins) == 0 {
		gaps = append(gaps, "explainer: Trust logins ("+EnvTrustDSNDir+")")
	}
	advice, err := adviceOfPack(in.Pack)
	if err != nil {
		return nil, nil, nil, err
	}
	if len(advice) == 0 {
		gaps = append(gaps, "explainer: pack advice")
	}
	if in.Seams.Templates == nil {
		gaps = append(gaps, "explainer: pinned templates")
	}
	if in.Seams.Candidates == nil {
		gaps = append(gaps, "explainer: candidate reader")
	}
	if in.Seams.Locales == nil {
		gaps = append(gaps, "explainer: locale source")
	}
	if in.Seams.Facts == nil {
		gaps = append(gaps, "explainer: the pack's fact source")
	}
	locale, localeGap := commonBoundLocale(in.TrustLogins, in.PackSets)
	if localeGap != "" {
		gaps = append(gaps, localeGap)
	}
	if len(gaps) > 0 {
		return nil, gaps, nil, nil
	}
	fcfg, err := in.Seams.Facts(in.Env, in.Pack, locale, zone) // the pack's fact kinds, units and locale formats (EXP-07): data the pack gives, never a literal here
	if gap, ok := factsGapOf(err); ok {
		return nil, []string{gap}, nil, nil
	}
	if err != nil {
		return nil, nil, nil, errors.New("cmd/core: the pack's fact kinds, units or locale formats cannot be used")
	}
	templatesOf := in.Seams.Templates
	if in.Seams.TemplatesOfSets != nil && len(in.PackSets) > 0 {
		templatesOf = func(Env) (explanation.Templates, map[string][]string, error) {
			return in.Seams.TemplatesOfSets(in.PackSets)
		}
	}
	templates, forbidden, err := templatesOf(in.Env)
	if err != nil {
		return nil, nil, nil, errors.New("cmd/core: the explanation templates cannot be loaded")
	}
	ring, err := signing.LoadRing(explainerIdentity, filepath.Dir(get(EnvExplainerKeyFile)), signing.Options{MaxActive: overlap})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("cmd/core: %s: the signing keys cannot be loaded", EnvExplainerKeyFile)
	}
	pools, closer, err := loginPools(ctx, in.Env, EnvExplainerDSNDir)
	if err != nil {
		return nil, nil, nil, err
	}
	app := &chain.Appender{Clock: in.Clock, IDs: in.IDs, Signers: map[string]chain.Signer{explainerIdentity: ring}}
	fail := func(err error) (explainerport.Explainer, []string, func(), error) {
		closer()
		return nil, nil, nil, err
	}
	reader, err := rowreader.NewReader(rowreader.PoolsOf(in.TrustLogins), timeout, in.SubjectSlot)
	if err != nil {
		return fail(errors.New("cmd/core: the explainer's row reader is not configured"))
	}
	fields, err := candidatefields.Parse(in.Pack) // the pack says which field of a candidate is the time (A1108): nothing is guessed
	if err != nil {
		return fail(errors.New("cmd/core: the pack's candidate fields cannot be read"))
	}
	movements, err := factsource.NewMovementSource(fcfg, fields, in.Seams.Candidates)
	if err != nil {
		return fail(errors.New("cmd/core: the explainer's movement source is not configured"))
	}
	opens, err := archetypesOf(in.Pack) // the capability whose receipt acknowledges an opened target is the pack's (A1949)
	if err != nil {
		return fail(err)
	}
	sourceCfg := rowreader.Config{Facts: fcfg, Label: get(EnvExplainerSourceLabel), CaseCapability: opens[opensTarget], OpensNoTarget: opens[opensTarget] == "",
		QueueParam: get(EnvExplainerQueueParam), NoWriteOutcome: get(EnvExplainerNoWriteOutcome), Advice: advice, Locales: templates.Locales(), ExplainsByVerdict: templates.ExplainedByVerdict(), ExplainsRejects: templates.ExplainableRejects(get(EnvExplainerNoWriteOutcome))}
	if sourceCfg.Declines, err = declinesOf(templates, in.Pack, in.PackSets); err != nil {
		return fail(err)
	}
	if sourceCfg.NoWriteOutcome != "" { // without the outcome no state has a text (A1974)
		sourceCfg.ExplainsHandoffs = unclearStates()
	}
	primaryID, primaryOutcomes := packIdentity(in.Pack)
	others, err := extraSources(in.PackSets, primaryID, locale, zone, sourceCfg, reader, in.Seams.Locales, in.Clock)
	if err != nil {
		return fail(err)
	}
	if len(others) > 0 && len(primaryOutcomes) > 0 {
		sourceCfg.Outcomes = primaryOutcomes // the configured pack answers its own outcomes only; each other pack's source answers its own (A1649)
	}
	primary, err := rowreader.NewSource(sourceCfg, reader, movements, in.Seams.Locales, in.Clock)
	var source explanation.FactsSource = primary
	if len(others) > 0 {
		source = append(routedFacts{primary}, others...)
	}
	if err != nil {
		return fail(fmt.Errorf("cmd/core: the explainer's facts source is not configured; check %s and %s", EnvExplainerSourceLabel, EnvExplainerNoWriteOutcome))
	}
	explainers := tenantExplainer{}
	for tenant, pool := range pools {
		ex, err := explanation.NewExplainer(explanation.Config{Templates: templates, Forbidden: forbidden, Facts: source, Timeout: timeout, Answers: answer.Builder{},
			Recorder: &explrecorder.Recorder{Pool: pool, Appender: app, Timeout: timeout}})
		if err != nil {
			return fail(errors.New("cmd/core: the explainer is not fully configured"))
		}
		explainers[tenant] = ex
	}
	return explainers, nil, closer, nil
}

// adviceOfPack is the advice by classification that the verified pack lists (REQ-RES-003). A pack with none gives no explainer: the advice is never dropped silently.
// A list that cannot be read is an error: an answer must not go out without the advice because a file is wrong.
func adviceOfPack(pack []byte) (map[string][]string, error) {
	var doc struct {
		Advice map[string][]string `json:"explanation_advice"`
	}
	if len(pack) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(pack, &doc); err != nil {
		return nil, errors.New("cmd/core: the pack's explanation advice cannot be read")
	}
	return doc.Advice, nil
}

// composeExplainer reads what the composition holds for the explainer (the Trust logins, the transaction slot, the verified pack) and builds it. The closer is never nil.
func composeExplainer(ctx context.Context, env Env, clk clock.Clock, ids chain.IDSource, c Components, d composeDeps) (explainerport.Explainer, []string, func(), error) {
	in := explainerIn{Env: env, Clock: clk, IDs: ids, TrustLogins: c.TrustLogins, PackSets: c.PackSets, Seams: d.Explainer}
	if c.EvidenceSettings != nil {
		in.SubjectSlot = c.EvidenceSettings.TransactionSlot
	}
	if d.Pack != nil {
		pack, err := d.Pack(env)
		if err != nil && !errors.Is(err, errPackNotConfigured) {
			return nil, nil, func() {}, fmt.Errorf("cmd/core: the pack: %w", err)
		}
		if pack != nil {
			in.Pack = pack.PackBytes()
		}
	}
	if in.Seams.Candidates == nil && d.Verified != nil { // the principal-scoped candidates read, over the same stand-in source and pack data as Candidates (A1175)
		verified, err := d.Verified(env)
		if err != nil && !errors.Is(err, errPackNotConfigured) {
			return nil, nil, func() {}, fmt.Errorf("cmd/core: the pack: %w", err)
		}
		if err == nil && len(in.Pack) > 0 {
			r, err := explainerCandidates(env, clk, verified, in.Pack)
			if err != nil {
				return nil, nil, func() {}, err
			}
			if r != nil {
				in.Seams.Candidates = r
			}
		}
	}
	if in.Seams.Locales == nil { // the tenant's bound locale, from the pack set the bindings fixed (A1174, A1195); a tenant with none is refused at the call
		in.Seams.Locales = newTenantLocales(in.PackSets)
	}
	ex, gaps, closer, err := buildExplainer(ctx, in)
	if closer == nil {
		closer = func() {}
	}
	return ex, gaps, closer, err
}

// commonBoundLocale is the one locale the facts source is built for: the bound locale of every tenant that has an explainer login (A1195). One facts source serves them all, so tenants bound
// with different locales are a named gap, and a tenant with no bound locale is one too. There is no default.
func commonBoundLocale(logins map[string]*pgxpool.Pool, sets map[string]packset.Set) (string, string) {
	locale := ""
	for tenant := range logins {
		l := sets[tenant].Locale()
		switch {
		case l == "":
			return "", "explainer: a tenant's bound locale"
		case locale != "" && l != locale:
			return "", "explainer: one bound locale for all tenants"
		}
		locale = l
	}
	return locale, ""
}

// packIdentity is the pack id and the outcome ids of a pack document: the outcomes the configured pack's source answers for.
func packIdentity(pack []byte) (string, map[string]bool) {
	var doc struct {
		PackID   string `json:"pack_id"`
		Outcomes []struct {
			ID string `json:"outcome_id"`
		} `json:"outcome_definitions"`
	}
	if json.Unmarshal(pack, &doc) != nil {
		return "", nil
	}
	out := map[string]bool{}
	for _, o := range doc.Outcomes {
		out[o.ID] = true
	}
	return doc.PackID, out
}
