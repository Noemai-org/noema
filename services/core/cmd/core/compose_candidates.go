package main

// compose_candidates.go builds trust.Candidates and trust.Ownership over ONE principal-scoped read port (A935: the stand-in for G1; REQ-CTX-006, REQ-AMB-003, REQ-AMB-004; INV-11, INV-12,
// INV-14; AGENT-16). The source serves one tenant, so both adapters answer for that tenant and refuse every other. An absent part is named by the setting that would supply it; a given
// one that cannot be applied stops the process and repeats no value.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/candidates_api"
	"github.com/Noemai-org/noema/services/core/evidence/partymatch"
	"github.com/Noemai-org/noema/services/core/evidence/standinsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/labeller"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/ranker"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
)

// EnvCurrenciesFile is the path of the currency table (contracts/currencies.json): the candidate labels show minor units over its exponents, and no code holds one (DEC-2026-10-16 M1).
const EnvCurrenciesFile = "NOEMA_CURRENCIES_FILE"

var errReadTenant = errors.New("cmd/core: the candidate read does not serve this tenant")

// scopedRead is the candidates read of the one tenant its source serves (INV-11).
type scopedRead struct {
	tenant string
	reader interface {
		Read(ctx context.Context, req contracts.CandidatesRequestV2) (contracts.CandidatesResponseV3, error)
	}
	// report, when set, says what each read asked and got, by names, shapes and counts only (A1401, A1443, AGENT-13): the resource kind, each filter as name:shape (filterShape), how many candidates came back and the class of an error.
	report func(kind string, filters []string, candidates int, err error)
}

func (r scopedRead) Read(ctx context.Context, req contracts.CandidatesRequestV2) (contracts.CandidatesResponseV3, error) {
	if string(req.TenantId) != r.tenant {
		return contracts.CandidatesResponseV3{}, errReadTenant
	}
	out, err := r.reader.Read(ctx, req)
	if r.report != nil {
		names := make([]string, 0, len(req.Filters))
		for name, f := range req.Filters {
			names = append(names, name+":"+filterShape(f))
		}
		slices.Sort(names)
		r.report(req.ResourceKind, names, len(out.Candidates), err)
	}
	return out, err
}

// readsByTenant is one scoped read per served tenant (A1402): a request goes to the read of the tenant it names and to no other, and a tenant with no read is refused before any call (INV-11). With one
// tenant it is that tenant's read and nothing else.
type readsByTenant map[string]scopedRead

func (r readsByTenant) Read(ctx context.Context, req contracts.CandidatesRequestV2) (contracts.CandidatesResponseV3, error) {
	own, ok := r[string(req.TenantId)]
	if !ok {
		return contracts.CandidatesResponseV3{}, errReadTenant
	}
	return own.Read(ctx, req)
}

// candidatesByTenant is one Candidates per served tenant (A320); a tenant that has none is refused.
type candidatesByTenant map[string]trustport.Candidates

var _ intake.Candidates = candidatesByTenant(nil)

func (c candidatesByTenant) ScopedCandidates(ctx context.Context, tenantID, principalID string, a intake.AdmittedIntent) (intake.TargetCandidates, error) {
	inst, ok := c[tenantID]
	if !ok {
		return intake.TargetCandidates{}, errReadTenant
	}
	return inst.ScopedCandidates(ctx, tenantID, principalID, a)
}

var _ intake.ResolvedRanker = candidatesByTenant(nil)

// RankResolved is the same per-tenant dispatch for the check of a resolved reference (A1297): without it the wrapper would hide the instance's method and Trust would never rank a resolved slot.
func (c candidatesByTenant) RankResolved(ctx context.Context, tenantID, principalID string, a intake.AdmittedIntent) (intake.TargetCandidates, error) {
	inst, ok := c[tenantID]
	if !ok {
		return intake.TargetCandidates{}, errReadTenant
	}
	return inst.RankResolved(ctx, tenantID, principalID, a)
}

// standInRead is the read source the deployment names: the stand-in's client and its tenant, or the names of the settings that are missing when some are given.
func standInRead(env Env, clk clock.Clock) (*standinsource.Source, []string, error) {
	return standinsource.Build(env.Getenv, clk.Now)
}

// standInReads is every read source the deployment names (A1402): the one source of the single-tenant settings, or one per tenant of the list; none, with the names of the settings that are missing.
func standInReads(env Env, clk clock.Clock) ([]*standinsource.Source, []string, error) {
	return standinsource.BuildAll(env.Getenv, clk.Now)
}

// candidateSourceID is the id the candidate search names its source by (sourceread.Target.Source): the pack's primary evidence source when the deployment names one (A1000, A1250), and the
// resource kind of the search when it does not. The core holds no source id of its own; the stand-in answers its one search surface whatever the label, and a connector with several answers by it.
// The fallback is a default of PCK-07 B3, recorded as OD-P-352.
func candidateSourceID(env Env, resourceKind string) string {
	if id := env.Getenv(EnvEvidenceSourcePrimary); id != "" {
		return id
	}
	return resourceKind
}

func firstRead(reads []*standinsource.Source) *standinsource.Source {
	if len(reads) == 0 {
		return nil
	}
	return reads[0]
}

func moreReads(reads []*standinsource.Source) []*standinsource.Source {
	if len(reads) < 2 {
		return nil
	}
	return reads[1:]
}

// composedRead is what composeCandidates built, and what each of the two adapters still lacks.
type composedRead struct {
	candidates                       intake.Candidates
	reader                           evidenceReader // the per-tenant candidate read, served to the model's Evidence link (A1244)
	missingRead, missingForCandidate []string
}

// composeCandidates builds the read, hands it to Ownership (in.OwnershipReader, unless the caller gave one) and builds Candidates over it. dbTimeout bounds the read of the stored intent.
func composeCandidates(in *trustWiringIn, dbTimeout time.Duration) (composedRead, error) {
	var out composedRead
	bound, boundGiven, err := givenSetting(in.Env, EnvReadTimeoutMS, recorderSettingMS)
	if err != nil {
		return out, err
	}
	switch {
	case len(in.ReadMissing) > 0:
		out.missingRead = slices.Clone(in.ReadMissing)
	case in.Read == nil || in.Read.Client == nil:
		out.missingRead = []string{standinsource.EnvURL}
	case slices.ContainsFunc(append([]*standinsource.Source{in.Read}, in.MoreReads...), func(src *standinsource.Source) bool {
		return src == nil || src.Client == nil || !slices.Contains(in.Tenants, src.TenantID)
	}):
		out.missingRead = []string{standinsource.EnvTenantID}
	}
	if !boundGiven {
		out.missingRead = append(out.missingRead, EnvReadTimeoutMS)
	}
	if in.Pack == nil || len(in.Verified.RecipientMatcher) == 0 {
		out.missingRead = append(out.missingRead, EnvPackManifest)
	}
	if len(out.missingRead) > 0 {
		out.missingForCandidate = slices.Clone(out.missingRead)
		return out, nil
	}
	data, err := candidateDataFrom(in.Pack.PackBytes())
	if err != nil {
		return out, inputsFail("the pack's candidate data cannot be used", err)
	}
	fields, err := candidatefields.Parse(in.Pack.PackBytes())
	if err != nil {
		return out, inputsFail("the pack's candidate fields cannot be used", err)
	}
	matcher, err := partymatch.Load(in.Verified.RecipientMatcher)
	if err != nil {
		return out, inputsFail("the pack's recipient matcher cannot be used", err)
	}
	reads := readsByTenant{}
	for _, src := range append([]*standinsource.Source{in.Read}, in.MoreReads...) {
		reader, err := candidates_api.New(candidates_api.Config{Source: src.CandidateSearch(), SourceID: candidateSourceID(in.Env, data.resourceKind), Matcher: matcher, ReadTimeout: bound, ResourceKind: data.resourceKind, Fields: fields})
		if err != nil {
			return out, inputsFail("the candidates read cannot be built", err)
		}
		reads[src.TenantID] = scopedRead{tenant: src.TenantID, reader: reader, report: in.ReadReport}
	}
	tenant := in.Read.TenantID
	var read evidenceReader = reads[tenant]
	if len(in.MoreReads) > 0 {
		read = reads
	}
	out.reader = read
	if isNilValue(in.OwnershipReader) {
		in.OwnershipReader = read
	}
	exponents, given, err := givenSetting(in.Env, EnvCurrenciesFile, currencyExponents)
	if err != nil {
		return out, err
	}
	intentsOf := func(t string) trustport.CandidateIntents {
		if in.CandidateIntents != nil {
			return in.CandidateIntents
		}
		if dbTimeout > 0 && in.Pools[t] != nil {
			return &intentstore.Reader{Pool: in.Pools[t], Timeout: dbTimeout}
		}
		return nil
	}
	if !given {
		out.missingForCandidate = append(out.missingForCandidate, EnvCurrenciesFile)
	}
	for _, src := range append([]*standinsource.Source{in.Read}, in.MoreReads...) {
		if intentsOf(src.TenantID) == nil {
			out.missingForCandidate = append(out.missingForCandidate, EnvTrustDSNDir, EnvTrustDBTimeout)
			break
		}
	}
	if len(out.missingForCandidate) > 0 {
		return out, nil
	}
	rank, err := ranker.New(in.Pack.PackBytes())
	if err != nil {
		return out, inputsFail("the pack's ranking data cannot be used", err)
	}
	local, err := labelLocalOf(in.Pack.PackBytes(), in.Clock)
	if err != nil {
		return out, inputsFail("the pack's local formats cannot be used", err)
	}
	label, err := labeller.New(labeller.Config{DisplayTemplate: data.displayTemplate, FallbackTemplate: data.fallbackTemplate, AttributeLabels: data.attributeLabels, Exponents: exponents, Fields: fields, Local: local})
	if err != nil {
		return out, inputsFail("the pack's candidate templates cannot be used", err)
	}
	byTenant := candidatesByTenant{}
	for t, own := range reads {
		adapter, err := trustport.NewCandidates(trustport.CandidatesConfig{TenantID: t, Intents: intentsOf(t), Reader: own, Ranker: rank, Labeller: label, Nodes: data.nodes})
		if err != nil {
			return out, inputsFail("the Candidates adapter cannot be built", err)
		}
		byTenant[t] = adapter
	}
	out.candidates = byTenant
	return out, nil
}

// currencyExponents reads the currency table the setting names.
func currencyExponents(env Env, name string) (map[string]int, error) {
	unusable := fmt.Errorf("cmd/core: %s does not name a usable currency table", name)
	if env.ReadFile == nil {
		return nil, unusable
	}
	raw, err := env.ReadFile(env.Getenv(name))
	if err != nil {
		return nil, unusable
	}
	var table struct {
		Currencies map[string]struct {
			Exponent *int `json:"exponent"`
		} `json:"currencies"`
	}
	if json.Unmarshal(raw, &table) != nil || len(table.Currencies) == 0 {
		return nil, unusable
	}
	out := make(map[string]int, len(table.Currencies))
	for code, c := range table.Currencies {
		if c.Exponent == nil || *c.Exponent < 0 {
			return nil, unusable
		}
		out[code] = *c.Exponent
	}
	return out, nil
}

// filterShape says what a filter is, never what it holds (A1443, AGENT-13): its kind, and for a text the number of words and for a window its width in whole minutes. A filter's kind is a word of the contract (EQUALS, RANGE, TEXT, WINDOW: candidates-request.v2); a filter that cannot be read, or
// has a kind this report does not know, is `none`; a window whose bounds cannot be read is `window` with no width.
func filterShape(f contracts.CandidatesRequestV2Filter) string {
	var head struct {
		Kind string `json:"kind"`
		Text string `json:"text"`
		From string `json:"from"`
		To   string `json:"to"`
	}
	if json.Unmarshal(f, &head) != nil {
		return "none"
	}
	switch head.Kind {
	case "EQUALS":
		return "equals"
	case "RANGE":
		return "range"
	case "TEXT":
		return fmt.Sprintf("text:%d", len(strings.Fields(head.Text)))
	case "WINDOW":
		from, errFrom := time.Parse(time.RFC3339, head.From)
		to, errTo := time.Parse(time.RFC3339, head.To)
		if errFrom != nil || errTo != nil {
			return "window"
		}
		return fmt.Sprintf("window:%dm", int64(to.Sub(from)/time.Minute))
	}
	return "none"
}
