package recorder_test

// SEC-24 slice A2130 (A2016; REQ-TRU-001, REQ-SEC-005; INV-03, INV-21, EC-E16; SoT §47.4; AGENT-15; SYNTHETIC data, AGENT-25): the Writer signs the Decision Record in the form of the ACTIVE signer. With
// Trust's managed signer the record is a decision-record.v4, signed in the digest form, stored, verified and replayed as such; with the key files it is the v2 record it has always been. A stored record
// of either major is returned by a retry whichever signer is active now.

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/grants/granttest"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

func TestTheRecordOfAManagedWriterIsAV4RecordThatVerifiesAndIsStored(t *testing.T) {
	w, m := managedWorld(t, "record")
	b := evaluated(t)
	res, err := w.write(t, request(t, decision(t, decide.Allow, b), b, step(t)), true)
	if err != nil {
		t.Fatal(err)
	}
	if res.RecordV4 == nil || res.Record.DecisionId != "" {
		t.Fatalf("the result holds the v2 record %q and the v4 record %v; want the v4 record only", res.Record.DecisionId, res.RecordV4)
	}
	rec := *res.RecordV4
	if rec.SchemaVersion != "4.0" || rec.Sig.KeyId != "trust.ed25519.3" || res.DecisionID() != string(rec.DecisionId) || res.DecisionID() == "" {
		t.Fatalf("version %q key %q decision %q / %q", rec.SchemaVersion, rec.Sig.KeyId, rec.DecisionId, res.DecisionID())
	}
	if err := m.V.VerifyRecordV4(rec); err != nil {
		t.Fatalf("the record does not verify: %v", err)
	}
	var schema, key, value string
	if err := w.admin.QueryRow(ctx(t), `SELECT json ->> 'schema_version', sig_key_id, sig_value FROM decision_record WHERE decision_id = $1`, string(rec.DecisionId)).Scan(&schema, &key, &value); err != nil {
		t.Fatal(err)
	}
	if schema != "4.0" || key != rec.Sig.KeyId || value != rec.Sig.Value {
		t.Fatalf("stored as %q %q %q", schema, key, value)
	}
	if m.Service.LargestMessage() > 4096 {
		t.Fatalf("the key service saw a message of %d bytes", m.Service.LargestMessage())
	}
	// the key-file writer still writes the v2 record, and the result says so
	w2 := newWorld(t)
	r2, err := w2.write(t, request(t, decision(t, decide.Allow, b), b, step(t)), true)
	if err != nil || r2.RecordV4 != nil || r2.Record.DecisionId == "" || r2.DecisionID() != string(r2.Record.DecisionId) {
		t.Fatalf("the key-file writer: %+v %v", r2, err)
	}
}

func TestARetryOfAStoredV4RecordReturnsItAndAChangedDecisionIsAConflict(t *testing.T) {
	w, m := managedWorld(t, "record retry")
	b := evaluated(t)
	r := request(t, decision(t, decide.Allow, b), b, threeSteps(t)...)
	first, err := w.write(t, r, true)
	if err != nil {
		t.Fatal(err)
	}
	signed := len(m.Service.Requests())
	again, err := w.write(t, r, true)
	if err != nil || again.RecordV4 == nil || again.RecordV4.DecisionId != first.RecordV4.DecisionId || again.RecordV4.Sig != first.RecordV4.Sig || len(again.GrantsV3) != 3 {
		t.Fatalf("a retry did not return the stored v4 decision: %+v %v", again, err)
	}
	if got := len(m.Service.Requests()); got != signed {
		t.Fatalf("a retry of a stored decision asked the key service to sign (%d, was %d)", got, signed)
	}
	// another outcome for the same input is a conflict, read against the stored v4 record
	if _, err := w.write(t, request(t, decision(t, decide.Reject, b), b), true); !errors.Is(err, recorder.ErrDecisionConflict) {
		t.Fatalf("another outcome for a stored input: %v", err)
	}
}

func TestAStoredRecordOfEitherMajorIsReturnedWhicheverSignerIsActiveNow(t *testing.T) {
	b := evaluated(t)
	w := newWorld(t) // stored under the key files: a v2 record
	m := granttest.NewManaged(t, "record mixed")
	r := request(t, decision(t, decide.Allow, b), b, step(t))
	old, err := w.write(t, r, true)
	if err != nil || old.RecordV4 != nil || old.Record.DecisionId == "" {
		t.Fatalf("%+v %v", old, err)
	}
	swapSigner(t, w, m.Signer)
	back, err := w.write(t, r, true)
	if err != nil || back.RecordV4 != nil || back.Record.DecisionId != old.Record.DecisionId || back.Record.Sig != old.Record.Sig || len(back.Grants) != 1 {
		t.Fatalf("the stored v2 record was not returned as stored under the managed signer: %+v %v", back, err)
	}
	if n := len(m.Service.Requests()); n != 0 {
		t.Fatalf("a retry asked the key service to sign %d times", n)
	}
	w2, m2 := managedWorld(t, "record mixed 2") // stored under the managed signer: a v4 record, read while the key files are active
	stored, err := w2.write(t, request(t, decision(t, decide.Allow, b), b, step(t)), true)
	if err != nil || stored.RecordV4 == nil {
		t.Fatalf("%+v %v", stored, err)
	}
	swapSigner(t, w2, w2.keys)
	again, err := w2.write(t, request(t, decision(t, decide.Allow, b), b, step(t)), true)
	if err != nil || again.RecordV4 == nil || again.RecordV4.Sig != stored.RecordV4.Sig || again.Record.DecisionId != "" || len(again.GrantsV3) != 1 {
		t.Fatalf("the stored v4 record was not returned as stored under the key files: %+v %v", again, err)
	}
	if err := m2.V.VerifyRecordV4(*again.RecordV4); err != nil {
		t.Fatalf("a replayed v4 record does not verify: %v", err)
	}
}

// A2016: a record over the limit of the key service is written, signed and stored in the digest form.
func TestAnOversizeRecordIsWrittenThroughTheManagedSigner(t *testing.T) {
	w, m := managedWorld(t, "record oversize")
	bb, err := decide.NewBasisBuilder("fin.pack@1.0.0", epoch.Unix())
	if err != nil {
		t.Fatal(err)
	}
	var fresh []decide.Freshness
	for i := 0; i < 90; i++ {
		f := freshness()
		f.EvidenceID = fmt.Sprintf("ev_%d", i)
		fresh = append(fresh, f)
	}
	if err := bb.RecordEvidence("evs_01ABC", fresh); err != nil {
		t.Fatal(err)
	}
	if err := bb.RecordPolicy([]decide.PolicyRuleVersion{{RuleID: "fin.pol.default.permit_case_writes", PolicyID: "fin.pol", Version: "3.1"}}); err != nil {
		t.Fatal(err)
	}
	res, err := w.write(t, request(t, decision(t, decide.Allow, bb), bb, step(t)), true)
	if err != nil || res.RecordV4 == nil || res.RecordV4.EvidenceFreshness == nil || len(*res.RecordV4.EvidenceFreshness) != 90 {
		t.Fatalf("%+v %v", res, err)
	}
	if err := m.V.VerifyRecordV4(*res.RecordV4); err != nil {
		t.Fatal(err)
	}
	if m.Service.LargestMessage() > 4096 {
		t.Fatalf("the key service saw a message of %d bytes", m.Service.LargestMessage())
	}
	// the full form of the same record is not signable by the managed signer
	if _, err := grants.SignRecordV2(ctx(t), m.Signer, mustV2Of(t, *res.RecordV4)); err == nil {
		t.Fatal("the full form of an oversize record was signed by a managed signer")
	}
}

// mustV2Of is the v2 form of a v4 record: the same members under major 2, for the test that asks the managed signer to sign the full form.
func mustV2Of(t *testing.T, r contracts.DecisionRecordV4) contracts.DecisionRecordV2 {
	t.Helper()
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	m["schema_version"] = "2.0"
	raw, _ = json.Marshal(m)
	var out contracts.DecisionRecordV2
	if err := out.UnmarshalJSON(raw); err != nil {
		t.Fatal(err)
	}
	return out
}
