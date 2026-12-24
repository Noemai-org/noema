// Package factsource is the pure core of the real FactsSource (EXP-01, ruling A155; docs: the fintech pack's explanation/facts-inventory.md): it turns typed source rows (what the Record and the Evidence
// Layer hold, already read by the caller) into the masked, bounded facts and unknowns of explanation-facts.v3. It reads no Record, no store and no clock.
//
// May import: the standard library, internal/contracts, record/payloadguard (the one digit definition, A194).
//
// Must never: show a full account reference or name, make a value from a row that is not KNOWN, default a time zone, a kind, a unit or a format, guess a missing field, or return a value that
// holds a run of more than four digits (INV-13, INV-19, AGENT-13, AGENT-17). A value that cannot be made safely is an unknown with a why-code.
package factsource

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/payloadguard"
)

// Config is the deployment's and the pack's data; nothing here has a default (AGENT-16). Units are the pack's currencies by code: money is integer minor units. Formats and Kinds are
// the pack's words (formats.go). Zone is the zone the times are told in. OwnerQueues maps an owner queue to the team's display name (pack data).
type Config struct {
	Units       map[string]Unit
	Formats     Formats
	Kinds       Kinds
	Zone        *time.Location
	OwnerQueues map[string]string
}

// Movement is the recorded evidence payload of the resolved transaction (the inventory's field names: account_ref, amount_minor with currency, occurred_at, direction)
// and the status of its evidence item. It holds no recipient: no name leaves the candidates read (A676, A711).
type Movement struct {
	AccountRef  string
	AmountMinor int64
	Currency    string
	OccurredAt  time.Time
	Direction   string
	Status      contracts.EnumsV1FactStatus
}

// CaseRow is what the create-case receipt and the plan hold: the target's own reference (`external_ack`), the owner queue and the time the SLA clock committed (zero when the SLA
// event carries none, A206).
type CaseRow struct {
	ExternalAck string
	OwnerQueue  string
	CommittedBy time.Time
	Status      contracts.EnumsV1FactStatus
}

const (
	maxValue = 200 // value_masked, explanation-facts.v3
	maxRef   = 64
)

var (
	yearGroup = regexp.MustCompile(`-(?:19|20)[0-9]{2}-`)
	// labelShape is a source label: a letter first, then letters, digits, space, dot, colon, underscore or hyphen, at most 64 characters (it goes to the end user's facts).
	labelShape = regexp.MustCompile(`\A[A-Za-z][A-Za-z0-9 ._:-]{0,63}\z`)
	fiveASCII  = regexp.MustCompile(`[0-9]{5}`)
)

type builder struct {
	asOf   string
	label  string
	unsafe bool // the source label failed labelSafe: every fact of the call is an unknown
	noAsOf bool // asOf is the zero time: every fact of the call is an unknown
	asOfT  time.Time
	facts  []contracts.ExplanationFactsV3FactsItem
	unkn   []contracts.ExplanationFactsV3UnknownsItem
	status contracts.EnumsV1FactStatus
}

func id(prefix, kind string) string { return prefix + strings.ReplaceAll(kind, ".", "_") }

func (b *builder) unknown(kind, why string) {
	st := b.status
	if st == contracts.EnumsV1FactStatusKNOWN || st == "" {
		st = contracts.EnumsV1FactStatusUNAVAILABLE
	}
	b.unkn = append(b.unkn, contracts.ExplanationFactsV3UnknownsItem{FactId: id("unk_", kind), Kind: kind, Status: st, WhyCode: why})
}

// add records a fact when its value is safe to show: bounded, no run of more than four digits by the one definition, and unchanged by it (already masked). A whole money string is safe
// (the amount fact): MaskText keeps it. This fact value is structured, not customer-visible text, so A331 ("money in customer-visible text only") would not exempt it; the exemption is kept
// here because the explanation templates render the end user's amount from it, and dropping it makes every amount with decimals an unknown. The Architect is asked to decide (status/CON-digit-tightenings.md).
func (b *builder) add(kind, value string) {
	if value == "" || utf8.RuneCountInString(value) > maxValue || payloadguard.MaskText(value) != value || fiveASCII.MatchString(value) {
		b.unknown(kind, "VALUE_NOT_SAFE")
		return
	}
	b.facts = append(b.facts, contracts.ExplanationFactsV3FactsItem{FactId: id("fct_", kind), Kind: kind, FactStatus: contracts.ExplanationFactsV3FactsItemFactStatusKNOWN, ValueMasked: value, SourceLabel: b.label, AsOf: contracts.CommonV1Timestamp(b.asOf)})
}

// labelSafe holds a source label to the rules of a value: the allowed shape and unchanged by the one digit definition (so a label cannot carry a run of more than four digits).
func labelSafe(label string) bool {
	return labelShape.MatchString(label) && payloadguard.Mask(label) == label && !fiveASCII.MatchString(label)
}

func newBuilder(asOf time.Time, label string, st contracts.EnumsV1FactStatus) *builder {
	return &builder{asOf: asOf.UTC().Format(time.RFC3339), asOfT: asOf, label: label, status: st, unsafe: !labelSafe(label), noAsOf: asOf.IsZero()}
}

// known is true only for a KNOWN row with a safe source label; otherwise the caller emits unknowns, with the why-code from why.
func (b *builder) known() bool {
	return !b.unsafe && !b.noAsOf && b.status == contracts.EnumsV1FactStatusKNOWN
}

func (b *builder) why() string {
	switch {
	case b.unsafe:
		return "LABEL_NOT_SAFE"
	case b.noAsOf:
		return "AS_OF_MISSING"
	}
	return "SOURCE_NOT_KNOWN"
}

// MovementFacts makes the amount, the identifier suffix and the time of the subject, under the configured kinds. With no amount kind there is no amount (A1151). A row that is not KNOWN gives an unknown for each kind and no fact (A155: only
// KNOWN fills a slot). With unusable kinds nothing is emitted, so a template slot cannot be filled and the explanation is blocked.
func MovementFacts(cfg Config, p Movement, asOf time.Time, label string) ([]contracts.ExplanationFactsV3FactsItem, []contracts.ExplanationFactsV3UnknownsItem) {
	if !cfg.Kinds.usable() {
		return nil, nil
	}
	b := newBuilder(asOf, label, p.Status)
	if !b.known() {
		for _, k := range cfg.Kinds.Subject() {
			b.unknown(k, b.why())
		}
		return b.facts, b.unkn
	}
	if cfg.Kinds.Amount != "" {
		if v, ok := amount(cfg, p); ok {
			b.add(cfg.Kinds.Amount, v)
		} else {
			b.unknown(cfg.Kinds.Amount, "FIELD_UNUSABLE")
		}
	}
	if d := suffixDigits(p.AccountRef, 4); d != "" && cfg.Formats.suffix() {
		b.add(cfg.Kinds.Suffix, strings.Replace(cfg.Formats.Suffix, "{digits}", d, 1))
	} else {
		b.unknown(cfg.Kinds.Suffix, "FIELD_UNUSABLE")
	}
	if v, ok := clockWords(cfg, p.OccurredAt, b.asOfT); ok {
		b.add(cfg.Kinds.Time, v)
	} else {
		b.unknown(cfg.Kinds.Time, "FIELD_UNUSABLE")
	}
	return b.facts, b.unkn
}

// Case makes the case reference, team and committed time, under the configured kinds. A missing reference, an unknown queue and an SLA event with no committed time are unknowns (A206): nothing is invented.
func Case(cfg Config, c CaseRow, asOf time.Time, label string) ([]contracts.ExplanationFactsV3FactsItem, []contracts.ExplanationFactsV3UnknownsItem) {
	if !cfg.Kinds.usable() {
		return nil, nil
	}
	b := newBuilder(asOf, label, c.Status)
	if !b.known() {
		for _, k := range cfg.Kinds.ofCase() {
			b.unknown(k, b.why())
		}
		return b.facts, b.unkn
	}
	if ref := strings.TrimSpace(yearGroup.ReplaceAllString(c.ExternalAck, "-")); ref != "" && utf8.RuneCountInString(payloadguard.Mask(ref)) <= maxRef {
		b.add(cfg.Kinds.CaseRef, payloadguard.Mask(ref))
	} else {
		b.unknown(cfg.Kinds.CaseRef, "FIELD_UNUSABLE")
	}
	if name, ok := cfg.OwnerQueues[c.OwnerQueue]; ok && name != "" {
		b.add(cfg.Kinds.CaseTeam, name)
	} else {
		b.unknown(cfg.Kinds.CaseTeam, "QUEUE_NOT_NAMED")
	}
	if v, ok := clockWords(cfg, c.CommittedBy, b.asOfT); ok {
		b.add(cfg.Kinds.CaseClock, v)
	} else {
		b.unknown(cfg.Kinds.CaseClock, "CLOCK_NOT_COMMITTED")
	}
	return b.facts, b.unkn
}

// amount is the unit's pattern filled from integer minor units: the major part grouped as the pack says and the minor part padded to the exponent. A negative amount, a currency the
// pack does not list, an unusable unit or grouping are refused.
func amount(cfg Config, p Movement) (string, bool) {
	u, ok := cfg.Units[p.Currency]
	if !ok || p.Currency == "" || p.AmountMinor < 0 || !u.usable(p.Currency) || !cfg.Formats.grouping() {
		return "", false
	}
	scale := int64(1)
	for i := 0; i < u.MinorExponent; i++ {
		scale *= 10
	}
	major, frac := group(strconv.FormatInt(p.AmountMinor/scale, 10), cfg.Formats), p.AmountMinor%scale
	if frac == 0 {
		return strings.Replace(u.WholePattern, "{major}", major, 1), true
	}
	f := strconv.FormatInt(frac, 10)
	return strings.NewReplacer("{major}", major, "{minor}", strings.Repeat("0", u.MinorExponent-len(f))+f).Replace(u.Pattern), true
}

func group(digits string, f Formats) string {
	var out strings.Builder
	for i := range digits {
		if i > 0 && (len(digits)-i)%f.GroupSize == 0 {
			out.WriteString(f.GroupSeparator)
		}
		out.WriteByte(digits[i])
	}
	return out.String()
}

// clockWords is the time in the configured zone in the pack's layout, the other-year layout when it is not the year of asOf; no zone, an unusable layout and a zero time are
// refused (never a default zone or layout).
func clockWords(cfg Config, t, asOf time.Time) (string, bool) {
	if cfg.Zone == nil || t.IsZero() || !cfg.Formats.times() {
		return "", false
	}
	local := t.In(cfg.Zone)
	if local.Year() != asOf.In(cfg.Zone).Year() {
		return local.Format(cfg.Formats.TimeOtherYear), true
	}
	return local.Format(cfg.Formats.Time), true
}

// suffixDigits is the last n digits of a number: s must END in a run of at least n ASCII digits ("acc_0012345678904321" gives "4321"). Digits scattered through s, a run shorter
// than n, or digits that are not at the end give "": no "ending" is made from pieces (C1's P2 on noema#650).
func suffixDigits(s string, n int) string {
	end := len(s)
	start := end
	for start > 0 && s[start-1] >= '0' && s[start-1] <= '9' {
		start--
	}
	if end-start < n {
		return ""
	}
	return s[end-n:]
}
