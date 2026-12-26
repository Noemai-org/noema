package corrcheck_test

// OBS-04 · REQ-AUD-004 (the correlation chain is on every event and every log line), REQ-OBS-002, SoT 43.11, AGENT-13, PERD 44.2 ("logs are JSON with correlation_id; the redactor is mandatory"),
// PERD 44.1 (no identifier in a metric label). Each negative case is the "event with a broken chain is flagged" of the brief. All data is SYNTHETIC.

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/metrics"
	"github.com/Noemai-org/noema/services/core/platform/redaction"
	"github.com/Noemai-org/noema/services/core/platform/telemetry"
	"github.com/Noemai-org/noema/services/core/platform/telemetry/corrcheck"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const corr = "corr_case01"

func has(fs []corrcheck.Finding, k corrcheck.Kind) bool {
	for _, f := range fs {
		if f.Kind == k {
			return true
		}
	}
	return false
}

func row(seq int64, id, typ, obj, payload string) chain.Row {
	p := payload
	r := chain.Row{Seq: seq, EventID: id, EventType: typ, ObjectRef: obj, CorrelationID: corr, SchemaVersion: "3.0",
		Body: `{"correlation_id":"` + corr + `","event_type":"` + typ + `","event_id":"` + id + `"}`}
	if payload != "" {
		r.Payload = &p
	}
	return r
}

// a complete governed case: decision, grant, spend, dispatch, receipt, two reads, verdict. SYNTHETIC identifiers.
func goodCase() []chain.Row {
	return []chain.Row{
		row(1, "recev_01A1", "DECISION_MADE", "dec_01A1", `{"decision_id":"dec_01A1"}`),
		row(2, "recev_01A2", "GRANT_ISSUED", "grt_01A1", `{"grant_id":"grt_01A1","decision_id":"dec_01A1"}`),
		row(3, "recev_01A3", "REVALIDATION_PASSED", "grt_01A1", `{"policy_version":"p@1"}`),
		row(4, "recev_01A4", "GRANT_SPENT", "grt_01A1", `{"grant_id":"grt_01A1","attempt":1}`),
		row(5, "recev_01A5", "DISPATCH_ATTEMPTED", "grt_01A1", `{"attempt":1}`),
		row(6, "recev_01A6", "RECEIPT", "grt_01A1", `{"grant_id":"grt_01A1","receipt_id":"rcp_01A1","correlation_id":"`+corr+`"}`),
		row(7, "recev_01A7", "VERIFICATION_READ", "evr_01A1", `{"receipt_id":"rcp_01A1","verdict_id":"ver_01A1"}`),
		row(8, "recev_01A8", "VERDICT", "ver_01A1", `{"verdict":{"verdict_id":"ver_01A1","receipt_id":"rcp_01A1","correlation_id":"`+corr+`"}}`),
	}
}

func TestACompleteCaseHasNoFinding(t *testing.T) {
	if fs := corrcheck.CheckCorrelation(goodCase(), corr, true); len(fs) != 0 {
		t.Fatalf("findings on a good case: %+v", fs)
	}
	if fs := corrcheck.CheckChain(goodCase()); len(fs) != 0 {
		t.Fatalf("findings on a good chain: %+v", fs)
	}
}

// REQ-AUD-004: the correlation ID on every event. The mutant that accepts an empty one is the brief's "a missing correlation id".
func TestAnEventWithoutACorrelationIDIsFlagged(t *testing.T) {
	rows := goodCase()
	rows[3].CorrelationID = ""
	if fs := corrcheck.CheckCorrelation(rows, corr, true); !has(fs, corrcheck.CorrelationAbsent) {
		t.Fatalf("findings %+v, want CORRELATION_ABSENT", fs)
	}
	if fs := corrcheck.CheckChain(rows); !has(fs, corrcheck.CorrelationAbsent) {
		t.Fatalf("CheckChain %+v, want CORRELATION_ABSENT: a row with no correlation cannot be grouped and must not vanish", fs)
	}
}

func TestMalformedAndForeignCorrelationsAreFlagged(t *testing.T) {
	rows := goodCase()
	rows[1].CorrelationID = "x"
	rows[2].CorrelationID = "corr_other9"
	fs := corrcheck.CheckCorrelation(rows, corr, true)
	if !has(fs, corrcheck.CorrelationMalformed) || !has(fs, corrcheck.CorrelationOther) {
		t.Fatalf("findings %+v, want MALFORMED and OTHER_CASE", fs)
	}
}

// The signed body carries the correlation too; the projection column must equal it (a column changed after signing is tampering that the hash would also show).
func TestABodyThatNamesAnotherCorrelationIsFlagged(t *testing.T) {
	rows := goodCase()
	rows[4].Body = `{"correlation_id":"corr_other9"}`
	if fs := corrcheck.CheckCorrelation(rows, corr, true); !has(fs, corrcheck.BodyCorrelationDiffers) {
		t.Fatalf("findings %+v", fs)
	}
	rows = goodCase()
	rows[4].Body = ``
	if fs := corrcheck.CheckCorrelation(rows, corr, true); !has(fs, corrcheck.PayloadUnreadable) {
		t.Fatalf("an empty body: findings %+v, want PAYLOAD_UNREADABLE", fs)
	}
}

func TestAnEventWithoutAnEventIDIsFlagged(t *testing.T) {
	rows := goodCase()
	rows[0].EventID = ""
	if fs := corrcheck.CheckCorrelation(rows, corr, true); !has(fs, corrcheck.EventIDAbsent) {
		t.Fatalf("findings %+v", fs)
	}
}

// The payload may also carry the correlation (RECEIPT, VERDICT do): when it does it must be the case's.
func TestAPayloadThatNamesAnotherCorrelationIsFlagged(t *testing.T) {
	rows := goodCase()
	p := `{"grant_id":"grt_01A1","receipt_id":"rcp_01A1","correlation_id":"corr_other9"}`
	rows[5].Payload = &p
	if fs := corrcheck.CheckCorrelation(rows, corr, true); !has(fs, corrcheck.LinkConflict) {
		t.Fatalf("findings %+v, want LINK_CONFLICT", fs)
	}
}

// The chain of identifiers: grant, receipt, verdict. A link that is missing, or that points to nothing in the case, or that disagrees with the event's own object, is flagged.
func TestBrokenLinksAreFlagged(t *testing.T) {
	type mut struct {
		name string
		do   func(rows []chain.Row)
		want corrcheck.Kind
	}
	setp := func(r *chain.Row, p string) { r.Payload = &p }
	for _, m := range []mut{
		{"receipt without receipt_id", func(r []chain.Row) { setp(&r[5], `{"grant_id":"grt_01A1","correlation_id":"`+corr+`"}`) }, corrcheck.LinkAbsent},
		{"receipt grant differs from its object", func(r []chain.Row) { setp(&r[5], `{"grant_id":"grt_02B2","receipt_id":"rcp_01A1"}`) }, corrcheck.LinkConflict},
		{"object of a grant event is not a grant", func(r []chain.Row) { r[3].ObjectRef = "rcp_01A1" }, corrcheck.LinkAbsent},
		{"spent grant not issued in the case", func(r []chain.Row) {
			r[3].ObjectRef = "grt_09Z9"
			setp(&r[3], `{"grant_id":"grt_09Z9"}`)
		}, corrcheck.LinkDangling},
		{"read names a receipt that is not in the case", func(r []chain.Row) { setp(&r[6], `{"receipt_id":"rcp_09Z9","verdict_id":"ver_01A1"}`) }, corrcheck.LinkDangling},
		{"read without a verdict_id", func(r []chain.Row) { setp(&r[6], `{"receipt_id":"rcp_01A1"}`) }, corrcheck.LinkAbsent},
		{"verdict's id differs from its object", func(r []chain.Row) { setp(&r[7], `{"verdict":{"verdict_id":"ver_09Z9","receipt_id":"rcp_01A1"}}`) }, corrcheck.LinkConflict},
		{"verdict names a receipt that is not in the case", func(r []chain.Row) { setp(&r[7], `{"verdict":{"verdict_id":"ver_01A1","receipt_id":"rcp_09Z9"}}`) }, corrcheck.LinkDangling},
		{"read's verdict is not the case's verdict", func(r []chain.Row) { setp(&r[6], `{"receipt_id":"rcp_01A1","verdict_id":"ver_09Z9"}`) }, corrcheck.LinkDangling},
		{"payload not JSON", func(r []chain.Row) { setp(&r[5], `{nope`) }, corrcheck.PayloadUnreadable},
		{"receipt with no payload", func(r []chain.Row) { r[5].Payload = nil }, corrcheck.LinkAbsent},
	} {
		rows := goodCase()
		m.do(rows)
		if fs := corrcheck.CheckCorrelation(rows, corr, true); !has(fs, m.want) {
			t.Errorf("%s: findings %+v, want %s", m.name, fs, m.want)
		}
	}
}

// A completed case has a verdict; one that does not is flagged only when the caller says the case is completed.
func TestACompletedCaseNeedsAVerdict(t *testing.T) {
	rows := goodCase()[:7]
	if fs := corrcheck.CheckCorrelation(rows, corr, true); !has(fs, corrcheck.LinkAbsent) {
		t.Fatalf("findings %+v, want LINK_ABSENT for the verdict", fs)
	}
	if fs := corrcheck.CheckCorrelation(rows, corr, false); len(fs) != 0 {
		t.Fatalf("an open case is flagged: %+v", fs)
	}
}

// EXE-18 (A1879, A1891; REQ-AUD-004): Outcome's verdict on the opening of a handoff is a VERDICT too. Its object is the handoff and it names no receipt.
func handoffVerdict(ref string) chain.Row {
	return row(9, "recev_01A9", "VERDICT", "hof_01A1", `{"schema_version":"1.0","handoff_ref":"`+ref+`","basis":"OPENED","verdict":{"verdict":"ACHIEVED","evidence_reads":["recev_01A0"],"verified_at":"2026-12-26T08:00:00Z"}}`)
}

func TestAVerifiedHandoffIsNoBrokenLink(t *testing.T) {
	if fs := corrcheck.CheckCorrelation([]chain.Row{handoffVerdict("hof_01A1")}, corr, false); len(fs) != 0 {
		t.Errorf("a case that was only handed over: %+v", fs)
	}
	if fs := corrcheck.CheckCorrelation(append(goodCase(), handoffVerdict("hof_01A1")), corr, true); len(fs) != 0 {
		t.Errorf("a write and a handoff in one case: %+v", fs)
	}
}

// The verdict on a handoff says nothing of a write, so a completed write still lacks its own.
func TestAVerifiedHandoffDoesNotStandForTheVerdictOfAWrite(t *testing.T) {
	if fs := corrcheck.CheckCorrelation(append(goodCase()[:7], handoffVerdict("hof_01A1")), corr, true); !has(fs, corrcheck.LinkAbsent) || !has(fs, corrcheck.LinkDangling) {
		t.Errorf("findings %+v; want LINK_ABSENT for the missing verdict and LINK_DANGLING for the read that names it", fs)
	}
}

func TestAHandoffVerdictMustNameItsOwnHandoff(t *testing.T) {
	if fs := corrcheck.CheckCorrelation([]chain.Row{handoffVerdict("hof_01B2")}, corr, false); len(fs) != 1 || fs[0].Kind != corrcheck.LinkConflict {
		t.Errorf("another handoff: %+v; want one LINK_CONFLICT", fs)
	}
	if fs := corrcheck.CheckCorrelation([]chain.Row{handoffVerdict("")}, corr, false); len(fs) != 1 || fs[0].Kind != corrcheck.LinkAbsent {
		t.Errorf("no handoff: %+v; want one LINK_ABSENT", fs)
	}
	bare := handoffVerdict("hof_01A1")
	bare.Payload = nil
	if fs := corrcheck.CheckCorrelation([]chain.Row{bare}, corr, false); !has(fs, corrcheck.LinkAbsent) {
		t.Errorf("no payload: %+v; want LINK_ABSENT", fs)
	}
}

// Findings carry fixed text: no payload content, no identifiers beyond the event's own.
// EXE-18 (A1879, A1891; REQ-AUD-004): Outcome's verdict that a handoff was opened names the handoff and no receipt. It is no broken link, and it is not the verdict a completed case needs.
func TestTheVerdictOnAHandoffIsNoBrokenLinkAndNoVerdictOnAWrite(t *testing.T) {
	opened := row(9, "recev_01A9", "VERDICT", "hof_01A1", `{"handoff_ref":"hof_01A1","basis":"OPENED","verdict":{"verdict":"ACHIEVED"}}`)
	if fs := corrcheck.CheckCorrelation(append(goodCase(), opened), corr, true); len(fs) != 0 {
		t.Fatalf("findings on a case with an opened handoff: %+v", fs)
	}
	if fs := corrcheck.CheckCorrelation(append(goodCase()[:7], opened), corr, true); !has(fs, corrcheck.LinkAbsent) {
		t.Fatalf("findings %+v: the handoff's verdict stood for the write's", fs)
	}
	for name, payload := range map[string]string{"another handoff": `{"handoff_ref":"hof_01A2","verdict":{"verdict":"ACHIEVED"}}`, "none": `{"verdict":{"verdict":"ACHIEVED"}}`} {
		if fs := corrcheck.CheckCorrelation(append(goodCase(), row(9, "recev_01A9", "VERDICT", "hof_01A1", payload)), corr, true); len(fs) == 0 {
			t.Errorf("%s: a handoff's verdict that does not name its handoff has no finding", name)
		}
	}
}

func TestFindingsCarryNoPayloadContent(t *testing.T) {
	rows := goodCase()
	p := `{"grant_id":"grt_02B2","receipt_id":"rcp_01A1","secret_note":"12345678901234"}`
	rows[5].Payload = &p
	for _, f := range corrcheck.CheckCorrelation(rows, corr, true) {
		if strings.Contains(f.Detail, "12345678901234") || strings.Contains(f.Detail, "secret_note") {
			t.Fatalf("a finding carries payload content: %+v", f)
		}
	}
}

// CheckChain checks every case of a tenant's chain, so one bad case among many is found and the good ones are not blamed.
func TestCheckChainFindsTheOneBadCase(t *testing.T) {
	a := goodCase()
	b := goodCase()
	for i := range b {
		b[i].CorrelationID = "corr_case02"
		b[i].Seq += 100
		b[i].EventID += "b"
		b[i].Body = strings.ReplaceAll(b[i].Body, corr, "corr_case02")
		if b[i].Payload != nil {
			s := strings.ReplaceAll(*b[i].Payload, corr, "corr_case02")
			b[i].Payload = &s
		}
	}
	p := `{"receipt_id":"rcp_09Z9","verdict_id":"ver_01A1"}`
	b[6].Payload = &p
	fs := corrcheck.CheckChain(append(append([]chain.Row(nil), a...), b...))
	if len(fs) == 0 {
		t.Fatal("no finding")
	}
	for _, f := range fs {
		if f.Seq <= 100 {
			t.Errorf("a finding on the good case: %+v", f)
		}
	}
}

// --- the log path (PERD 44.2: every request-path log line carries correlation_id, through the redactor) ---

func jsonLogger(buf *bytes.Buffer) *slog.Logger {
	return slog.New(redaction.New().Handler(slog.NewJSONHandler(buf, nil)))
}

// A line written through telemetry.Logger and the redactor, in a context that carries the chain, passes. The same line written through the bare logger, with no chain, is flagged.
func TestLogLinesCarryTheCorrelationID(t *testing.T) {
	var buf bytes.Buffer
	ctx := telemetry.WithCorrelation(context.Background(), corr)
	telemetry.Logger(ctx, jsonLogger(&buf)).Info("decision recorded", "event", "DECISION_MADE")
	if fs := corrcheck.CheckLogLine(bytes.TrimSpace(buf.Bytes())); len(fs) != 0 {
		t.Fatalf("findings on a line that carries the chain: %+v (line %s)", fs, buf.String())
	}
	buf.Reset()
	jsonLogger(&buf).Info("decision recorded", "event", "DECISION_MADE")
	if fs := corrcheck.CheckLogLine(bytes.TrimSpace(buf.Bytes())); !has(fs, corrcheck.LogCorrelationAbsent) {
		t.Fatalf("findings %+v, want LOG_CORRELATION_ABSENT", fs)
	}
}

func TestLogLineEdgeCases(t *testing.T) {
	for line, want := range map[string]corrcheck.Kind{
		``:                                   corrcheck.LogUnreadable,
		`not json`:                           corrcheck.LogUnreadable,
		`[]`:                                 corrcheck.LogUnreadable,
		`{"msg":"x"}`:                        corrcheck.LogCorrelationAbsent,
		`{"msg":"x","correlation_id":""}`:    corrcheck.LogCorrelationAbsent,
		`{"msg":"x","correlation_id":7}`:     corrcheck.LogCorrelationBad,
		`{"msg":"x","correlation_id":"a b"}`: corrcheck.LogCorrelationBad,
	} {
		if fs := corrcheck.CheckLogLine([]byte(line)); !has(fs, want) {
			t.Errorf("%q: findings %+v, want %s", line, fs, want)
		}
	}
	if fs := corrcheck.CheckLogLine([]byte(`{"msg":"x","correlation_id":"corr_ab12"}`)); len(fs) != 0 {
		t.Errorf("a good line: %+v", fs)
	}
}

// --- the metric path (PERD 44.1: labels carry enums, never an ID; the correlation chain is not a series) ---

func TestNoSeriesCarriesACorrelationOrIdentity(t *testing.T) {
	good := []metrics.Sample{{Name: "noema_trust_outcome_total", Labels: map[string]string{"outcome": "ALLOW"}, Value: 1}, {Name: "noema_unsafe_action_total", Labels: map[string]string{}, Value: 0}}
	if fs := corrcheck.CheckSamples(good); len(fs) != 0 {
		t.Fatalf("findings on good series: %+v", fs)
	}
	for name, ls := range map[string]map[string]string{
		"a correlation id as a value": {"outcome": "corr_case01"},
		"a correlation id as a name":  {"correlation_id": "ALLOW"},
		"a tenant id as a value":      {"outcome": "ten_01M6GA60M3KHGRA6DTXGWKNK0H"},
		"free text":                   {"outcome": "a person wrote this"},
		"an account number":           {"outcome": "0123456789"},
	} {
		if fs := corrcheck.CheckSamples([]metrics.Sample{{Name: "noema_x_total", Labels: ls, Value: 1}}); !has(fs, corrcheck.SeriesCarriesIdentity) {
			t.Errorf("%s: findings %+v", name, fs)
		}
	}
}

// A chain of many thousand events is checked in one pass (no quadratic step), and an empty one has no finding.
func TestAHugeAndAnEmptyChain(t *testing.T) {
	if fs := corrcheck.CheckChain(nil); len(fs) != 0 {
		t.Fatalf("empty: %+v", fs)
	}
	var rows []chain.Row
	for i := int64(1); i <= 60000; i++ {
		rows = append(rows, row(i, "recev_01X", "CONFIG_CHANGED", "cfg_01X", ``))
	}
	if fs := corrcheck.CheckChain(rows); len(fs) != 0 {
		t.Fatalf("%d findings on 60000 well-formed rows", len(fs))
	}
}

// A log line whose correlation_id key is repeated is read as a JSON parser reads it (the last one wins), the same way the log shipper will; a hostile first value cannot hide an empty last one.
func TestARepeatedCorrelationKeyIsReadLikeAnyParserReadsIt(t *testing.T) {
	if fs := corrcheck.CheckLogLine([]byte(`{"correlation_id":"corr_ok1","correlation_id":""}`)); !has(fs, corrcheck.LogCorrelationAbsent) {
		t.Fatalf("findings %+v", fs)
	}
}
