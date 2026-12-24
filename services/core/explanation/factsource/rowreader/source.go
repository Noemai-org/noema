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
	"github.com/Noemai-org/noema/services/core/platform/classname"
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
// source label of the case facts. CaseCapability is the pack's capability whose receipt acknowledges a case, or OpensNoTarget is set for
// a pack that has none (A1949): its case row is then never known. Exactly one of the two is given. QueueParam names the step_params member that holds the owner queue
// of the case, as the pack's binding gives it; empty means no source for the queue. NoWriteOutcome is the pack's outcome that explains a decision with no write (A727); empty means a
// decision with no verdict is not explained.
type Config struct {
	Facts          factsource.Config
	Label          string
	CaseCapability string
	OpensNoTarget  bool
	QueueParam     string
	NoWriteOutcome string
	// Advice maps a sealed classification to the advice codes the explanation facts carry for it (REQ-RES-003: DO_NOT_RESEND for the classes the pack lists). It is pack data and has no
	// default (AGENT-16); a nil map gives no advice. A class not listed gets none.
	Advice map[string][]string
	// Locales is the set of language tags the pack allows an explanation in (A1070). It is pack data with no default: an empty set, a tag that is not a BCP-47 tag or a tag listed twice
	// is refused.
	Locales []string
	// ExplainsByVerdict is the set of outcome ids the pack explains by the Outcome verdict (A1649): its templates are keyed `<outcome>/<VERDICT>`. For such an outcome the facts' classification
	// carries the verdict of the decision's own grants, so the template is the verdict's and never the original's (the sealed classification); a verdict with no template is blocked by the
	// explainer. Pack data with no default; an outcome not listed keeps the sealed classification.
	ExplainsByVerdict map[string]bool
	// ExplainsRejects is the set of reason codes of a Trust REJECT the pack declares explainable (A1650, A1655): the pack keys a template `<NoWriteOutcome>/REJECT_<REASON>` for each. A REJECT
	// whose reason codes are all in the set is explained by that template, with the sealed snapshot's facts; any other REJECT has no explanation (ErrNoVerdict). Pack data with no default; it
	// needs NoWriteOutcome. The refusal of a late ACCEPT is keyed `REJECT_CONFIRMATION_BINDING_MISMATCH_<CLASSIFICATION>` (A1967; see lateConfirmation), never by its shared reason code.
	ExplainsRejects map[string]bool
	// Declines is, for each intent node the pack explains no outcome for, the set of reason codes of a Trust REJECT the pack words (US-10, PUS-03): its templates are keyed
	// `<node>/REJECT_<REASON>`. Such a decision was made before any evidence was read, so the text carries no fact. Pack data with no default; a reason not listed is not explained.
	Declines map[string]map[string]bool
	// ExplainsHandoffs is the set of stored state names in which a handoff also tells the person what is known (A1974): the pack's text for NoWriteOutcome and the state. The composition gives Trust's
	// five unclear states; empty: no ESCALATE is explained.
	ExplainsHandoffs map[string]bool
	// Outcomes is the set of outcome ids this source answers for (A1649): the outcomes of the pack whose fact kinds Facts holds. A decision whose outcome is another's is ErrOtherOutcome, and the
	// caller asks the source of that pack. Pack data with no default; empty means this source answers for every outcome.
	Outcomes map[string]bool
}

// ErrOtherOutcome is returned for a decision whose outcome is not one of Config.Outcomes: another pack's source explains it.
var ErrOtherOutcome = errors.New("rowreader: the outcome is another pack's")

// rejectPrefix starts the template variant of an explainable REJECT: `<outcome>/REJECT_<REASON>` (A1650).
const rejectPrefix = "REJECT_"

// notAuthorized is the reason code of the REJECT that refuses a late ACCEPT (A897), which it shares with other refusals. With the confirmation request the REJECT rests on, it is that refusal and no other.
const notAuthorized = "NOT_AUTHORIZED"

// RowsReader reads the rows of one decision for one tenant; *Reader is the real one.
type RowsReader interface {
	Read(ctx context.Context, tenantID, decisionID string) (Rows, error)
}

// Movements gives the movement facts of the resolved subject, scoped to the caller's tenant. It answers for the configured subject kinds (Config.Facts.Kinds); the composition fills it.
type Movements interface {
	MovementFacts(ctx context.Context, tenantID string, ref contracts.CommonV1ResourceRef) ([]contracts.ExplanationFactsV3FactsItem, []contracts.ExplanationFactsV3UnknownsItem, error)
}

// Locales gives the locale of the conversation the explanation answers; the composition fills it. No locale is defaulted.
type Locales interface {
	Locale(ctx context.Context, s explanation.Subject, correlationID string) (string, error)
}

// Source implements explanation.FactsSource over a RowsReader.
type Source struct {
	cfg       Config
	reader    RowsReader
	movements Movements
	locales   Locales
	clk       clock.Clock
	advice    map[string][]string
	allowed   map[string]bool
}

var _ explanation.FactsSource = (*Source)(nil)

// NewSource refuses a missing seam or clock, an empty label or capability, and a facts configuration that is not complete (factsource.Config.Validate).
func NewSource(cfg Config, reader RowsReader, movements Movements, locales Locales, clk clock.Clock) (*Source, error) {
	if cfg.NoWriteOutcome != "" && !outcomeRe.MatchString(cfg.NoWriteOutcome) {
		return nil, ErrConfig
	}
	for outcome := range cfg.Outcomes {
		if !outcomeRe.MatchString(outcome) {
			return nil, ErrConfig
		}
	}
	if (len(cfg.ExplainsRejects) > 0 || len(cfg.ExplainsHandoffs) > 0) && cfg.NoWriteOutcome == "" {
		return nil, ErrConfig
	}
	for state := range cfg.ExplainsHandoffs {
		if !classificationRe.MatchString(state) {
			return nil, ErrConfig
		}
	}
	for reason := range cfg.ExplainsRejects {
		if !classificationRe.MatchString(reason) {
			return nil, ErrConfig
		}
	}
	for node, reasons := range cfg.Declines {
		if !outcomeRe.MatchString(node) {
			return nil, ErrConfig
		}
		for reason := range reasons {
			if !classificationRe.MatchString(reason) {
				return nil, ErrConfig
			}
		}
	}
	if reader == nil || movements == nil || locales == nil || clk == nil || cfg.Label == "" || (cfg.CaseCapability == "") != cfg.OpensNoTarget || cfg.Facts.Validate() != nil {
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
	return &Source{cfg: cfg, reader: reader, movements: movements, locales: locales, clk: clk, advice: advice, allowed: allowed}, nil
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
// code is listed once (explanation-facts.v3: advice items are unique codes). The copy is keyed by packKey.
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
		key := packKey(class)
		if _, twice := out[key]; twice { // one class under both of its names (A1067): neither is chosen
			return nil, ErrConfig
		}
		out[key] = sorted
	}
	return out, nil
}

// packKey is the name the packs' keys use for a sealed classification: a snapshot of version 1 stores it, and a snapshot of version 2 stores the neutral name of the same class (A1544; the pack
// keys are not renamed, DEBT-77). The facts carry this one name for both, so they do not change with the version of the snapshot. A word outside the twelve is itself.
func packKey(stored string) string {
	if old, ok := classname.Old(stored); ok {
		return old
	}
	return stored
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
	if key, variant, ok := s.decline(rows); ok {
		return s.declineFacts(ctx, sub, rows, key, variant)
	}
	if !classificationRe.MatchString(rows.Classification) {
		return contracts.ExplanationFactsV3{}, ErrNoClassification
	}
	outcome, err := s.outcomeOf(rows)
	reject := ""
	if reason, ok := s.explainableReject(rows); ok {
		outcome, reject, err = s.cfg.NoWriteOutcome, rejectPrefix+reason, nil
	} else if s.explainableHandoff(rows) {
		outcome, err = s.cfg.NoWriteOutcome, nil
	}
	if err != nil {
		return contracts.ExplanationFactsV3{}, err
	}
	if len(s.cfg.Outcomes) > 0 && !s.cfg.Outcomes[outcome] {
		return contracts.ExplanationFactsV3{}, ErrOtherOutcome
	}
	row, err := s.caseRow(rows)
	if err != nil {
		return contracts.ExplanationFactsV3{}, err
	}
	class := packKey(rows.Classification)
	variant := class
	if reject != "" {
		variant = reject
	} else if s.cfg.ExplainsByVerdict[outcome] {
		if variant, err = verdictOf(rows, outcome); err != nil {
			return contracts.ExplanationFactsV3{}, err
		}
	}
	asOf := s.clk.Now()
	facts, unknowns, err := s.movement(factsource.WithScope(ctx, factsource.Scope{TenantID: sub.TenantID, PrincipalID: sub.PrincipalID, CorrelationID: rows.CorrelationID}), sub.TenantID, rows.SubjectRef)
	if err != nil {
		return contracts.ExplanationFactsV3{}, err
	}
	loc, err := s.locales.Locale(ctx, sub, rows.CorrelationID)
	if err != nil || !s.allowed[loc] {
		return contracts.ExplanationFactsV3{}, wrapped(ErrLocale, err)
	}
	cf, cu := factsource.Case(s.cfg.Facts, row, asOf, s.cfg.Label)
	return contracts.ExplanationFactsV3{
		SchemaVersion: "3.0", CorrelationId: contracts.CommonV1CorrelationId(rows.CorrelationID), Locale: loc,
		Facts: append(facts, cf...), Unknowns: append(unknowns, cu...),
		Actions: []contracts.ExplanationFactsV3ActionsItem{}, Advice: append([]string{}, s.advice[class]...), NextSteps: []contracts.ExplanationFactsV3NextStepsItem{},
		OutcomeId: contracts.CommonV1PackId(outcome), Classification: variant,
	}, nil
}

// explainableReject is the one reason code of a REJECT decision the pack declares explainable (A1650): the decision is a REJECT with no grant of its own, it has exactly one reason code, and
// the pack lists it. Two reason codes, an unlisted one or any other outcome is not explainable here.
func (s *Source) explainableReject(rows Rows) (string, bool) {
	if len(s.cfg.ExplainsRejects) == 0 || rows.DecisionOutcome != string(contracts.EnumsV1DecisionOutcomeREJECT) || len(rows.ReasonCodes) != 1 {
		return "", false
	}
	token := rejectToken(rows.ReasonCodes[0])
	if token == notAuthorized && rows.ConfirmationRequestID != "" {
		token = lateConfirmation(rows.Classification)
	}
	if !s.cfg.ExplainsRejects[token] {
		return "", false
	}
	for _, e := range rows.Executions {
		if e.OwnGrant {
			return "", false
		}
	}
	return token, true
}

// decline is the template of a REJECT that Trust made before it read any evidence (UND-07; US-10, US-22, PUS-03): the first segment of its key and its variant. The pack words it at the intent's own
// node when that node has no outcome (Declines), and at the no-write outcome otherwise (ExplainsRejects). The rule for the reason is the one of explainableReject: one code, and listed.
func (s *Source) decline(rows Rows) (key, variant string, ok bool) {
	if rows.Classification != "" || rows.DecisionOutcome != string(contracts.EnumsV1DecisionOutcomeREJECT) || len(rows.ReasonCodes) != 1 || len(rows.Executions) != 0 {
		return "", "", false
	}
	token := rejectToken(rows.ReasonCodes[0])
	switch {
	case s.cfg.Declines[rows.IntentNode][token]:
		return rows.IntentNode, rejectPrefix + token, true
	case s.cfg.ExplainsRejects[token]:
		return s.cfg.NoWriteOutcome, rejectPrefix + token, true
	}
	return "", "", false
}

// declineFacts are the facts of a decline: the conversation's locale and nothing else. No movement and no case is read, so a decline text that asks for a fact is blocked by the explainer.
func (s *Source) declineFacts(ctx context.Context, sub explanation.Subject, rows Rows, key, variant string) (contracts.ExplanationFactsV3, error) {
	loc, err := s.locales.Locale(ctx, sub, rows.CorrelationID)
	if err != nil || !s.allowed[loc] {
		return contracts.ExplanationFactsV3{}, wrapped(ErrLocale, err)
	}
	return contracts.ExplanationFactsV3{SchemaVersion: "3.0", CorrelationId: contracts.CommonV1CorrelationId(rows.CorrelationID), Locale: loc, Facts: []contracts.ExplanationFactsV3FactsItem{},
		Unknowns: []contracts.ExplanationFactsV3UnknownsItem{}, Actions: []contracts.ExplanationFactsV3ActionsItem{}, Advice: []string{}, NextSteps: []contracts.ExplanationFactsV3NextStepsItem{},
		OutcomeId: contracts.CommonV1PackId(key), Classification: variant}, nil
}

// lateConfirmation is the template token of a refused late ACCEPT (A1967): the contract's error code for it and the classification of the snapshot the refusal was decided on, which is the new state.
// So the pack writes one sentence per state, and a state it wrote none for is not explained: a person is never told that something changed without being told what it is now.
func lateConfirmation(classification string) string {
	return string(contracts.ErrorsV3ErrorCodeCONFIRMATIONBINDINGMISMATCH) + "_" + classification
}

// rejectToken is the template token of a stored reason code: the text after its last dot, upper-cased (`<pack>.reason.already_corrected` is ALREADY_CORRECTED). A code that does not make a legal
// token is "", which no pack lists.
func rejectToken(code string) string {
	token := strings.ToUpper(code[strings.LastIndex(code, ".")+1:])
	if !classificationRe.MatchString(token) {
		return ""
	}
	return token
}

// ExplainsReject reports whether the decision is a REJECT the pack declares explainable (A1650, A1655). The orchestrator asks it after Trust's REJECT; a read that fails is an error, never a
// guess.
func (s *Source) ExplainsReject(ctx context.Context, sub explanation.Subject, decisionID string) (bool, error) {
	if s == nil {
		return false, ErrConfig
	}
	if sub.TenantID == "" || sub.PrincipalID == "" || !decisionRe.MatchString(decisionID) {
		return false, ErrBadRequest
	}
	if len(s.cfg.ExplainsRejects) == 0 && len(s.cfg.Declines) == 0 {
		return false, nil
	}
	rows, err := s.reader.Read(ctx, sub.TenantID, decisionID)
	if err != nil {
		return false, passThrough(err)
	}
	if _, _, ok := s.decline(rows); ok {
		return true, nil
	}
	_, ok := s.explainableReject(rows)
	return ok && rows.Classification != "", nil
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

// verdictOf is the one verdict the decision's own grants of `outcome` carry (A1649). Two different verdicts are ErrAmbiguous: this source never chooses, and a verdict that is not an upper-case code is ErrMismatch.
func verdictOf(rows Rows, outcome string) (string, error) {
	verdict := ""
	for _, e := range rows.Executions {
		if !e.OwnGrant || e.Verdict == "" || e.OutcomeID != outcome {
			continue
		}
		if !classificationRe.MatchString(e.Verdict) {
			return "", ErrMismatch
		}
		if verdict != "" && verdict != e.Verdict {
			return "", ErrAmbiguous
		}
		verdict = e.Verdict
	}
	if verdict == "" {
		return "", ErrNoVerdict
	}
	return verdict, nil
}

// caseRow is what the case receipt of the investigation says. No receipt of the case capability is a row that is not known (a status answer has no case); two are ErrAmbiguous. The row is
// KNOWN only for an ACKNOWLEDGED receipt whose current verdict is ACHIEVED (INV-04, INV-07).
func (s *Source) caseRow(rows Rows) (factsource.CaseRow, error) {
	var found *Execution
	for i := range rows.Executions {
		if s.cfg.OpensNoTarget || rows.Executions[i].CapabilityID != s.cfg.CaseCapability {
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

// movement asks the seam for the resolved subject. With none, the configured subject kinds are unknowns and the seam is not asked (no recipient kind: A711).
func (s *Source) movement(ctx context.Context, tenantID, subject string) ([]contracts.ExplanationFactsV3FactsItem, []contracts.ExplanationFactsV3UnknownsItem, error) {
	facts, unknowns := []contracts.ExplanationFactsV3FactsItem{}, []contracts.ExplanationFactsV3UnknownsItem{}
	if subject == "" {
		for _, k := range s.cfg.Facts.Kinds.Subject() {
			unknowns = append(unknowns, contracts.ExplanationFactsV3UnknownsItem{FactId: "unk_" + strings.ReplaceAll(k, ".", "_"), Kind: k, Status: contracts.EnumsV1FactStatusUNAVAILABLE, WhyCode: "SUBJECT_NOT_RESOLVED"})
		}
		return facts, unknowns, nil
	}
	f, u, err := s.movements.MovementFacts(ctx, tenantID, contracts.CommonV1ResourceRef(subject))
	if err != nil {
		return nil, nil, wrapped(ErrRead, err)
	}
	return append(facts, f...), append(unknowns, u...), nil
}
