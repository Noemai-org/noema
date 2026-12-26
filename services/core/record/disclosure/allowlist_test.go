package disclosure_test

// REC-15, ruling A1025 (REQ-AUD-004; INV-21, INV-12, INV-11, AGENT-13; SYNTHETIC): a disclosure works from an allowlist. A payload member that is not listed for its event type
// is removed entirely (no pattern matching, no digit rule). The bundle carries the original event and payload hashes unchanged, and the offline verifier checks the chain over those
// hashes and says plainly which payloads are redacted. SR's three findings on noema#1167 are tests here: P1 (identifiers got through the masking), P2 (a redacted bundle could not be
// verified) and P2 (a range could be silently short). Everything is built in memory with SYNTHETIC keys and events (AGENT-25).

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/bundle"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/disclosure"
)

const tenantID = "ten_aa"

// spec is one synthetic event: its type and the payload object it refers to (nil: it refers to no object).
type spec struct {
	typ     string
	payload map[string]any
}

// signedChain builds a real chain of the specs, hashed and signed as the Record does, and returns the bundle, its JSON and the key set JSON.
func signedChain(t *testing.T, specs []spec) (bundle.Bundle, []byte, []byte) {
	t.Helper()
	const kid = "core-execution.ed25519.1"
	seed := make([]byte, ed25519.SeedSize)
	copy(seed, "rec15-synthetic-"+kid)
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	ks := bundle.KeySet{Format: bundle.KeysFormat, Keys: []bundle.Key{{KeyID: kid, Identity: "core-execution", PublicKey: hex.EncodeToString(pub), Status: "ACTIVE"}}}
	b := bundle.Bundle{Format: bundle.Format, TenantID: tenantID}
	prev := chain.GenesisHash(tenantID)
	start := time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC)
	for i, s := range specs {
		n := int64(i + 1)
		var payload any
		if s.payload != nil {
			payload = s.payload
		}
		ph, _, err := chain.PayloadHash(payload)
		if err != nil {
			t.Fatal(err)
		}
		ev := chain.Event{TenantID: tenantID, CorrelationID: "corr_abc123", WrittenBy: "core-execution", Actor: "core-execution", EventType: s.typ, ObjectRef: fmt.Sprintf("grt_%04d", n)}
		body := chain.Body(ev, fmt.Sprintf("recev_%026d", n), n, prev, ph, start.Add(time.Duration(n)*time.Minute))
		h, err := chain.Hash(prev, body)
		if err != nil {
			t.Fatal(err)
		}
		bj, _ := json.Marshal(body)
		canon, err := crypto.CanonicalJSON(body)
		if err != nil {
			t.Fatal(err)
		}
		sig := ed25519.Sign(priv, append([]byte(signing.RecordEventTag), canon...))
		var stored *string
		if s.payload != nil {
			pj, _ := json.Marshal(s.payload)
			ps := string(pj)
			stored = &ps
		}
		b.Events = append(b.Events, bundle.Event{Seq: n, EventID: body["event_id"].(string), PrevHash: prev, Hash: h, WrittenBy: "core-execution", Actor: "core-execution", EventType: s.typ,
			ObjectRef: ev.ObjectRef, PayloadHash: ph, CorrelationID: "corr_abc123", SchemaVersion: chain.SchemaVersion, Body: string(bj), Payload: stored, SigKeyID: kid, SigValue: hex.EncodeToString(sig)})
		prev = h
	}
	b.Head = bundle.Head{Seq: int64(len(specs)), Hash: prev}
	bj, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	kj, err := json.Marshal(ks)
	if err != nil {
		t.Fatal(err)
	}
	return b, bj, kj
}

func marshal(t *testing.T, v any) []byte {
	t.Helper()
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func wantFinding(t *testing.T, err error, kind chain.BreakKind, seq int64) {
	t.Helper()
	var e *bundle.Error
	if !errors.As(err, &e) {
		t.Fatalf("err = %v, want a *bundle.Error of kind %s at seq %d", err, kind, seq)
	}
	if e.Kind != kind || e.Seq != seq {
		t.Fatalf("finding = %s at seq %d (%s), want %s at seq %d", e.Kind, e.Seq, e.Detail, kind, seq)
	}
}

// decisionMade is a DECISION_MADE payload: the listed members plus every kind of value SR found getting through (P1 of noema#1167).
func decisionMade() map[string]any {
	return map[string]any{
		"decision_id": "dec_01ARZ3NDEKTSV4RRFFQ69G5FAV", "decision_outcome": "REJECT", "policy_version": "x.policy@3.1", "reason_codes": []any{"EVIDENCE_STALE"},
		"account": "0123456789", "five_digits": "48213", "six_digits": "482137", "seven_digits": "4821379", "json_number": 4821377, "account_number_as_number": 1234567890123,
		"split_by_spaces": "4821 3791 2345", "split_by_dashes": "4821-3791-2345", "name": "Ada Obi", "email": "ada.obi@example.test", "note": "the end user said call 0803 000 0000 back",
		"nested": map[string]any{"iban": "NG000000000000000001", "pin": 90210},
	}
}

var leaks = []string{"0123456789", "48213", "482137", "4821379", "4821377", "1234567890123", "4821 3791 2345", "4821-3791-2345", "Ada Obi", "ada.obi@example.test", "0803 000 0000",
	"NG000000000000000001", "90210"}
var leakKeys = []string{"account", "five_digits", "six_digits", "seven_digits", "json_number", "account_number_as_number", "split_by_spaces", "split_by_dashes", "name", "email", "note",
	"nested", "iban", "pin"}

func TestAMemberNotOnTheAllowlistIsRemovedEntirelyWhateverItHolds(t *testing.T) { // AGENT-13, REQ-AUD-004; SR P1 on noema#1167: 5 to 7 digits, JSON numbers, split digits, names, emails, text
	b, _, _ := signedChain(t, []spec{{"DECISION_MADE", decisionMade()}})
	doc, err := disclosure.Disclose(b)
	if err != nil {
		t.Fatal(err)
	}
	out := string(marshal(t, doc))
	for _, s := range leaks {
		if strings.Contains(out, s) {
			t.Errorf("%q is in the disclosure", s)
		}
	}
	for _, k := range leakKeys {
		if strings.Contains(out, `"`+k+`"`) {
			t.Errorf("the member name %q is in the disclosure", k)
		}
	}
	var p map[string]any
	if err := json.Unmarshal(doc.Events[0].Payload, &p); err != nil {
		t.Fatalf("payload %s: %v", doc.Events[0].Payload, err)
	}
	want := map[string]any{"decision_id": "dec_01ARZ3NDEKTSV4RRFFQ69G5FAV", "decision_outcome": "REJECT", "policy_version": "x.policy@3.1", "reason_codes": []any{"EVIDENCE_STALE"}}
	if !reflect.DeepEqual(p, want) {
		t.Fatalf("payload %v, want exactly the listed members %v", p, want)
	}
}

func TestAListedMemberIsCarriedAsItIsWithNoPatternMatching(t *testing.T) { // A1025: no digit rule, no masking; the allowlist is the only rule
	b, _, _ := signedChain(t, []spec{{"VERDICT", map[string]any{"verdict": "ACHIEVED", "verdict_id": "ver_0123456789", "capability_id": "x.y", "evidence": "0123456789"}}})
	doc, err := disclosure.Disclose(b)
	if err != nil {
		t.Fatal(err)
	}
	got := string(doc.Events[0].Payload)
	if !strings.Contains(got, `"verdict_id":"ver_0123456789"`) || strings.Contains(got, "****") {
		t.Fatalf("a listed value was edited: %s", got)
	}
	if strings.Contains(got, "capability_id") || strings.Contains(got, `"evidence"`) {
		t.Fatalf("an unlisted member stayed: %s", got)
	}
}

func TestAnEventTypeNotOnTheAllowlistLosesItsWholePayload(t *testing.T) { // A1025: any field not on the allowlist is removed entirely
	b, _, _ := signedChain(t, []spec{{"RECEIPT", map[string]any{"execution_state": "APPLIED", "receipt_id": "rcp_0001"}}, {"SECURITY_EVENT", map[string]any{"kind": "INJECTION_DETECTED"}}})
	doc, err := disclosure.Disclose(b)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range doc.Events {
		if string(e.Payload) != "null" || !e.Redacted {
			t.Errorf("seq %d: payload %s redacted %v, want null and redacted", e.Seq, e.Payload, e.Redacted)
		}
	}
}

func TestARedactedPayloadCarriesItsOriginalHashAndNoContent(t *testing.T) { // A1025, INV-21; SR P2 on noema#1167: remove the payload, never edit it into a mismatch
	b, _, _ := signedChain(t, []spec{{"RECEIPT", map[string]any{"execution_state": "APPLIED"}}, {"DECISION_MADE", decisionMade()}})
	doc, err := disclosure.Disclose(b)
	if err != nil {
		t.Fatal(err)
	}
	if string(doc.Events[0].Payload) != "null" || !doc.Events[0].Redacted || doc.Events[0].PayloadHash != b.Events[0].PayloadHash {
		t.Fatalf("event 1: %+v", doc.Events[0])
	}
	if !doc.Events[1].Redacted || doc.Events[1].PayloadHash != b.Events[1].PayloadHash {
		t.Fatalf("event 2 (members dropped, so redacted, with its original hash): %+v", doc.Events[1])
	}
}

func TestAPayloadWhoseEveryMemberIsListedIsNotRedacted(t *testing.T) { // A1025: only what was removed is called redacted
	in := map[string]any{"verdict": "ACHIEVED", "verdict_id": "ver_0001"}
	b, _, _ := signedChain(t, []spec{{"VERDICT", in}, {"RECEIPT", nil}})
	doc, err := disclosure.Disclose(b)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Events[0].Redacted || string(doc.Events[0].Payload) != string(marshal(t, in)) {
		t.Fatalf("a whole payload was marked redacted or changed: %+v", doc.Events[0])
	}
	if doc.Events[1].Redacted || string(doc.Events[1].Payload) != "null" {
		t.Fatalf("an event with no stored payload has nothing redacted: %+v", doc.Events[1])
	}
}

func TestAnEventCarriesOnlyTheNamedFields(t *testing.T) { // A1025: the body, the principal, the object reference, the correlation, the schema version and the signature are removed too
	b, _, _ := signedChain(t, []spec{{"DECISION_MADE", decisionMade()}})
	doc, err := disclosure.Disclose(b)
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(marshal(t, doc), &top); err != nil {
		t.Fatal(err)
	}
	if got := keys(top); !reflect.DeepEqual(got, []string{"events", "format", "head", "signatures", "tenant_id"}) {
		t.Fatalf("document members %v", got)
	}
	var evs []map[string]json.RawMessage
	if err := json.Unmarshal(top["events"], &evs); err != nil {
		t.Fatal(err)
	}
	want := []string{"event_id", "event_type", "hash", "payload", "payload_hash", "prev_hash", "redacted", "seq", "written_by"}
	if got := keys(evs[0]); !reflect.DeepEqual(got, want) {
		t.Fatalf("event members %v, want %v", got, want)
	}
	if doc.Format != disclosure.Format || doc.TenantID != tenantID {
		t.Fatalf("%q %q", doc.Format, doc.TenantID)
	}
}

func keys(m map[string]json.RawMessage) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestTheBundleCarriesTheOriginalEventAndPayloadHashesUnchanged(t *testing.T) { // A1025, INV-21
	b, _, _ := signedChain(t, []spec{{"RECEIPT", map[string]any{"a": "b"}}, {"DECISION_MADE", decisionMade()}, {"VERDICT", map[string]any{"verdict": "UNKNOWN"}}})
	doc, err := disclosure.Disclose(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Events) != len(b.Events) || doc.Head != b.Head {
		t.Fatalf("%d events, head %+v", len(doc.Events), doc.Head)
	}
	for i, e := range doc.Events {
		o := b.Events[i]
		if e.Seq != o.Seq || e.EventID != o.EventID || e.PrevHash != o.PrevHash || e.Hash != o.Hash || e.PayloadHash != o.PayloadHash || e.EventType != o.EventType || e.WrittenBy != o.WrittenBy {
			t.Errorf("event %d changed: %+v from %+v", i+1, e, o)
		}
	}
}

func TestADisclosureDoesNotEditTheBundleItWasGiven(t *testing.T) { // INV-21
	b, _, _ := signedChain(t, []spec{{"DECISION_MADE", decisionMade()}})
	before := string(marshal(t, b))
	if _, err := disclosure.Disclose(b); err != nil {
		t.Fatal(err)
	}
	if string(marshal(t, b)) != before {
		t.Fatal("the input was edited")
	}
}

func TestAPayloadThatIsNotJSONIsRefusedAndOneThatIsNotAnObjectIsRemoved(t *testing.T) { // AGENT-13
	b, _, _ := signedChain(t, []spec{{"VERDICT", map[string]any{"verdict": "ACHIEVED"}}, {"VERDICT", map[string]any{"verdict": "ACHIEVED"}}})
	b.Events[0].Payload = str(`not json 0123456789`)
	if _, err := disclosure.Disclose(b); !errors.Is(err, disclosure.ErrPayload) {
		t.Fatalf("%v", err)
	}
	b.Events[0].Payload = str(`"0123456789"`)
	doc, err := disclosure.Disclose(b)
	if err != nil || string(doc.Events[0].Payload) != "null" || !doc.Events[0].Redacted {
		t.Fatalf("%+v %v", doc.Events, err)
	}
}

func TestTheAllowlistIsDataAndIsTheSmallestDefault(t *testing.T) { // A1025, AGENT-02: the members are enum or typed-ID valued; any addition is a visible change here
	want := map[string][]string{
		"DECISION_MADE": {"decision_id", "decision_outcome", "policy_version", "reason_codes"},
		"VERDICT":       {"verdict", "verdict_id"},
	}
	got := disclosure.Allowlist()
	for _, m := range got {
		sort.Strings(m)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("allowlist %v, want %v", got, want)
	}
	got["VERDICT"][0] = "tampered"
	delete(got, "DECISION_MADE")
	if again := disclosure.Allowlist(); len(again) != 2 || again["VERDICT"][0] == "tampered" {
		t.Fatal("Allowlist hands out its own storage")
	}
	known := map[string]bool{}
	for _, et := range chain.EventTypes() {
		known[et] = true
	}
	for et := range want {
		if !known[et] {
			t.Errorf("%s is not a Record event type", et)
		}
	}
}

// --- SR P2 on noema#1167: a range can be silently short.

func TestARangeWithAnEventMissingAnywhereIsRefusedAsShort(t *testing.T) { // REQ-AUD-004, INV-21: exactly to-from+1 events, the first is from, the last is to
	full := chainOf(8, plain)
	relink := func(b bundle.Bundle) bundle.Bundle { // a bundle that dropped events and re-linked the neighbours, so its links look fine
		for i := 1; i < len(b.Events); i++ {
			b.Events[i].PrevHash = b.Events[i-1].Hash
		}
		return b
	}
	without := func(seqs ...int64) bundle.Bundle {
		b := full
		b.Events = nil
		for _, e := range full.Events {
			drop := false
			for _, s := range seqs {
				drop = drop || e.Seq == s
			}
			if !drop {
				b.Events = append(b.Events, e)
			}
		}
		return relink(b)
	}
	headless := without(8)
	headless.Head = full.Head // the head still says 8: event 8 was dropped from the list
	dup := full
	dup.Events = append(append([]bundle.Event{}, full.Events[:3]...), full.Events[2:]...) // 1,2,3,3,4,...
	stood := full                                                                         // event 3 listed twice where event 4 should be: the count is right, the sequence is not
	stood.Events = append(append(append([]bundle.Event{}, full.Events[:3]...), full.Events[2]), full.Events[4:]...)
	stood = relink(stood)
	for name, c := range map[string]struct {
		b        bundle.Bundle
		from, to int64
	}{
		"a duplicate stands in for a missing one": {stood, 2, 5},
		"missing in the middle":                   {without(4), 2, 6},
		"missing at the start":                    {without(2), 2, 5},
		"missing at the end":                      {without(5), 3, 5},
		"missing at the tail":                     {headless, 6, 8},
		"duplicated":                              {dup, 2, 5},
	} {
		if _, err := disclosure.SelectRange(c.b, c.from, c.to); !errors.Is(err, disclosure.ErrShort) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAFullRangeHasExactlyItsEventsFirstFromLastTo(t *testing.T) { // REQ-AUD-004
	for _, r := range [][2]int64{{1, 1}, {1, 6}, {3, 3}, {4, 6}} {
		got, err := disclosure.SelectRange(chainOf(6, plain), r[0], r[1])
		if err != nil || int64(len(got.Events)) != r[1]-r[0]+1 || got.Events[0].Seq != r[0] || got.Events[len(got.Events)-1].Seq != r[1] {
			t.Fatalf("%v: %d events %v", r, len(got.Events), err)
		}
		for i, e := range got.Events {
			if e.Seq != r[0]+int64(i) {
				t.Fatalf("%v: position %d holds seq %d", r, i, e.Seq)
			}
		}
	}
}

// --- A1025: the offline verifier checks the chain over the carried hashes and says what it cannot verify.

func cutAndMarshal(t *testing.T, specs []spec, from, to int64) (disclosure.Document, []byte) {
	t.Helper()
	_, bj, kj := signedChain(t, specs)
	doc, err := disclosure.Cut(bj, kj, from, to)
	if err != nil {
		t.Fatalf("cut: %v", err)
	}
	return doc, marshal(t, doc)
}

var mixed = []spec{
	{"INPUT_RECEIVED", map[string]any{"request_id": "req_0001"}},
	{"POLICY_EVALUATED", nil},
	{"DECISION_MADE", decisionMade()},
	{"VERDICT", map[string]any{"verdict": "ACHIEVED", "verdict_id": "ver_0001"}},
	{"RECEIPT", map[string]any{"execution_state": "APPLIED"}},
	{"VERDICT", map[string]any{"verdict": "UNKNOWN", "verdict_id": "ver_0002", "note": "free text"}},
}

func TestTheVerifierChecksTheChainOverTheCarriedHashes(t *testing.T) { // A1025, INV-21, INV-11
	doc, dj := cutAndMarshal(t, mixed, 1, 6)
	res, err := disclosure.Verify(dj)
	if err != nil {
		t.Fatal(err)
	}
	if res.TenantID != tenantID || res.Events != 6 || res.From != 1 || res.To != 6 || !res.FromGenesis || res.HeadHash != doc.Head.Hash {
		t.Fatalf("%+v", res)
	}
}

func TestTheVerifierReportsRedactedPayloadsAsHashCarriedContentNotVerifiable(t *testing.T) { // A1025
	_, dj := cutAndMarshal(t, mixed, 1, 6)
	res, err := disclosure.Verify(dj)
	if err != nil {
		t.Fatal(err)
	}
	const redacted = "redacted: hash carried, content not verifiable"
	if disclosure.ContentRedacted != redacted {
		t.Fatalf("the words are %q", disclosure.ContentRedacted)
	}
	want := map[int64]string{1: redacted, 2: disclosure.ContentNone, 3: redacted, 4: disclosure.ContentVerified, 5: redacted, 6: redacted}
	got := map[int64]string{}
	for _, p := range res.Payloads {
		got[p.Seq] = p.State
	}
	if !reflect.DeepEqual(got, want) || res.Redacted != 4 {
		t.Fatalf("payload states %v, redacted %d; want %v and 4", got, res.Redacted, want)
	}
}

func TestTheResultSaysTheAttestationWasNotChecked(t *testing.T) { // A1025: no signed attestation by core-record exists as a contract yet; the verifier says what it did not check
	_, dj := cutAndMarshal(t, mixed, 1, 6)
	res, err := disclosure.Verify(dj)
	if err != nil || res.Attestation != disclosure.AttestationNotChecked || disclosure.AttestationNotChecked != "NOT_CHECKED" {
		t.Fatalf("%+v %v", res, err)
	}
}

// The output itself says that the signatures are unchecked (A1753; the review of noema#1551), so a reader with no verifier sees it; a document that says nothing, or claims a check it cannot
// show, is refused.
func TestTheDocumentSaysItsSignaturesAreNotCheckedAndNoOtherWordIsAccepted(t *testing.T) { // A1753, REQ-AUD-004
	doc, dj := cutAndMarshal(t, mixed, 1, 6)
	if doc.Signatures != "NOT_CHECKED" || !strings.Contains(string(dj), `"signatures":"NOT_CHECKED"`) {
		t.Errorf("the document says %q of its signatures; want NOT_CHECKED", doc.Signatures)
	}
	if res, err := disclosure.Verify(dj); err != nil || res.Signatures != "NOT_CHECKED" {
		t.Errorf("the result says %q, %v; want NOT_CHECKED", res.Signatures, err)
	}
	for _, word := range []any{nil, "", "CHECKED", "not_checked"} {
		var d map[string]any
		if err := json.Unmarshal(dj, &d); err != nil {
			t.Fatal(err)
		}
		d["signatures"] = word
		if word == nil {
			delete(d, "signatures")
		}
		_, err := disclosure.Verify(marshal(t, d))
		wantFinding(t, err, bundle.KindFormat, 0)
	}
}

func TestARangeThatStartsAfterSequence1VerifiesItsLinksAndIsNotTiedToGenesis(t *testing.T) { // SR P2 on noema#1167: bundle.Verify wants a chain from sequence 1; this says so
	_, dj := cutAndMarshal(t, mixed, 3, 5)
	res, err := disclosure.Verify(dj)
	if err != nil {
		t.Fatal(err)
	}
	if res.From != 3 || res.To != 5 || res.Events != 3 || res.FromGenesis {
		t.Fatalf("%+v", res)
	}
}

func TestACarriedHashThatIsChangedIsAFindingAtTheEvent(t *testing.T) { // INV-21, INV-11
	_, dj := cutAndMarshal(t, mixed, 1, 6)
	edit := func(f func(d map[string]any, evs []any)) []byte {
		var d map[string]any
		if err := json.Unmarshal(dj, &d); err != nil {
			t.Fatal(err)
		}
		f(d, d["events"].([]any))
		return marshal(t, d)
	}
	h := "sha256:" + strings.Repeat("a", 64)
	cases := []struct {
		name string
		doc  []byte
		kind chain.BreakKind
		seq  int64
	}{
		{"prev_hash", edit(func(_ map[string]any, e []any) { e[3].(map[string]any)["prev_hash"] = h }), chain.BreakPrevHash, 4},
		{"first prev_hash is not genesis", edit(func(_ map[string]any, e []any) { e[0].(map[string]any)["prev_hash"] = h }), chain.BreakPrevHash, 1},
		{"seq gap", edit(func(_ map[string]any, e []any) { e[4].(map[string]any)["seq"] = 9 }), chain.BreakSeqGap, 9},
		{"intact payload no longer matches its hash", edit(func(_ map[string]any, e []any) {
			e[3].(map[string]any)["payload"] = map[string]any{"verdict": "NOT_ACHIEVED", "verdict_id": "ver_0001"}
		}), chain.BreakPayloadHash, 4},
	}
	for _, c := range cases {
		_, err := disclosure.Verify(c.doc)
		wantFinding(t, err, c.kind, c.seq)
	}
	// the head must be the newest event
	bad := edit(func(d map[string]any, _ []any) { d["head"] = map[string]any{"seq": 6, "hash": h} })
	var e *bundle.Error
	if _, err := disclosure.Verify(bad); !errors.As(err, &e) || e.Kind != bundle.KindHead {
		t.Fatalf("head: %v", err)
	}
}

func TestADocumentWithAMemberTheFormatDoesNotDefineIsRefused(t *testing.T) { // A1025: the verifier enforces the allowlist shape; nothing rides along
	_, dj := cutAndMarshal(t, mixed, 1, 6)
	for name, f := range map[string]func(d map[string]any){
		"event body":      func(d map[string]any) { d["events"].([]any)[0].(map[string]any)["body"] = "{}" },
		"event actor":     func(d map[string]any) { d["events"].([]any)[0].(map[string]any)["actor"] = "enduser:usr_88213" },
		"document member": func(d map[string]any) { d["note"] = "Ada Obi" },
	} {
		var d map[string]any
		if err := json.Unmarshal(dj, &d); err != nil {
			t.Fatal(err)
		}
		f(d)
		_, err := disclosure.Verify(marshal(t, d))
		var e *bundle.Error
		if !errors.As(err, &e) || e.Kind != bundle.KindFormat {
			t.Errorf("%s: %v", name, err)
		}
	}
	d := map[string]any{}
	_ = json.Unmarshal(dj, &d)
	d["format"] = bundle.Format // a record bundle is not a disclosure
	var e *bundle.Error
	if _, err := disclosure.Verify(marshal(t, d)); !errors.As(err, &e) || e.Kind != bundle.KindFormat {
		t.Fatalf("format: %v", err)
	}
}

func TestABundleThatDoesNotVerifyIsNeverCut(t *testing.T) { // A1025, INV-11: the chain is verified before redaction; a bundle that fails yields no disclosure
	b, _, kj := signedChain(t, mixed)
	b.Events[2].Payload = str(`{"decision_id":"dec_forged"}`) // a stored payload that no longer matches payload_hash
	doc, err := disclosure.Cut(marshal(t, b), kj, 1, 6)
	var e *bundle.Error
	if !errors.As(err, &e) || e.Kind != chain.BreakPayloadHash || len(doc.Events) != 0 {
		t.Fatalf("%v %+v", err, doc)
	}
	_, bj, kj := signedChain(t, mixed)
	if _, err := disclosure.Cut(bj, []byte(`{"format":"noema/record-keys/v1","keys":[]}`), 1, 6); err == nil {
		t.Fatal("a bundle was cut without its signatures verifying")
	}
	if _, err := disclosure.Cut(bj, kj, 4, 9); !errors.Is(err, disclosure.ErrRange) {
		t.Fatalf("range past the head: %v", err)
	}
}

func TestAHashThatIsNotAHashIsRefusedSoNothingRidesInIt(t *testing.T) { // A1025, AGENT-13: a carried hash is exactly sha256: and 64 hex characters, never free text
	_, dj := cutAndMarshal(t, mixed, 1, 6)
	for _, member := range []string{"hash", "prev_hash", "payload_hash"} {
		var d map[string]any
		if err := json.Unmarshal(dj, &d); err != nil {
			t.Fatal(err)
		}
		d["events"].([]any)[2].(map[string]any)[member] = "Ada Obi 0123456789"
		var e *bundle.Error
		if _, err := disclosure.Verify(marshal(t, d)); !errors.As(err, &e) || e.Kind != bundle.KindFormat || e.Seq != 3 {
			t.Errorf("%s: %v", member, err)
		}
	}
}
