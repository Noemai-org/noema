package rowreader

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/factsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

var (
	// ErrBadRequest is returned for a call with no tenant or no principal, or a decision id that is not a reference (INV-12). The reader is never asked.
	ErrBadRequest = errors.New("rowreader: the request has no tenant, no principal or no decision")
	// ErrRead is returned when a seam or the reader failed in a way that is not one of the typed refusals. The cause is reachable with errors.Is and never printed.
	ErrRead = errors.New("rowreader: a source could not answer")
	// ErrLocale is returned when the locale seam fails or names a locale the pack does not list.
	ErrLocale = errors.New("rowreader: the locale could not be determined")
	// ErrNoVerdict is returned for a decision none of whose own grants has a verdict: there is no outcome to explain.
	ErrNoVerdict = errors.New("rowreader: the decision has no verdict")
)

// Config is the pack's and the deployment's data; nothing here has a default (AGENT-16). Facts is the units, formats, fact kinds, zone and owner-queue names (factsource.Config). Label is the
// source label of the case facts. CaseCapability is the pack's capability whose receipt acknowledges a case. QueueParam names the step_params member that holds the owner queue
// of the case, as the pack's binding gives it; empty means no source for the queue. NoWriteOutcome is the pack's outcome that explains a decision with no write (A727); empty means a
// decision with no verdict is not explained.
type Config struct {
	Facts          factsource.Config
	Label          string
	CaseCapability string
	QueueParam     string
	NoWriteOutcome string
	// Advice maps a sealed classification to the advice codes the explanation facts carry for it (REQ-RES-003: DO_NOT_RESEND for the classes the pack lists). It is pack data and has no
	// default (AGENT-16); a nil map gives no advice. A class not listed gets none.
	Advice map[string][]string
	// Locales is the set of language tags the pack allows an explanation in (A1070). It is pack data with no default: an empty set, a tag that is not a BCP-47 tag or a tag listed twice
	// is refused.
	Locales []string
}

// RowsReader reads the rows of one decision for one tenant; *Reader is the real one.
type RowsReader interface {
	Read(ctx context.Context, tenantID, decisionID string) (Rows, error)
}

// Payments gives the payment facts of the resolved subject, scoped to the caller's tenant. It answers for the configured subject kinds (Config.Facts.Kinds); the composition fills it.
type Payments interface {
	PaymentFacts(ctx context.Context, scope factsource.Scope, ref contracts.CommonV1ResourceRef) ([]contracts.ExplanationFactsV3FactsItem, []contracts.ExplanationFactsV3UnknownsItem, error)
}

// Locales gives the locale of the conversation the explanation answers, from the locales the admitted intent detected (in its order, possibly none); the composition fills it, with
// the pack's own default where none is usable (A1046). This package defaults nothing.
type Locales interface {
	Locale(ctx context.Context, s explanation.Subject, detected []string) (string, error)
}

// Source implements explanation.FactsSource over a RowsReader.
type Source struct {
	cfg      Config
	reader   RowsReader
	payments Payments
	locales  Locales
	clk      clock.Clock
	advice   map[string][]string
	allowed  map[string]bool
}

var _ explanation.FactsSource = (*Source)(nil)

// NewSource refuses a missing seam or clock, an empty label or capability, and a facts configuration that is not complete (factsource.Config.Validate).
func NewSource(cfg Config, reader RowsReader, payments Payments, locales Locales, clk clock.Clock) (*Source, error) {
	if cfg.NoWriteOutcome != "" && !outcomeRe.MatchString(cfg.NoWriteOutcome) {
		return nil, ErrConfig
	}
	if reader == nil || payments == nil || locales == nil || clk == nil || cfg.Label == "" || cfg.CaseCapability == "" || cfg.Facts.Validate() != nil {
		return nil, ErrConfig
	}
	advice, err := adviceOf(cfg.Advice)
	if err != nil {
		return nil, err
	}
	allowed, err := localesOf(cfg.Locales)
	if err != nil {
		return nil, err
	}
	return &Source{cfg: cfg, reader: reader, payments: payments, locales: locales, clk: clk, advice: advice, allowed: allowed}, nil
}

// localesOf validates the pack's allowed locales and returns a private set.
func localesOf(in []string) (map[string]bool, error) {
	if len(in) == 0 {
		return nil, ErrConfig
	}
	out := make(map[string]bool, len(in))
	for _, tag := range in {
		if len(tag) > maxLocale || !localeRe.MatchString(tag) || out[tag] {
			return nil, ErrConfig
		}
		out[tag] = true
	}
	return out, nil
}

const maxLocale = 35 // explanation-facts.v3 locale

// adviceOf validates the pack's advice by classification and returns a sorted private copy: a key is a classification, a code is an upper-case code, a class has at least one code and a
// code is listed once (explanation-facts.v3: advice items are unique codes).
func adviceOf(in map[string][]string) (map[string][]string, error) {
	out := make(map[string][]string, len(in))
	for class, codes := range in {
		if !classificationRe.MatchString(class) || len(codes) == 0 {
			return nil, ErrConfig
		}
		sorted := append([]string(nil), codes...)
		sort.Strings(sorted)
		for i, c := range sorted {
			if !classificationRe.MatchString(c) || (i > 0 && sorted[i-1] == c) {
				return nil, ErrConfig
			}
		}
		out[class] = sorted
	}
	return out, nil
}

var (
	localeRe         = regexp.MustCompile(`\A[a-z]{2,3}(-[A-Z][a-z]{3})?(-([A-Z]{2}|[0-9]{3}))?(-([a-z0-9]{5,8}|[0-9][a-z0-9]{3}))*\z`) // explanation-facts.v3 locale
	outcomeRe        = regexp.MustCompile(`\A[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+\z`)
	classificationRe = regexp.MustCompile(`\A[A-Z][A-Z0-9_]*\z`)
)

// typed are the refusals of the reader that pass through unchanged.
var typed = []error{ErrNotFound, ErrNoLogin, ErrNoDeadline, ErrStore, ErrNoClassification, ErrMismatch, ErrAmbiguous, ErrConfig}

func passThrough(err error) error {
	for _, t := range typed {
		if errors.Is(err, t) {
			return err
		}
	}
	return wrapped(ErrRead, err)
}

// Facts reads the rows of the decision and builds its facts. Any refusal is an error and no fact: the Explainer then records nothing.
func (s *Source) Facts(ctx context.Context, sub explanation.Subject, decisionID string) (contracts.ExplanationFactsV3, error) {
	if s == nil {
		return contracts.ExplanationFactsV3{}, ErrConfig
	}
	if sub.TenantID == "" || sub.PrincipalID == "" || !decisionRe.MatchString(decisionID) {
		return contracts.ExplanationFactsV3{}, ErrBadRequest
	}
	rows, err := s.reader.Read(ctx, sub.TenantID, decisionID)
	if err != nil {
		return contracts.ExplanationFactsV3{}, passThrough(err)
	}
	if rows.DecisionID != decisionID || rows.CorrelationID == "" {
		return contracts.ExplanationFactsV3{}, ErrMismatch
	}
	if !classificationRe.MatchString(rows.Classification) {
		return contracts.ExplanationFactsV3{}, ErrNoClassification
	}
	outcome, err := s.outcomeOf(rows)
	if err != nil {
		return contracts.ExplanationFactsV3{}, err
	}
	row, err := s.caseRow(rows)
	if err != nil {
		return contracts.ExplanationFactsV3{}, err
	}
	asOf := s.clk.Now()
	facts, unknowns, err := s.payment(ctx, factsource.Scope{TenantID: sub.TenantID, PrincipalID: sub.PrincipalID, CorrelationID: rows.CorrelationID}, rows.SubjectRef)
	if err != nil {
		return contracts.ExplanationFactsV3{}, err
	}
	loc, err := s.locales.Locale(ctx, sub, rows.Detected)
	if err != nil || !s.allowed[loc] {
		return contracts.ExplanationFactsV3{}, wrapped(ErrLocale, err)
	}
	cf, cu := factsource.Case(s.cfg.Facts, row, asOf, s.cfg.Label)
	return contracts.ExplanationFactsV3{
		SchemaVersion: "3.0", CorrelationId: contracts.CommonV1CorrelationId(rows.CorrelationID), Locale: loc,
		Facts: append(facts, cf...), Unknowns: append(unknowns, cu...),
		Actions: []contracts.ExplanationFactsV3ActionsItem{}, Advice: append([]string{}, s.advice[rows.Classification]...), NextSteps: []contracts.ExplanationFactsV3NextStepsItem{},
		OutcomeId: contracts.CommonV1PackId(outcome), Classification: rows.Classification,
	}, nil
}

// outcomeOf is the outcome to explain, chosen the same way every time (A727): the verdict row of the decision's own grants wins when there is one; with none, the Decision Record alone
// explains only a no-write outcome; a write with no verdict is ErrNoVerdict.
func (s *Source) outcomeOf(rows Rows) (string, error) {
	outcome, err := verdictOutcome(rows)
	if !errors.Is(err, ErrNoVerdict) {
		return outcome, err
	}
	return s.noWriteOutcome(rows)
}

// noWriteOutcome is the configured no-write outcome for an ALLOW record that has no grant of its own. Any other record outcome has no outcome to explain here (ErrNoVerdict), a record
// whose outcome is not one of the seven is ErrMismatch, and a decision with a grant of its own is a write, never explained from the record alone.
func (s *Source) noWriteOutcome(rows Rows) (string, error) {
	if s.cfg.NoWriteOutcome == "" {
		return "", ErrNoVerdict
	}
	switch contracts.EnumsV1DecisionOutcome(rows.DecisionOutcome) {
	case contracts.EnumsV1DecisionOutcomeALLOW:
	case contracts.EnumsV1DecisionOutcomeCLARIFY, contracts.EnumsV1DecisionOutcomeCONFIRM, contracts.EnumsV1DecisionOutcomeWAIT, contracts.EnumsV1DecisionOutcomeESCALATE,
		contracts.EnumsV1DecisionOutcomeREJECT, contracts.EnumsV1DecisionOutcomeUNKNOWN:
		return "", ErrNoVerdict
	default:
		return "", ErrMismatch
	}
	for _, e := range rows.Executions {
		if e.OwnGrant {
			return "", ErrNoVerdict
		}
	}
	return s.cfg.NoWriteOutcome, nil
}

// verdictOutcome is the one outcome the verdicts of the decision's own grants name. None is ErrNoVerdict and several are ErrAmbiguous: this source never chooses.
func verdictOutcome(rows Rows) (string, error) {
	outcome := ""
	for _, e := range rows.Executions {
		if !e.OwnGrant || e.Verdict == "" {
			continue
		}
		if !outcomeRe.MatchString(e.OutcomeID) {
			return "", ErrMismatch
		}
		if outcome != "" && outcome != e.OutcomeID {
			return "", ErrAmbiguous
		}
		outcome = e.OutcomeID
	}
	if outcome == "" {
		return "", ErrNoVerdict
	}
	return outcome, nil
}

// caseRow is what the case receipt of the investigation says. No receipt of the case capability is a row that is not known (a status answer has no case); two are ErrAmbiguous. The row is
// KNOWN only for an ACKNOWLEDGED receipt whose current verdict is ACHIEVED (INV-04, INV-07).
func (s *Source) caseRow(rows Rows) (factsource.CaseRow, error) {
	var found *Execution
	for i := range rows.Executions {
		if rows.Executions[i].CapabilityID != s.cfg.CaseCapability {
			continue
		}
		if found != nil {
			return factsource.CaseRow{}, ErrAmbiguous
		}
		found = &rows.Executions[i]
	}
	row := factsource.CaseRow{Status: contracts.EnumsV1FactStatusUNAVAILABLE}
	if found == nil || found.ReceiptID == "" || found.State != "ACKNOWLEDGED" || found.Verdict != string(contracts.EnumsV1VerdictACHIEVED) {
		return row, nil
	}
	row.Status = contracts.EnumsV1FactStatusKNOWN
	if found.ExternalAck != nil {
		row.ExternalAck = *found.ExternalAck
	}
	row.OwnerQueue = s.queue(found)
	return row, nil
}

// queue is the owner queue the receipt's signed step_params name under the configured member: a non-empty string, else none.
func (s *Source) queue(e *Execution) string {
	raw, ok := e.StepParams[s.cfg.QueueParam]
	if !ok || s.cfg.QueueParam == "" {
		return ""
	}
	var q string
	if json.Unmarshal(raw, &q) != nil {
		return ""
	}
	return q
}

// paymentKinds are the kinds this source answers for when the subject is not resolved: the amount, the account and the time (A711 took the recipient's name out of the candidate-sourced kinds).
var paymentKinds = []string{"payment.amount", "account", "payment.time"}

// payment asks the seam for the resolved subject. With none, the kinds are unknowns and the seam is not asked.
func (s *Source) payment(ctx context.Context, scope factsource.Scope, subject string) ([]contracts.ExplanationFactsV3FactsItem, []contracts.ExplanationFactsV3UnknownsItem, error) {
	facts, unknowns := []contracts.ExplanationFactsV3FactsItem{}, []contracts.ExplanationFactsV3UnknownsItem{}
	if subject == "" {
		for _, k := range s.cfg.Facts.Kinds.Subject() {
			unknowns = append(unknowns, contracts.ExplanationFactsV3UnknownsItem{FactId: "unk_" + strings.ReplaceAll(k, ".", "_"), Kind: k, Status: contracts.EnumsV1FactStatusUNAVAILABLE, WhyCode: "SUBJECT_NOT_RESOLVED"})
		}
		return facts, unknowns, nil
	}
	f, u, err := s.payments.PaymentFacts(ctx, scope, contracts.CommonV1ResourceRef(subject))
	if err != nil {
		return nil, nil, wrapped(ErrRead, err)
	}
	return append(facts, f...), append(unknowns, u...), nil
}
