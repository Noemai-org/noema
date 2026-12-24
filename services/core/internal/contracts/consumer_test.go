package contracts_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields/fieldstest"
)

// CON-03, REQ-API-001, REQ-TST-003, NEU-03: the consumer-driven contract between the model service and the core, on the candidate-read
// API (REQ-CTX-006), at candidates-request.v2 and candidates-response.v3 (the v1 pair is no longer sent or read). Both sides use the one SYNTHETIC test pack of
// platform/candidatefields/fieldstest, whose bytes are recorded as data in tools/codegen/consumer/test-pack.json, the file the Python side reads. Two recordings in tools/codegen/consumer/ hold the evidence:
//
//	model-candidates-request.json   written by the model service's real client (services/model/tests/test_contracts_consumer.py)
//	core-candidates-response.json   written here, from the core's generated types
//
// The Go side decodes the first with its generated type; the Python side parses the second with the real client. A change to
// either side that the other cannot read fails the other's test.

var update = flag.Bool("update", false, "rewrite tools/codegen/consumer/core-candidates-response.json")

var recordings = filepath.Join("..", "..", "..", "..", "tools", "codegen", "consumer")

const (
	tenant      = "ten_synth01"
	correlation = "corr_consumer01"
)

// CON-03, NEU-03: the pack the core's tests use and the pack the model service's consumer test reads are one document.
func TestTheTestPackTheModelServiceReadsIsTheOneTheCoreUses(t *testing.T) {
	recorded, err := os.ReadFile(filepath.Join(recordings, "test-pack.json"))
	if err != nil {
		t.Fatal(err)
	}
	var a, b any
	if err := json.Unmarshal(recorded, &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(fieldstest.Pack), &b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("tools/codegen/consumer/test-pack.json differs from fieldstest.Pack; the two sides of the contract no longer share one pack")
	}
}

func TestTheRequestTheModelServiceSendsDecodesIntoTheGeneratedType(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(recordings, "model-candidates-request.json"))
	if err != nil {
		t.Fatal(err)
	}
	var req contracts.CandidatesRequestV2
	if err := json.Unmarshal(raw, &req); err != nil {
		t.Fatalf("the core cannot read the request the model service sends: %v", err)
	}
	if req.TenantId != tenant || req.CorrelationId != correlation || req.PrincipalRef != "usr_synth014" || req.ResourceKind != "test.item" {
		t.Fatalf("decoded the wrong request: %+v", req)
	}
	out, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(generic(t, raw), generic(t, out)) {
		t.Fatalf("decoding and encoding the request changed it:\n in:  %s\n out: %s", compact(raw), out)
	}
	// The same request with a member the contract does not have is refused (the model service must never send one).
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	m["principal_name"] = json.RawMessage(`"x"`)
	extra, _ := json.Marshal(m)
	if err := json.Unmarshal(extra, new(contracts.CandidatesRequestV2)); err == nil {
		t.Fatal("a request with an unknown member was accepted")
	}
}

func text(key, value string) contracts.CandidatesResponseV3Attribute {
	raw, _ := json.Marshal(value)
	return contracts.CandidatesResponseV3Attribute{Key: contracts.CandidatesResponseV3Key(key), ValueType: contracts.CandidatesResponseV3AttributeValueTypeSTRING, Value: raw}
}

// candidate is a candidate of the test pack's table: its quantity in the pack's first unit, its fields by the pack's keys, and the share of the name feature.
func candidate(id, ref string, amount, share int64, at, direction, ordinal string) contracts.CandidatesResponseV3Candidate {
	unit := fieldstest.Table().Units()[0]
	attrUnit := contracts.CandidatesResponseV3AttributeUnit(unit)
	scores := map[string]contracts.CandidatesResponseV3Share{fieldstest.MatchFeature: {Numerator: share, Denominator: 1}}
	return contracts.CandidatesResponseV3Candidate{
		CandidateId: id, ResourceRef: contracts.CommonV1ResourceRef(ref), OccurredAt: contracts.CommonV1Timestamp(at),
		Attributes: []contracts.CandidatesResponseV3Attribute{
			{Key: "amount_minor", ValueType: contracts.CandidatesResponseV3AttributeValueTypeINTEGER, Value: contracts.CandidatesResponseV3AttributeValue(strconv.FormatInt(amount, 10)), Unit: &attrUnit},
			text("currency", unit), text("direction", direction), text("account_last4", "6789"), text("counterparty_ordinal", ordinal),
		},
		FeatureScores: &scores,
	}
}

// The core builds its answer from the generated types, newest first as the contract requires.
func coreResponse() contracts.CandidatesResponseV3 {
	return contracts.CandidatesResponseV3{
		SchemaVersion: "3.0", TenantId: tenant, CorrelationId: correlation,
		Candidates: []contracts.CandidatesResponseV3Candidate{
			candidate("cand_synth02", "test.item:TX0002", 200000, 1, "2026-11-02T10:15:00Z", "OUTGOING", "1"),
			candidate("cand_synth01", "test.item:TX0001", 150000, 0, "2026-11-01T09:00:00Z", "INCOMING", "2"),
		},
	}
}

func TestTheResponseTheCoreSendsIsTheRecordedOneTheModelServiceReads(t *testing.T) {
	raw, err := json.Marshal(coreResponse())
	if err != nil {
		t.Fatal(err)
	}
	var indented bytes.Buffer
	if err := json.Indent(&indented, mustSorted(t, raw), "", " "); err != nil {
		t.Fatal(err)
	}
	indented.WriteByte('\n')
	path := filepath.Join(recordings, "core-candidates-response.json")
	if *update {
		if err := os.WriteFile(path, indented.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	recorded, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the recording (run with -update to create it): %v", err)
	}
	if !reflect.DeepEqual(generic(t, recorded), generic(t, raw)) {
		t.Fatalf("the core's response is no longer the recording the model service's test reads; run with -update and review the diff:\n recorded: %s\n now:      %s", compact(recorded), raw)
	}
	// And it is valid under the generated type, and every candidate of it fits the test pack's table the core fills.
	var back contracts.CandidatesResponseV3
	if err := json.Unmarshal(recorded, &back); err != nil {
		t.Fatal(err)
	}
	for _, c := range back.Candidates {
		if !fieldstest.Table().Check(c) {
			t.Fatalf("a recorded candidate does not fit the test pack's table")
		}
	}
}

// mustSorted returns the document with object members in sorted order, so the recording does not depend on struct field order.
func mustSorted(t *testing.T, raw []byte) []byte {
	t.Helper()
	out, err := json.Marshal(generic(t, raw))
	if err != nil {
		t.Fatal(err)
	}
	return out
}
