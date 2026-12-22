// Package fieldstest is for tests only (A1108): a SYNTHETIC field table, and the translation between a candidate written as its separate values (the shape of candidates-response.v2 and
// candidates-request.v1, in which the older tests state their cases) and the pack-attribute shape of v3 and v2 that the core now reads. It keeps a bad value bad, so a refusal case stays one.
package fieldstest

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields"
)

// MatchFeature is the id of the table's name feature.
const MatchFeature = "recipient"

// Pack is the SYNTHETIC table, as the bytes of a pack.
const Pack = `{"units":[{"code":"UAA","minor_exponent":2,"display_patterns":["{major}.{minor} UAA"]},{"code":"UAB","minor_exponent":0,"display_patterns":["{major} UAB"]}],"candidate_features":[
 {"key":"amount_minor","value_type":"INTEGER","filter":"RANGE","source_role":"QUANTITY_MINOR"},
 {"key":"currency","value_type":"STRING","source_role":"UNIT"},
 {"key":"occurred_at","value_type":"STRING","filter":"WINDOW","source_role":"OCCURRED_AT"},
 {"key":"counterparty","value_type":"STRING","filter":"TEXT","source_role":"PARTY_NAME"},
 {"key":"direction","value_type":"STRING","filter":"EQUALS","values":["OUTGOING","INCOMING"],"source_role":"DIRECTION"},
 {"key":"account_last4","value_type":"STRING","source_role":"CONTAINER_SUFFIX"},
 {"key":"counterparty_ordinal","value_type":"STRING","source_role":"PARTY_ORDINAL"}],
 "understanding":{"ranking":{"features":[{"id":"recipient","kind":"alias","field":"counterparty"}]}}}`

// Table is the parsed SYNTHETIC table.
func Table() candidatefields.Table {
	t, err := candidatefields.Parse([]byte(Pack))
	if err != nil {
		panic(err)
	}
	return t
}

func text(key, v string) contracts.CandidatesResponseV3Attribute {
	raw, _ := json.Marshal(v)
	return contracts.CandidatesResponseV3Attribute{Key: contracts.CandidatesResponseV3Key(key), ValueType: contracts.CandidatesResponseV3AttributeValueTypeSTRING, Value: raw}
}

// V3 is the candidate in the v3 shape.
func V3(c contracts.CandidatesResponseV2Candidate) contracts.CandidatesResponseV3Candidate {
	unit := contracts.CandidatesResponseV3AttributeUnit(c.Currency)
	attrs := []contracts.CandidatesResponseV3Attribute{
		{Key: "amount_minor", ValueType: contracts.CandidatesResponseV3AttributeValueTypeINTEGER, Value: contracts.CandidatesResponseV3AttributeValue(strconv.FormatInt(int64(c.AmountMinor), 10)), Unit: &unit},
		text("currency", string(c.Currency)), text("direction", string(c.Direction)), text("account_last4", c.AccountLast4),
		text("counterparty_ordinal", strings.TrimPrefix(c.CounterpartyRef, "cp_")),
	}
	scores := map[string]contracts.CandidatesResponseV3Share{MatchFeature: {Numerator: c.RecipientMatch.Numerator, Denominator: c.RecipientMatch.Denominator}}
	return contracts.CandidatesResponseV3Candidate{CandidateId: c.CandidateId, ResourceRef: c.ResourceRef, OccurredAt: c.OccurredAt, Attributes: attrs, FeatureScores: &scores}
}

// V3s is each candidate in the v3 shape.
func V3s(cs ...contracts.CandidatesResponseV2Candidate) []contracts.CandidatesResponseV3Candidate {
	if cs == nil {
		return nil
	}
	out := make([]contracts.CandidatesResponseV3Candidate, 0, len(cs))
	for _, c := range cs {
		out = append(out, V3(c))
	}
	return out
}

// V2 is the candidate's values taken out of the v3 shape.
func V2(c contracts.CandidatesResponseV3Candidate) contracts.CandidatesResponseV2Candidate {
	amount, _, _ := candidatefields.Number(c, "amount_minor")
	get := func(k string) string { s, _ := candidatefields.Text(c, k); return s }
	out := contracts.CandidatesResponseV2Candidate{CandidateId: c.CandidateId, ResourceRef: c.ResourceRef, OccurredAt: c.OccurredAt, AmountMinor: contracts.MoneyV1MinorAmount(amount),
		Currency: contracts.MoneyV1CurrencyCode(get("currency")), Direction: contracts.CandidatesResponseV2CandidateDirection(get("direction")), AccountLast4: get("account_last4")}
	if o := get("counterparty_ordinal"); o != "" {
		out.CounterpartyRef = "cp_" + o
	}
	if c.FeatureScores != nil {
		s := (*c.FeatureScores)[MatchFeature]
		out.RecipientMatch = contracts.CandidatesResponseV2CandidateRecipientMatch{Numerator: s.Numerator, Denominator: s.Denominator}
	}
	return out
}

// Answer is the v2-shaped answer in the v3 shape. A schema version of major 1 is the older tests' "this adapter's major", so it becomes major 3 with the same minor; any other is kept.
func Answer(r contracts.CandidatesResponseV2) contracts.CandidatesResponseV3 {
	v := string(r.SchemaVersion)
	if minor, ok := strings.CutPrefix(v, "1."); ok {
		v = "3." + minor
	}
	out := contracts.CandidatesResponseV3{SchemaVersion: v, TenantId: r.TenantId, CorrelationId: r.CorrelationId, Candidates: V3s(r.Candidates...)}
	if r.Candidates != nil && len(r.Candidates) == 0 {
		out.Candidates = []contracts.CandidatesResponseV3Candidate{}
	}
	return out
}

func filter(v any) contracts.CandidatesRequestV2Filter {
	raw, _ := json.Marshal(v)
	return contracts.CandidatesRequestV2Filter(raw)
}

// Request is the v1-shaped request in the v2 shape, keyed by the table's fields.
func Request(r contracts.CandidatesRequestV1) contracts.CandidatesRequestV2 {
	f := map[string]contracts.CandidatesRequestV2Filter{
		"occurred_at": filter(map[string]any{"kind": "WINDOW", "from": r.Filters.TimeWindow.From, "to": r.Filters.TimeWindow.To}),
	}
	if a := r.Filters.AmountRange; a != nil {
		f["amount_minor"] = filter(map[string]any{"kind": "RANGE", "min": a.MinMinor, "max": a.MaxMinor, "unit": a.Currency})
	}
	if s := r.Filters.CounterpartySurface; s != nil {
		f["counterparty"] = filter(map[string]any{"kind": "TEXT", "text": *s})
	}
	return contracts.CandidatesRequestV2{SchemaVersion: "2.0", TenantId: r.TenantId, CorrelationId: r.CorrelationId, PrincipalRef: r.PrincipalRef, ResourceKind: r.ResourceKind, Filters: f}
}

// V1Request is what a v2 request asks, in the v1 shape. A filter on a key this table has not is returned as unknown, so a test sees it.
func V1Request(r contracts.CandidatesRequestV2) (out contracts.CandidatesRequestV1, unknown []string) {
	out = contracts.CandidatesRequestV1{SchemaVersion: "1.0", TenantId: r.TenantId, CorrelationId: r.CorrelationId, PrincipalRef: r.PrincipalRef, ResourceKind: r.ResourceKind}
	for key, raw := range r.Filters {
		var v struct {
			From, To contracts.CommonV1Timestamp
			Min, Max contracts.MoneyV1MinorAmount
			Unit     string // read as text: which units exist is the test pack's, not the generated enum's
			Text     string
		}
		_ = json.Unmarshal(raw, &v)
		switch key {
		case "occurred_at":
			out.Filters.TimeWindow = contracts.CandidatesRequestV1FiltersTimeWindow{From: v.From, To: v.To}
		case "amount_minor":
			out.Filters.AmountRange = &contracts.CandidatesRequestV1AmountRange{MinMinor: v.Min, MaxMinor: v.Max, Currency: contracts.MoneyV1CurrencyCode(v.Unit)}
		case "counterparty":
			s := v.Text
			out.Filters.CounterpartySurface = &s
		default:
			unknown = append(unknown, key)
		}
	}
	return out, unknown
}
