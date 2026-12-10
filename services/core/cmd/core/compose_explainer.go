package main

// The composition of the template explainer (EXP-01; A155, A787; REQ-EXP-002, REQ-AUD-002, REQ-RES-003; AGENT-16, INV-11, INV-14). It plugs together what other tasks built:
// the Explainer, the row reader over the tenants' Trust logins, the payment facts and the Record-backed recorder over the tenants' core-explainer logins. Every setting has no default.
// Nothing here is a stand-in: an input that has no real source yet (the pinned templates, the candidate reader, the locale rule) is a seam, and without it /readyz names it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/factsource"
	"github.com/Noemai-org/noema/services/core/explanation/factsource/rowreader"
	explrecorder "github.com/Noemai-org/noema/services/core/explanation/recorder"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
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
	EnvExplainerCaseCapability = "NOEMA_EXPLAINER_CASE_CAPABILITY"
	EnvExplainerQueueParam     = "NOEMA_EXPLAINER_QUEUE_PARAM"
	EnvExplainerNoWriteOutcome = "NOEMA_EXPLAINER_NO_WRITE_OUTCOME"
)

// explainerIdentity is the explainer's own Record identity (A787): it signs and writes EXPLANATION_RENDERED and EXPLANATION_BLOCKED.
const explainerIdentity = "core-explainer"

// explainerSeams are the parts that no merged code supplies yet. A nil one is a named gap, never a stand-in.
type explainerSeams struct {
	// Templates gives the pack's templates and each locale's forbidden-claim list, from the manifest-verified pack. The manifest pins no template file yet, so nothing reads them verified.
	Templates func(Env) (explanation.Templates, map[string][]string, error)
	// Candidates reads the candidate item of the resolved transaction (the payment facts' source).
	Candidates factsource.CandidateReader
	// Locales gives the locale of the conversation an explanation answers; no rule for it is ruled.
	Locales rowreader.Locales
	// Words gives the fact kinds and the suffix word. No pack.v2 member carries them (factsource/formats.go), so without this seam they are a named gap and nothing is defaulted (AGENT-16).
	Words func(Env) (factsource.Kinds, string, error)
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
	Pack  []byte
	Seams explainerSeams
}

// errNoExplainerLogin is the answer for a tenant that has no explainer login: it borrows no other tenant's.
var errNoExplainerLogin = errors.New("cmd/core: no explainer login for this tenant")

// tenantExplainer routes a call to that tenant's own Explainer, which holds that tenant's recorder (INV-11). The composition reaches a recorder only through an Explainer: nothing here
// calls AppendExplanation, because only the Explainer may, after the validator has passed the text (TestOnlyTheExplainerCallsAppendExplanation).
type tenantExplainer map[string]*explanation.Explainer

func (t tenantExplainer) Explain(ctx context.Context, s explanation.Subject, decisionID string) (explanation.Explanation, error) {
	ex, ok := t[s.TenantID]
	if !ok {
		return explanation.Explanation{}, errNoExplainerLogin
	}
	return ex.Explain(ctx, s, decisionID)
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
	required := []string{EnvExplainerDSNDir, EnvExplainerKeyFile, EnvExplainerKeyMaxActive, EnvExplainerTimeout, EnvExplainerSourceLabel, EnvExplainerZone, EnvExplainerCaseCapability}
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
	advice, hasAdvice := adviceOfPack(in.Pack)
	if !hasAdvice {
		gaps = append(gaps, "explainer: pack advice")
	}
	if _, ok := packFormats(in.Pack); !ok && hasAdvice {
		gaps = append(gaps, "explainer: pack units and locale formats")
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
	if in.Seams.Words == nil {
		gaps = append(gaps, "explainer: fact kinds and suffix word")
	}
	if len(gaps) > 0 {
		return nil, gaps, nil, nil
	}
	templates, forbidden, err := in.Seams.Templates(in.Env)
	if err != nil {
		return nil, nil, nil, errors.New("cmd/core: the explanation templates cannot be loaded")
	}
	fcfg, err := explainerFacts(in, templates, zone)
	if err != nil {
		return nil, nil, nil, err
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
	payments, err := factsource.NewPaymentSource(fcfg, in.Seams.Candidates)
	if err != nil {
		return fail(errors.New("cmd/core: the explainer's payment source is not configured"))
	}
	source, err := rowreader.NewSource(rowreader.Config{Facts: fcfg, Label: get(EnvExplainerSourceLabel), CaseCapability: get(EnvExplainerCaseCapability),
		QueueParam: get(EnvExplainerQueueParam), NoWriteOutcome: get(EnvExplainerNoWriteOutcome), Advice: advice, Locales: templates.Locales()}, reader, payments, in.Seams.Locales, in.Clock)
	if err != nil {
		return fail(fmt.Errorf("cmd/core: the explainer's facts source is not configured; check %s, %s and %s", EnvExplainerSourceLabel, EnvExplainerCaseCapability, EnvExplainerNoWriteOutcome))
	}
	explainers := tenantExplainer{}
	for tenant, pool := range pools {
		ex, err := explanation.NewExplainer(explanation.Config{Templates: templates, Forbidden: forbidden, Facts: source, Timeout: timeout,
			Recorder: &explrecorder.Recorder{Pool: pool, Appender: app, Timeout: timeout}})
		if err != nil {
			return fail(errors.New("cmd/core: the explainer is not fully configured"))
		}
		explainers[tenant] = ex
	}
	return explainers, nil, closer, nil
}

// adviceOfPack is the advice by classification that the verified pack lists (REQ-RES-003). A pack with none gives no explainer: the advice is never dropped silently.
func adviceOfPack(pack []byte) (map[string][]string, bool) {
	var doc struct {
		Advice map[string][]string `json:"explanation_advice"`
	}
	if json.Unmarshal(pack, &doc) != nil || len(doc.Advice) == 0 {
		return nil, false
	}
	return doc.Advice, true
}

// packFormats reads the two pack members the facts take: the units and the locale formats. A pack with either one absent or empty gives none (a named gap, never a default).
type packFormatMembers struct {
	Units         []contracts.PackV2UnitsItem         `json:"units"`
	LocaleFormats []contracts.PackV2LocaleFormatsItem `json:"locale_formats"`
}

func packFormats(pack []byte) (packFormatMembers, bool) {
	var doc packFormatMembers
	if json.Unmarshal(pack, &doc) != nil || len(doc.Units) == 0 || len(doc.LocaleFormats) == 0 {
		return doc, false
	}
	return doc, true
}

// explainerFacts builds the facts configuration from the verified pack: the units and the formats of its default locale are the pack's (pack.v2 `units` and `locale_formats`), and the
// kinds and the suffix word come from the Words seam. A pack or seam that gives an unusable one is an error that names no value.
func explainerFacts(in explainerIn, templates explanation.Templates, zone *time.Location) (factsource.Config, error) {
	bad := errors.New("cmd/core: the pack's units, formats or fact words cannot be used by the explainer")
	p, ok := packFormats(in.Pack)
	if !ok {
		return factsource.Config{}, bad
	}
	locale, ok := firstLocaleOfPack(in.Pack)
	if !ok || !slices.Contains(templates.Locales(), locale) {
		return factsource.Config{}, bad
	}
	units, err := factsource.UnitsFromPack(p.Units)
	if err != nil {
		return factsource.Config{}, bad
	}
	formats, err := factsource.FormatsFromPack(locale, p.LocaleFormats)
	if err != nil {
		return factsource.Config{}, bad
	}
	kinds, suffix, err := in.Seams.Words(in.Env)
	if err != nil {
		return factsource.Config{}, bad
	}
	formats.Suffix = suffix
	cfg := factsource.Config{Units: units, Formats: formats, Kinds: kinds, Zone: zone, OwnerQueues: map[string]string{}}
	if cfg.Validate() != nil {
		return factsource.Config{}, bad
	}
	return cfg, nil
}

// composeExplainer reads what the composition holds for the explainer (the Trust logins, the transaction slot, the verified pack) and builds it. The closer is never nil.
func composeExplainer(ctx context.Context, env Env, clk clock.Clock, ids chain.IDSource, c Components, d composeDeps) (explainerport.Explainer, []string, func(), error) {
	in := explainerIn{Env: env, Clock: clk, IDs: ids, TrustLogins: c.TrustLogins, Seams: d.Explainer}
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
	// The two seams that read the pack and the stand-in source are filled here when nothing gave them (A1046, A1047): a tenant-scoped candidates read, and the locale source over the loaded templates.
	if in.Seams.Candidates == nil && in.Pack != nil && d.Verified != nil {
		verified, err := d.Verified(env)
		if err != nil && !errors.Is(err, errPackNotConfigured) {
			return nil, nil, func() {}, fmt.Errorf("cmd/core: the pack: %w", err)
		}
		if in.Seams.Candidates, err = explainerCandidates(env, clk, verified, in.Pack); err != nil {
			return nil, nil, func() {}, err
		}
	}
	if in.Seams.Locales == nil && in.Seams.Templates != nil && in.Pack != nil {
		if templates, _, err := in.Seams.Templates(env); err == nil { // an unusable template set is named by buildExplainer
			in.Seams.Locales = explainerLocales(templates, in.Pack)
		}
	}
	ex, gaps, closer, err := buildExplainer(ctx, in)
	if closer == nil {
		closer = func() {}
	}
	return ex, gaps, closer, err
}
