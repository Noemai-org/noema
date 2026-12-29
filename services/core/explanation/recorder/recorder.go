package recorder

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/resourceref"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	prefix = "explanation recorder: "
	// emitter is the explainer's own Record identity (A787, migration 0046): it writes and signs EXPLANATION_RENDERED and EXPLANATION_BLOCKED.
	emitter = "core-explainer"

	eventRendered = "EXPLANATION_RENDERED"
	eventBlocked  = "EXPLANATION_BLOCKED"

	// noClaimVersion is the minor that adds the form with no claim (ExplanationNoClaimPayload, A2157). The writer of an added form names it: the contract table gives the type's own form.
	noClaimVersion = "4.15"

	// maxClaimText is the longest claim text the reconstruction serves (reconstruction.v3.json; record/reconstruct refuses a longer one and so would refuse the whole
	// correlation). maxDigitRun is the longest unmasked digit run on any outward surface (ruling A154).
	maxClaimText = 300
	maxDigitRun  = 4
)

var (
	correlationRe = regexp.MustCompile(`\Acorr_[0-9A-Za-z]{2,32}\z`)
	factIDRe      = regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9_.-]{0,63}\z`)
	ruleRe        = regexp.MustCompile(`\A[A-Z][A-Z0-9_]{0,63}\z`)
	templateIDRe  = regexp.MustCompile(`\A[A-Za-z][A-Za-z0-9-]*/[a-z][a-z0-9._]*/[A-Z][A-Z0-9_]*\z`)
	advicePartRe  = regexp.MustCompile(`\A/[a-z][a-z_]*\z`)
	refusalRe     = regexp.MustCompile(`\Adec_[0-9A-Za-z]{2,32}\z`)
	versionRe     = regexp.MustCompile(`\Asha256:[0-9a-f]{64}\z`)
	digitRun      = regexp.MustCompile(`\p{Nd}+`)
)

// Recorder appends the Explainer's events. Its Pool must log in as the tenant's own core-explainer emitter login: the database, not this code, binds the event to the
// tenant and to that emitter. Each event goes in its own transaction, so a failed append stores nothing.
type Recorder struct {
	Pool     *pgxpool.Pool
	Appender *chain.Appender
	Timeout  time.Duration // from configuration; each append has its own deadline
}

// AppendExplanation appends one event. A malformed event, one the reconstruction could not serve, or one whose append the Record refuses, is an error and stores
// nothing. The actor is the emitter's own identity: no authenticated person caused the event (the person asked a question; the system rendered the answer).
func (r *Recorder) AppendExplanation(ctx context.Context, s explanation.Subject, e explanation.Event) error {
	if r == nil || r.Pool == nil || r.Appender == nil || r.Timeout <= 0 {
		return errors.New(prefix + "the recorder needs a pool, an appender and a positive timeout")
	}
	if s.TenantID == "" || s.PrincipalID == "" {
		return errors.New(prefix + "the subject has no tenant or no principal")
	}
	ev, err := build(s, e)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("%sbegin: %w", prefix, err)
	}
	if _, err := r.Appender.Append(ctx, tx, ev); err != nil {
		rb, stop := context.WithTimeout(context.WithoutCancel(ctx), r.Timeout)
		defer stop()
		_ = tx.Rollback(rb)
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("%scommit: %w", prefix, err)
	}
	return nil
}

func build(s explanation.Subject, e explanation.Event) (chain.Event, error) {
	if !correlationRe.MatchString(e.CorrelationID) {
		return chain.Event{}, errors.New(prefix + "the correlation id is not well formed")
	}
	ev := chain.Event{TenantID: s.TenantID, CorrelationID: e.CorrelationID, WrittenBy: emitter, Actor: emitter,
		ObjectRef: "exp_" + strings.TrimPrefix(e.CorrelationID, "corr_")}
	if e.Rendered {
		payload, err := renderedPayload(e)
		if err != nil {
			return chain.Event{}, err
		}
		ev.EventType, ev.Payload = eventRendered, payload
		if e.Answer != nil { // A1957: only the minor that defines the member may carry it; an event without one keeps the version it had
			minor, ok := contracts.EventMinor(eventRendered)
			if !ok {
				return chain.Event{}, errors.New(prefix + "the contract has no version for the event")
			}
			ev.SchemaVersion, payload["answer"] = minor, *e.Answer
		}
		if e.RefusalOf != "" {
			ev.SchemaVersion = noClaimVersion
		}
		return ev, nil
	}
	payload, err := blockedPayload(e)
	if err != nil {
		return chain.Event{}, err
	}
	ev.EventType, ev.Payload = eventBlocked, payload
	return ev, nil
}

func renderedPayload(e explanation.Event) (map[string]any, error) {
	switch {
	case !templateIDRe.MatchString(e.TemplateID) || !versionRe.MatchString(e.TemplateVersion):
		return nil, errors.New(prefix + "a rendered explanation needs the template id and version it came from")
	case len(e.Rules) != 0:
		return nil, errors.New(prefix + "a rendered explanation carries no rule")
	}
	refs, err := disclosedRefs(e.Discloses)
	if err != nil {
		return nil, err
	}
	first, err := claim(e.Text, e.FactIDs, refs)
	if err != nil {
		return nil, err
	}
	if e.RefusalOf != "" {
		return noClaimPayload(e)
	}
	claims := []any{first}
	if a := e.Advice; a != nil { // REQ-RES-003: the claim map includes the advice, under the template it came from: a part of the answer's own template
		part, ok := strings.CutPrefix(a.TemplateID, e.TemplateID)
		if !ok || !advicePartRe.MatchString(part) {
			return nil, errors.New(prefix + "the advice is not a part of the answer's template")
		}
		second, err := claim(a.Text, a.FactIDs, refs)
		if err != nil {
			return nil, err
		}
		second["template_id"] = a.TemplateID
		claims = append(claims, second)
	}
	return map[string]any{"claims": claims, "validator_result": "PASSED", "template_id": e.TemplateID, "template_version": e.TemplateVersion}, nil
}

// noClaimPayload is the form of an unread refusal (OUT-04, A2157): the decision, the template and no claim. That nothing was read is the Explainer's to say, from the stored rows; a text that a fact
// filled, or that has an advice, is not of this form and is refused here too. The text itself passed the checks of a claim before.
func noClaimPayload(e explanation.Event) (map[string]any, error) {
	if !refusalRe.MatchString(e.RefusalOf) || len(e.FactIDs) != 0 || e.Advice != nil || e.Discloses != "" {
		return nil, errors.New(prefix + "a refusal with no claim names one decision and has no fact and no advice")
	}
	return map[string]any{"decision_id": e.RefusalOf, "claims": []any{}, "validator_result": "PASSED", "template_id": e.TemplateID, "template_version": e.TemplateVersion}, nil
}

// disclosedRefs is the resource the answer's facts are about, as each claim of the answer names it (SoT 38.3): one reference, or none for an answer that states no fact. The Record's
// guard admits a long digit run in it with the shape and the limits of A2159 (A2318); past them the append fails and the answer is not told.
func disclosedRefs(ref string) ([]string, error) {
	if ref == "" {
		return []string{}, nil
	}
	if _, _, _, err := resourceref.Parse(ref); err != nil {
		return nil, errors.New(prefix + "the disclosed resource is not a resource reference")
	}
	return []string{ref}, nil
}

// claim is one text of the answer as the reconstruction serves it, bound to the facts that filled it. refs is what the answer discloses.
func claim(text string, factIDs, refs []string) (map[string]any, error) {
	switch {
	case text == "" || utf8.RuneCountInString(text) > maxClaimText:
		return nil, fmt.Errorf("%sthe text is not 1 to %d characters, the most the reconstruction serves", prefix, maxClaimText)
	case longestDigitRun(text) > maxDigitRun:
		return nil, errors.New(prefix + "the text holds an unmasked digit run longer than the limit (A154)")
	}
	seen := map[string]bool{}
	for _, id := range factIDs {
		if !factIDRe.MatchString(id) || seen[id] {
			return nil, errors.New(prefix + "a fact id is malformed or repeated")
		}
		seen[id] = true
	}
	out := map[string]any{"text": text, "disclosed_refs": refs, "bound_fact_status": nil}
	if len(factIDs) > 0 {
		out["bound_fact_status"] = "KNOWN" // the validator admits only KNOWN facts into a claim (INV-13)
		out["fact_ids"] = factIDs
	}
	if len(factIDs) == 1 {
		out["fact_id"] = factIDs[0]
	}
	return out, nil
}

func blockedPayload(e explanation.Event) (map[string]any, error) {
	if e.Text != "" || len(e.FactIDs) != 0 || e.TemplateID != "" || e.TemplateVersion != "" || e.Advice != nil || e.Answer != nil || e.RefusalOf != "" || e.Discloses != "" {
		return nil, errors.New(prefix + "a blocked explanation carries rule codes only, never text")
	}
	if len(e.Rules) == 0 {
		return nil, errors.New(prefix + "a blocked explanation needs at least one rule")
	}
	rules := make([]string, 0, len(e.Rules))
	for _, rule := range e.Rules {
		if !ruleRe.MatchString(rule) {
			return nil, errors.New(prefix + "a rule is not an upper-case code")
		}
		rules = append(rules, rule)
	}
	// Sorted and without repeats whatever the caller's order, so the Record holds one form of the same finding; the caller's slice is left as it was.
	sort.Strings(rules)
	rules = slices.Compact(rules)
	return map[string]any{"rule": rules[0], "rules": rules}, nil
}

func longestDigitRun(s string) int {
	longest := 0
	for _, run := range digitRun.FindAllString(s, -1) {
		if n := utf8.RuneCountInString(run); n > longest {
			longest = n
		}
	}
	return longest
}
