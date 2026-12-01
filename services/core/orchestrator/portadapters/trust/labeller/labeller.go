// Package labeller is the candidate labelling port of the Trust Candidates adapter (REQ-AMB-004; AGENT-13, AGENT-16, INV-14; A676, A778 D1). It renders the pack's own templates over the
// fields a candidate of candidates-response.v2 has: no name is among them, so the recipient is shown by its ordinal (`counterparty_ordinal`: the number of `counterparty_ref`, "cp_2" is 2)
// inside the pack's own words. The words, the order and the currency exponents are the pack's; this package holds none, and an unknown placeholder is a refusal, never an empty string.
//
// Attributes a template may use: amount_minor (major units with grouping, over the currency's exponent), currency, occurred_at (the contract's UTC instant), account_last4,
// direction, counterparty_ordinal.
package labeller

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
)

// ErrConfig is returned for templates that are absent, use an unknown placeholder, or a currency with no exponent.
var ErrConfig = errors.New("labeller: the templates or the currency exponents are not usable")

// ErrLabel is returned for a candidate the templates cannot be rendered over.
var ErrLabel = errors.New("labeller: the candidate cannot be labelled")

var (
	placeholder = regexp.MustCompile(`\{attr:([a-z_0-9]+)\}`)
	ordinalRef  = regexp.MustCompile(`\Acp_([1-9][0-9]{0,2})\z`)
	known       = map[string]bool{"amount_minor": true, "currency": true, "occurred_at": true, "account_last4": true, "direction": true, "counterparty_ordinal": true}
)

// Config is the pack's data: the display template of OPTIONS mode, the label template of each askable attribute, and the exponent of each currency (minor units per major, as a power of ten).
type Config struct {
	DisplayTemplate string
	AttributeLabels map[string]string
	Exponents       map[string]int
}

// Labeller implements trustport.CandidateLabeller.
type Labeller struct{ c Config }

var _ trustport.CandidateLabeller = Labeller{}

// New refuses a configuration with no display template, a template that uses a placeholder this package does not know, or no exponent for any currency.
func New(c Config) (Labeller, error) {
	if strings.TrimSpace(c.DisplayTemplate) == "" || len(c.AttributeLabels) == 0 || len(c.Exponents) == 0 {
		return Labeller{}, ErrConfig
	}
	for _, t := range append([]string{c.DisplayTemplate}, valuesOf(c.AttributeLabels)...) {
		for _, m := range placeholder.FindAllStringSubmatch(t, -1) {
			if !known[m[1]] {
				return Labeller{}, ErrConfig
			}
		}
	}
	return Labeller{c: c}, nil
}

func valuesOf(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

// Label renders the display and each attribute's value for one candidate.
func (l Labeller) Label(c contracts.CandidatesResponseV2Candidate) (trustport.CandidateLabel, error) {
	vals, err := l.values(c)
	if err != nil {
		return trustport.CandidateLabel{}, err
	}
	out := trustport.CandidateLabel{Display: render(l.c.DisplayTemplate, vals), Attrs: map[string]string{}}
	for name, t := range l.c.AttributeLabels {
		out.Attrs[name] = render(t, vals)
	}
	return out, nil
}

func render(t string, vals map[string]string) string {
	return placeholder.ReplaceAllStringFunc(t, func(m string) string { return vals[placeholder.FindStringSubmatch(m)[1]] })
}

func (l Labeller) values(c contracts.CandidatesResponseV2Candidate) (map[string]string, error) {
	ord := ordinalRef.FindStringSubmatch(c.CounterpartyRef)
	exp, ok := l.c.Exponents[string(c.Currency)]
	if ord == nil || !ok || exp < 0 || exp > 6 || c.AmountMinor < 0 {
		return nil, ErrLabel
	}
	return map[string]string{
		"amount_minor": money(int64(c.AmountMinor), exp), "currency": string(c.Currency), "occurred_at": string(c.OccurredAt), "account_last4": c.AccountLast4,
		"direction": string(c.Direction), "counterparty_ordinal": ord[1],
	}, nil
}

// money shows minor units as major units over the exponent, with a comma every three digits of the whole part, so no run of digits is long (the label's digit-run limit, AGENT-13).
func money(minor int64, exp int) string {
	s := strconv.FormatInt(minor, 10)
	if exp > 0 {
		for len(s) <= exp {
			s = "0" + s
		}
	}
	whole, frac := s[:len(s)-exp], s[len(s)-exp:]
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if exp > 0 {
		b.WriteByte('.')
		b.WriteString(frac)
	}
	return b.String()
}
