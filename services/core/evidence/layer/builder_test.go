package layer_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// Tests for the item builder (EVD-01 slice 2b): REQ-CTX-001, REQ-CTX-002, REQ-AUD-001, INV-10, INV-19, INV-11, EC-E16. All data is SYNTHETIC.

var readAt = time.Date(2026, 11, 5, 9, 0, 0, 0, time.UTC) // SYNTHETIC

// failingIDs fails the nth Record event ID, so the append of that event fails (EC-E16).
type failingIDs struct {
	inner    chain.IDSource
	fail     bool
	failFrom int // when positive: the first event whose append fails, counted from 1
	events   int
}

func (f *failingIDs) ID(prefix string) (string, error) {
	if prefix == "recev" {
		f.events++
	}
	if prefix == "recev" && (f.fail || f.failFrom > 0 && f.events >= f.failFrom) {
		return "", errors.New("synthetic: the Record refused the event")
	}
	return f.inner.ID(prefix)
}

func newBuilder(t *testing.T, w *world, tenant string, failAppend bool) (*layer.Builder, *failingIDs) {
	t.Helper()
	clk := clock.NewManual(readAt.Add(time.Minute))
	gen := ids.New(clk, nil)
	rec := &failingIDs{inner: gen, fail: failAppend}
	return &layer.Builder{Pool: w.evidence(t, tenant), Clock: clk, IDs: gen, RollbackTimeout: 5 * time.Second, Rec: &chain.Appender{Clock: clk, IDs: rec, Signers: recordsig.For(t, w.admin, "layer", nil, "core-evidence")}}, rec
}

func observation(tenant string, class layer.ReadClass) layer.Observation {
	return layer.Observation{
		TenantID: tenant, CorrelationID: "corr_synthetic01", Source: "sim.src.core_ledger", SourceRecordID: "rec-1", ReadBy: "TRUST",
		EffectiveAt: readAt.Add(-time.Minute), AuthorityClass: "AUTHORITATIVE_FOR:debit_posted_or_reversed",
		ResourceScope: "res_synthetic", PrincipalScope: "prn_synthetic", Sensitivity: "S3_financial_pii",
		Read:    layer.Read{Class: class, Determinate: true, ReadAt: readAt},
		Src:     layer.Source{Authority: layer.AuthAuthoritative, SourceLimit: 300 * time.Second},
		Payload: map[string]any{"b": 2, "a": 1}, // key order must not matter
		RawHash: "sha256:" + strings.Repeat("ab", 32),
	}
}

func (w *world) rows(t *testing.T, q string, args ...any) []string {
	t.Helper()
	rs, err := w.admin.Query(ctx(t), q, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	var out []string
	for rs.Next() {
		var s string
		if err := rs.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

// REQ-CTX-001, REQ-AUD-001: an item is persisted with its payload before use, and the read is on the Record by hash only.
func TestBuilderPersistsThePayloadTheItemAndTheRecordEvent(t *testing.T) {
	w := newWorld(t)
	b, _ := newBuilder(t, w, tenantA, false)
	item, err := b.Record(ctx(t), observation(tenantA, layer.ReadOK))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(`{"a":1,"b":2}`)) // the canonical form: sorted keys, no spaces
	want := "sha256:" + hex.EncodeToString(sum[:])
	if item.PayloadHash != want || item.Status != "KNOWN" || !strings.HasPrefix(item.EvidenceID, "evr_") {
		t.Fatalf("item = %+v, want hash %s, KNOWN, an evr_ ID", item, want)
	}
	if got := w.rows(t, `SELECT fact_status || ' ' || payload_hash FROM evidence_item WHERE evidence_id = $1`, item.EvidenceID); len(got) != 1 || got[0] != "KNOWN "+want {
		t.Fatalf("stored item = %v", got)
	}
	if got := w.rows(t, `SELECT json::text FROM evidence_payload WHERE payload_ref = $1`, item.PayloadRef); len(got) != 1 || got[0] != `{"a": 1, "b": 2}` {
		t.Fatalf("stored payload = %v", got)
	}
	ev := w.rows(t, `SELECT event_type || ' ' || written_by FROM record_event WHERE tenant_id = $1 ORDER BY seq`, tenantA)
	if len(ev) != 1 || ev[0] != "EVIDENCE_READ core-evidence" {
		t.Fatalf("Record events = %v", ev)
	}
	if got := w.rows(t, `SELECT payload::text FROM record_event WHERE tenant_id = $1`, tenantA); strings.Contains(got[0], `"a"`) || !strings.Contains(got[0], want) {
		t.Fatalf("the event must carry the hash and not the payload: %v", got)
	}
}

// REQ-CTX-001, REQ-RES-001: the item says which source it came from and when it was read, effective and fresh until, exactly as the row stored them, so the
// Reconciler needs no second read of evidence_item (noema#596). The same four values are checked against the stored row, never against the inputs alone.
func TestTheItemCarriesTheSourceAndTheTimesTheBuilderStored(t *testing.T) {
	w := newWorld(t)
	b, _ := newBuilder(t, w, tenantA, false)
	o := observation(tenantA, layer.ReadOK)
	item, err := b.Record(ctx(t), o)
	if err != nil {
		t.Fatal(err)
	}
	if item.Source != "sim.src.core_ledger" || !item.ReadAt.Equal(readAt) || !item.EffectiveAt.Equal(readAt.Add(-time.Minute)) || item.EffectiveFreshnessSeconds != 300 {
		t.Fatalf("item = %+v, want the source, the read time, the effective time and 300 seconds", item)
	}
	stored := w.rows(t, `SELECT source || ' ' || read_at::text || ' ' || effective_at::text || ' ' || freshness_sla_seconds::text FROM evidence_item WHERE evidence_id = $1`, item.EvidenceID)
	want := "sim.src.core_ledger 2026-11-05 09:00:00+00 2026-11-05 08:59:00+00 300"
	if len(stored) != 1 || stored[0] != want {
		t.Fatalf("stored row = %v, want %q: the item must say what was stored", stored, want)
	}
}

// INV-23, REQ-CTX-002: the limit the item carries is the one AssignStatus applied, the stricter of the source's and the profile's (a profile can only tighten), so a consumer that makes an
// expiry from it is never looser than the status. The stored `freshness_sla_seconds` stays the source's own (the Security Reviewer's note 2 on noema#613).
func TestTheItemCarriesTheLimitThatWasApplied(t *testing.T) {
	w := newWorld(t)
	b, _ := newBuilder(t, w, tenantA, false)
	for name, c := range map[string]struct {
		source, profile time.Duration
		want            int64
	}{
		"no profile limit": {300 * time.Second, 0, 300}, "a stricter profile": {300 * time.Second, 120 * time.Second, 120},
		"a looser profile cannot loosen": {300 * time.Second, 600 * time.Second, 300}, "an equal profile": {300 * time.Second, 300 * time.Second, 300},
	} {
		o := observation(tenantA, layer.ReadOK)
		o.Src.SourceLimit, o.Src.ProfileLimit = c.source, c.profile
		item, err := b.Record(ctx(t), o)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if item.EffectiveFreshnessSeconds != c.want {
			t.Errorf("%s: the item says %d seconds, want %d", name, item.EffectiveFreshnessSeconds, c.want)
		}
		if got := w.rows(t, `SELECT freshness_sla_seconds::text FROM evidence_item WHERE evidence_id = $1`, item.EvidenceID); len(got) != 1 || got[0] != fmt.Sprint(int64(c.source/time.Second)) {
			t.Errorf("%s: the stored limit is %v, want the source's own %d", name, got, int64(c.source/time.Second))
		}
	}
}

// The item says what is stored: timestamptz keeps microseconds and a Go time keeps nanoseconds, so the item's times are cut to the microsecond (the Security Reviewer's note 3).
func TestTheItemsTimesAreTheMicrosecondsTheRowStored(t *testing.T) {
	w := newWorld(t)
	b, _ := newBuilder(t, w, tenantA, false)
	o := observation(tenantA, layer.ReadOK)
	o.Read.ReadAt = readAt.Add(123456789 * time.Nanosecond)
	o.EffectiveAt = readAt.Add(-time.Minute).Add(987654321 * time.Nanosecond)
	item, err := b.Record(ctx(t), o)
	if err != nil {
		t.Fatal(err)
	}
	const layout = "2006-01-02 15:04:05.000000"
	stored := w.rows(t, `SELECT to_char(read_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS.US') || ' ' || to_char(effective_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS.US') FROM evidence_item WHERE evidence_id = $1`, item.EvidenceID)
	want := item.ReadAt.UTC().Format(layout) + " " + item.EffectiveAt.UTC().Format(layout)
	if len(stored) != 1 || stored[0] != want {
		t.Fatalf("stored %v, the item says %q", stored, want)
	}
	if item.ReadAt.Nanosecond()%1000 != 0 || item.EffectiveAt.Nanosecond()%1000 != 0 {
		t.Fatalf("the item holds more than a microsecond: %v, %v", item.ReadAt, item.EffectiveAt)
	}
}

// REQ-CTX-002, INV-19: the status written is the one AssignStatus gives, and a failed or empty read never becomes a negative fact.
func TestBuilderWritesTheStatusOfEachReadClass(t *testing.T) {
	cases := map[layer.ReadClass]string{
		layer.ReadOK: "KNOWN", layer.ReadTimeout: "UNAVAILABLE", layer.ReadServerError: "UNAVAILABLE", layer.ReadRateLimited: "UNAVAILABLE",
		layer.ReadCircuitOpen: "UNAVAILABLE", layer.ReadMalformed: "UNKNOWN", layer.ReadNotFound: "UNKNOWN", layer.ReadOutOfScope: "UNAUTHORIZED",
	}
	w := newWorld(t)
	b, _ := newBuilder(t, w, tenantA, false)
	for class, want := range cases {
		o := observation(tenantA, class)
		o.SourceRecordID = "rec-" + string(class)
		if class != layer.ReadOK {
			o.Payload = nil // no response body for a read that failed
			if class == layer.ReadMalformed {
				o.RawHash = "sha256:" + strings.Repeat("ab", 32) // a malformed body was received, so its hash is supplied
			}
		}
		item, err := b.Record(ctx(t), o)
		if err != nil {
			t.Fatalf("%s: %v", class, err)
		}
		if string(item.Status) != want {
			t.Errorf("%s: status = %s, want %s", class, item.Status, want)
		}
	}
	if n := w.count(t, `SELECT count(*) FROM evidence_item WHERE fact_status IN ('NOT_CREDITED')`); n != 0 {
		t.Fatalf("a negative fact was stored")
	}
	if n := w.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'EVIDENCE_READ'`); n != len(cases) {
		t.Fatalf("EVIDENCE_READ events = %d, want %d (one per read)", n, len(cases))
	}
}

// REQ-AUD-001, EC-E16: if the Record append fails, no payload and no item is stored.
func TestBuilderStoresNothingWhenTheRecordAppendFails(t *testing.T) {
	w := newWorld(t)
	b, _ := newBuilder(t, w, tenantA, true)
	if _, err := b.Record(ctx(t), observation(tenantA, layer.ReadOK)); err == nil {
		t.Fatal("the builder succeeded although the Record refused the event")
	}
	for _, q := range []string{`SELECT count(*) FROM evidence_payload`, `SELECT count(*) FROM evidence_item`, `SELECT count(*) FROM record_event`} {
		if n := w.count(t, q); n != 0 {
			t.Errorf("%s = %d after a failed append", q, n)
		}
	}
}

// INV-11, REQ-SEC-004: an observation for another tenant than the login's is refused by the database and stores nothing.
func TestBuilderCannotWriteForAnotherTenant(t *testing.T) {
	w := newWorld(t)
	b, _ := newBuilder(t, w, tenantA, false)
	if _, err := b.Record(ctx(t), observation("ten_bb", layer.ReadOK)); err == nil {
		t.Fatal("a tenant A builder wrote for tenant B")
	}
	if n := w.count(t, `SELECT count(*) FROM evidence_item`) + w.count(t, `SELECT count(*) FROM record_event`); n != 0 {
		t.Fatalf("%d rows were stored", n)
	}
}

// REQ-CTX-002: a source without a usable freshness window cannot make an item; the contract requires a positive one.
func TestBuilderRefusesAnObservationWithoutAFreshnessWindow(t *testing.T) {
	w := newWorld(t)
	b, _ := newBuilder(t, w, tenantA, false)
	o := observation(tenantA, layer.ReadOK)
	o.Src.SourceLimit = 0
	if _, err := b.Record(ctx(t), o); err == nil {
		t.Fatal("an observation with no freshness window was accepted")
	}
}

// REQ-CTX-001, INV-19 (Codex review of noema#172): a normalised response without the hash of the raw bytes it came from is refused, and an OK
// read without a response is refused; neither may be stored as KNOWN.
func TestBuilderRefusesAPresentResponseWithoutItsRawHashAndAnOKReadWithoutAResponse(t *testing.T) {
	cases := map[string]func(o *layer.Observation){
		"a response with no raw hash":        func(o *layer.Observation) { o.RawHash = "" },
		"a response with a malformed hash":   func(o *layer.Observation) { o.RawHash = "sha256:XYZ" },
		"an OK read with no response at all": func(o *layer.Observation) { o.Payload, o.RawHash = nil, "" },
	}
	for name, mutate := range cases {
		w := newWorld(t)
		b, _ := newBuilder(t, w, tenantA, false)
		o := observation(tenantA, layer.ReadOK)
		mutate(&o)
		if item, err := b.Record(ctx(t), o); err == nil {
			t.Errorf("%s was stored: %+v", name, item)
		}
		for _, q := range []string{`SELECT count(*) FROM evidence_payload`, `SELECT count(*) FROM evidence_item`, `SELECT count(*) FROM record_event`} {
			if n := w.count(t, q); n != 0 {
				t.Errorf("%s: %s = %d after a refusal", name, q, n)
			}
		}
	}
}

// REQ-CTX-001 (Codex review of noema#172, second round): a malformed 2xx body keeps the hash of the bytes that were received, a normalised
// payload must be a JSON object (evidence-payload.v1), and the authority class stored on an item must agree with the source's authority.
func TestBuilderKeepsTheRawHashOfAMalformedBody(t *testing.T) {
	w := newWorld(t)
	b, _ := newBuilder(t, w, tenantA, false)
	o := observation(tenantA, layer.ReadMalformed)
	o.Payload = nil
	o.RawHash = "sha256:" + strings.Repeat("cd", 32)
	if _, err := b.Record(ctx(t), o); err != nil {
		t.Fatal(err)
	}
	if got := w.rows(t, `SELECT raw_hash FROM evidence_payload`); len(got) != 1 || got[0] != o.RawHash {
		t.Fatalf("stored raw hash = %v, want the supplied %s", got, o.RawHash)
	}
	// A malformed read received bytes (possibly zero of them): it must carry their hash, so SHA-256(empty) is never invented for it.
	none := observation(tenantA, layer.ReadMalformed)
	none.Payload, none.RawHash = nil, ""
	if _, err := b.Record(ctx(t), none); err == nil {
		t.Fatal("a malformed read without its raw-body hash was accepted")
	}
	// A supplied hash that is not a hash is still refused.
	bad := observation(tenantA, layer.ReadMalformed)
	bad.Payload, bad.RawHash = nil, "sha256:XYZ"
	if _, err := b.Record(ctx(t), bad); err == nil {
		t.Fatal("a malformed raw hash was accepted")
	}
}

func TestBuilderRefusesAPayloadThatIsNotAnObject(t *testing.T) {
	for name, payload := range map[string]any{"a scalar": "text", "a number": 7, "an array": []any{1, 2}} {
		w := newWorld(t)
		b, _ := newBuilder(t, w, tenantA, false)
		o := observation(tenantA, layer.ReadOK)
		o.Payload = payload
		if item, err := b.Record(ctx(t), o); err == nil {
			t.Errorf("%s was stored: %+v", name, item)
		}
		if n := w.count(t, `SELECT count(*) FROM evidence_payload`); n != 0 {
			t.Errorf("%s: %d payloads stored after a refusal", name, n)
		}
	}
}

func TestBuilderRefusesAuthorityMetadataThatDisagrees(t *testing.T) {
	cases := map[string]struct {
		authority layer.Authority
		class     string
		ok        bool
	}{
		"authoritative source, authoritative class":      {layer.AuthAuthoritative, "AUTHORITATIVE_FOR:debit_posted_or_reversed", true},
		"corroborating source, corroborating class":      {layer.AuthCorroborating, "CORROBORATING_FOR:debit_posted_or_reversed", true},
		"no authority, class NONE":                       {layer.AuthNone, "NONE", true},
		"authoritative source, class NONE":               {layer.AuthAuthoritative, "NONE", false},
		"authoritative source, corroborating class":      {layer.AuthAuthoritative, "CORROBORATING_FOR:debit_posted_or_reversed", false},
		"corroborating source, authoritative class":      {layer.AuthCorroborating, "AUTHORITATIVE_FOR:debit_posted_or_reversed", false},
		"no authority, authoritative class":              {layer.AuthNone, "AUTHORITATIVE_FOR:debit_posted_or_reversed", false},
		"authoritative source, a class that is no class": {layer.AuthAuthoritative, "SOMETHING", false},
	}
	for name, c := range cases {
		w := newWorld(t)
		b, _ := newBuilder(t, w, tenantA, false)
		o := observation(tenantA, layer.ReadOK)
		o.Src.Authority, o.AuthorityClass = c.authority, c.class
		_, err := b.Record(ctx(t), o)
		if c.ok && err != nil {
			t.Errorf("%s: refused: %v", name, err)
		}
		if !c.ok && err == nil {
			t.Errorf("%s: stored although the pair disagrees", name)
		}
	}
}

// AGENT-25 (Integration Lead's stand-in adapter): evidence from a synthetic source is labelled on the Record. The label rides in the
// EVIDENCE_READ event; an observation without one writes the event without it.
func TestBuilderLabelsEvidenceFromASyntheticSourceOnTheRecord(t *testing.T) {
	w := newWorld(t)
	b, _ := newBuilder(t, w, tenantA, false)
	o := observation(tenantA, layer.ReadOK)
	o.DataSource, o.Synthetic = "stand-in", true
	if _, err := b.Record(ctx(t), o); err != nil {
		t.Fatal(err)
	}
	got := w.rows(t, `SELECT payload->>'data_source' || ' ' || (payload->>'synthetic') FROM record_event WHERE event_type = 'EVIDENCE_READ'`)
	if len(got) != 1 || got[0] != "stand-in true" {
		t.Fatalf("event label = %v, want \"stand-in true\"", got)
	}
}

// AGENT-25 (Codex review of noema#172, third round): the synthetic flag is persisted on its own, so synthetic data is never unlabelled
// because its source name was left empty.
func TestBuilderLabelsSyntheticEvidenceEvenWithoutASourceName(t *testing.T) {
	w := newWorld(t)
	b, _ := newBuilder(t, w, tenantA, false)
	o := observation(tenantA, layer.ReadOK)
	o.DataSource, o.Synthetic = "", true
	if _, err := b.Record(ctx(t), o); err != nil {
		t.Fatal(err)
	}
	got := w.rows(t, `SELECT coalesce(payload->>'synthetic', 'absent') FROM record_event WHERE event_type = 'EVIDENCE_READ'`)
	if len(got) != 1 || got[0] != "true" {
		t.Fatalf("synthetic label = %v, want true", got)
	}
}

// A24: the rollback bound is configuration, never a constant chosen here (AGENT-16). A Builder without one fails closed before it touches the database.
func TestBuilderWithoutARollbackTimeoutIsRefused(t *testing.T) {
	w := newWorld(t)
	b, _ := newBuilder(t, w, tenantA, false)
	b.RollbackTimeout = 0
	if _, err := b.Record(ctx(t), observation(tenantA, layer.ReadOK)); err == nil {
		t.Fatal("a builder with no rollback timeout recorded evidence")
	}
	if n := w.count(t, `SELECT count(*) FROM evidence_item`); n != 0 {
		t.Fatalf("%d items stored by a refused builder", n)
	}
}

// Codex review of noema#172 (error-body provenance), REQ-CTX-001, INV-19: a read that failed and has no normalised response either carries the hash of the bytes it
// received or says explicitly that no bytes arrived (a timeout, a reset, a local refusal). SHA-256(empty) is never invented for a body that was there, and the Record
// event says which of the two it was. The adapter's own ReadError.RawHash (noema#262) is what the caller passes.
func TestBuilderNeedsTheBodyHashOrAnExplicitNoBytesForEveryFailedRead(t *testing.T) {
	failed := []layer.ReadClass{layer.ReadTimeout, layer.ReadServerError, layer.ReadRateLimited, layer.ReadCircuitOpen, layer.ReadNotFound, layer.ReadMalformed, layer.ReadOutOfScope}
	w := newWorld(t)
	b, _ := newBuilder(t, w, tenantA, false)
	for _, class := range failed {
		base := observation(tenantA, class)
		base.Payload, base.RawHash = nil, ""
		base.SourceRecordID = "rec-" + string(class)

		neither := base
		if _, err := b.Record(ctx(t), neither); err == nil {
			t.Errorf("%s: a failed read with neither a body hash nor an explicit no-bytes was stored", class)
		}
		both := base
		both.RawHash, both.NoBytes = "sha256:"+strings.Repeat("ef", 32), true
		if _, err := b.Record(ctx(t), both); err == nil {
			t.Errorf("%s: a read that claims both a body hash and no bytes was stored", class)
		}
		withBody := base
		withBody.SourceRecordID = "rec-body-" + string(class)
		withBody.RawHash = "sha256:" + strings.Repeat("ef", 32)
		if _, err := b.Record(ctx(t), withBody); err != nil {
			t.Errorf("%s: a failed read with its body hash was refused: %v", class, err)
		}
		noBytes := base
		noBytes.SourceRecordID = "rec-none-" + string(class)
		noBytes.NoBytes = true
		if _, err := b.Record(ctx(t), noBytes); err != nil {
			t.Errorf("%s: a failed read with explicit no-bytes was refused: %v", class, err)
		}
	}
	if got := w.rows(t, `SELECT count(*) FROM record_event WHERE payload->>'body_received' = 'true'`); got[0] != fmt.Sprint(len(failed)) {
		t.Errorf("events saying a body was received = %v, want %d", got, len(failed))
	}
	if got := w.rows(t, `SELECT count(*) FROM record_event WHERE payload->>'body_received' = 'false'`); got[0] != fmt.Sprint(len(failed)) {
		t.Errorf("events saying no body was received = %v, want %d", got, len(failed))
	}
	if got := w.rows(t, `SELECT count(*) FROM evidence_payload WHERE raw_hash = $1`, "sha256:"+strings.Repeat("ef", 32)); got[0] != fmt.Sprint(len(failed)) {
		t.Errorf("stored payloads with the supplied body hash = %v, want %d", got, len(failed))
	}
}

func TestBuilderRefusesNoBytesOnAReadThatHasAResponse(t *testing.T) {
	w := newWorld(t)
	b, _ := newBuilder(t, w, tenantA, false)
	o := observation(tenantA, layer.ReadOK)
	o.NoBytes = true
	if _, err := b.Record(ctx(t), o); err == nil {
		t.Fatal("a read with a response was stored although it said no bytes arrived")
	}
}

// REQ-CTX-001, INV-19, INV-22 (EL's review of noema#172, point 3): a read that did not succeed has no normalised payload to keep. An
// OUT_OF_SCOPE or UNAUTHORIZED read must never persist the body of what the requester may not see, and a NOT_FOUND or error body is not
// a fact. Only an OK read carries a payload; a failed one carries its body hash or an explicit no-bytes, and nothing else.
func TestBuilderRefusesAPayloadOnAReadThatDidNotSucceed(t *testing.T) {
	failed := []layer.ReadClass{layer.ReadTimeout, layer.ReadServerError, layer.ReadRateLimited, layer.ReadCircuitOpen, layer.ReadNotFound, layer.ReadMalformed, layer.ReadOutOfScope}
	w := newWorld(t)
	b, _ := newBuilder(t, w, tenantA, false)
	for _, class := range failed {
		o := observation(tenantA, class) // the helper's observation carries a payload object and a valid raw hash
		o.SourceRecordID = "rec-payload-" + string(class)
		if o.Payload == nil || o.RawHash == "" {
			t.Fatalf("%s: the helper no longer builds a payload with a hash; fix the test", class)
		}
		if item, err := b.Record(ctx(t), o); err == nil {
			t.Errorf("%s: a failed read was stored with its payload: %+v", class, item)
		}
	}
	for _, q := range []string{`SELECT count(*) FROM evidence_payload`, `SELECT count(*) FROM evidence_item`, `SELECT count(*) FROM record_event`} {
		if n := w.count(t, q); n != 0 {
			t.Errorf("%s = %d after the refusals", q, n)
		}
	}
	// The OK read with its payload is still accepted.
	if _, err := b.Record(ctx(t), observation(tenantA, layer.ReadOK)); err != nil {
		t.Fatalf("an OK read with its payload was refused: %v", err)
	}
}
