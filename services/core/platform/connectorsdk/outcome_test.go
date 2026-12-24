package connectorsdk_test

// CON-13 (REQ-CAP-007, REQ-EXE-010; INV-07, INV-37, AGENT-07, AGENT-21): the SDK reads an apply answer strictly. Nothing but a well-formed APPLIED or DUPLICATE with an effect is a claim of
// an effect, and anything it cannot read is an unknown outcome, never a success and never a refusal. SYNTHETIC.

import (
	"encoding/json"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	sdk "github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

var effect = contracts.ActionConnectorV1Effect{Command: "x.cmd.apply_change", EffectRef: "store:7:tx:9", AppliedAt: "2026-12-05T12:00:00Z"}

func TestClassifyReadsEachResultOfTheContract(t *testing.T) { // REQ-CAP-007
	for _, c := range []struct {
		name string
		raw  contracts.ActionConnectorV1ApplyResponse
		want sdk.Class
	}{
		{"applied", sdk.Applied(effect), sdk.ClassApplied},
		{"duplicate", sdk.Duplicate(effect), sdk.ClassDuplicate},
		{"version conflict", sdk.VersionConflict("v2"), sdk.ClassVersionConflict},
		{"refused", sdk.Refused("TENANT_MISMATCH"), sdk.ClassRefused},
		{"unknown", sdk.Unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassTIMEOUT), sdk.ClassUnknown},
	} {
		if got := sdk.Classify(c.raw).Class; got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
	o := sdk.Classify(sdk.Applied(effect))
	if o.Effect != effect {
		t.Errorf("the effect must be carried as given: %+v", o.Effect)
	}
	if got := sdk.Classify(sdk.Refused("TENANT_MISMATCH")).Code; got != "TENANT_MISMATCH" {
		t.Errorf("code %q", got)
	}
	if got := sdk.Classify(sdk.Unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassSILENCE)).Transport; got != contracts.ActionConnectorV1ApplyResponseOption5TransportClassSILENCE {
		t.Errorf("transport class %q", got)
	}
}

func TestClassifyNeverReadsAnUnreadableAnswerAsASuccessOrARefusal(t *testing.T) { // INV-07, AGENT-21
	good := string(sdk.Applied(effect))
	for name, raw := range map[string]string{
		"empty":                    ``,
		"null":                     `null`,
		"not json":                 `<html>200 OK</html>`,
		"truncated":                good[:len(good)/2],
		"a string":                 `"APPLIED"`,
		"no effect":                `{"schema_version":"1.0","operation":"apply","kind":"response","result":"APPLIED"}`,
		"unknown result":           `{"schema_version":"1.0","operation":"apply","kind":"response","result":"PARTIALLY_APPLIED"}`,
		"an extra member":          `{"schema_version":"1.0","operation":"apply","kind":"response","result":"REFUSED","code":"X_Y","detail":"secret"}`,
		"another operation":        `{"schema_version":"1.0","operation":"find_effect","kind":"response","result":"NOT_YET_KNOWN"}`,
		"a request":                `{"schema_version":"1.0","operation":"apply","kind":"request","result":"APPLIED","effect":{"command":"x.c","effect_ref":"a:1","applied_at":"2026-12-05T12:00:00Z"}}`,
		"another major version":    `{"schema_version":"2.0","operation":"apply","kind":"response","result":"APPLIED","effect":{"command":"x.c","effect_ref":"a:1","applied_at":"2026-12-05T12:00:00Z"}}`,
		"an effect with no ref":    `{"schema_version":"1.0","operation":"apply","kind":"response","result":"APPLIED","effect":{"command":"x.c","effect_ref":"","applied_at":"2026-12-05T12:00:00Z"}}`,
		"an effect with a bad ref": `{"schema_version":"1.0","operation":"apply","kind":"response","result":"APPLIED","effect":{"command":"x.c","effect_ref":"a b","applied_at":"2026-12-05T12:00:00Z"}}`,
		"an effect not in UTC":     `{"schema_version":"1.0","operation":"apply","kind":"response","result":"APPLIED","effect":{"command":"x.c","effect_ref":"a:1","applied_at":"2026-12-05T12:00:00+01:00"}}`,
		"a bad refusal code":       `{"schema_version":"1.0","operation":"apply","kind":"response","result":"REFUSED","code":"nope"}`,
		"a bad transport class":    `{"schema_version":"1.0","operation":"apply","kind":"response","result":"TRANSPORT_UNKNOWN","transport_class":"FINE"}`,
		"a success flag":           `{"success":true}`,
	} {
		o := sdk.Classify(contracts.ActionConnectorV1ApplyResponse(raw))
		if o.Class != sdk.ClassUnknown || o.Transport != contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE {
			t.Errorf("%s: got %+v, want an unknown outcome, UNPARSEABLE", name, o)
		}
		if o.EffectClaimed() || o.Definite() {
			t.Errorf("%s: an unreadable answer is neither a claimed effect nor definite", name)
		}
	}
}

func TestBuildersNeverInventASuccess(t *testing.T) { // AGENT-21
	bad := []contracts.ActionConnectorV1Effect{
		{},
		{Command: "x.cmd.apply_change", EffectRef: "", AppliedAt: "2026-12-05T12:00:00Z"},
		{Command: "Bad Command", EffectRef: "a:1", AppliedAt: "2026-12-05T12:00:00Z"},
		{Command: "x.cmd.apply_change", EffectRef: "a:1", AppliedAt: "yesterday"},
	}
	for i, e := range bad {
		if got := sdk.Classify(sdk.Applied(e)); got.Class != sdk.ClassUnknown {
			t.Errorf("Applied(bad %d) is %s: a malformed effect is never a success", i, got.Class)
		}
		if got := sdk.Classify(sdk.Duplicate(e)); got.Class != sdk.ClassUnknown {
			t.Errorf("Duplicate(bad %d) is %s", i, got.Class)
		}
	}
	if got := sdk.Classify(sdk.Refused("not a code")); got.Class != sdk.ClassRefused || got.Code != "REFUSAL_CODE_INVALID" {
		t.Errorf("an invalid code is replaced by a valid one, still a refusal: %+v", got)
	}
	if got := sdk.Classify(sdk.VersionConflict("")); got.Class != sdk.ClassUnknown {
		t.Errorf("a conflict with no current version is unreadable, got %s", got.Class)
	}
	if got := sdk.Classify(sdk.Unknown("MADE_UP")); got.Transport != contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE {
		t.Errorf("a made-up transport class is UNPARSEABLE, got %q", got.Transport)
	}
}

func TestOnlyARefusalOrAVersionConflictIsDefinite(t *testing.T) { // INV-07
	for _, c := range []struct {
		raw        contracts.ActionConnectorV1ApplyResponse
		definite   bool
		claimsEffe bool
	}{
		{sdk.Applied(effect), false, true},
		{sdk.Duplicate(effect), false, true},
		{sdk.VersionConflict("v9"), true, false},
		{sdk.Refused("TARGET_REFUSED"), true, false},
		{sdk.Unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassSERVERERROR), false, false},
	} {
		o := sdk.Classify(c.raw)
		if o.Definite() != c.definite || o.EffectClaimed() != c.claimsEffe {
			t.Errorf("%s: definite=%v claims=%v", o.Class, o.Definite(), o.EffectClaimed())
		}
	}
}

func TestFindEffectAnswersRoundTrip(t *testing.T) { // INV-37
	if got := sdk.ClassifyFind(sdk.Found(effect)); got.Kind != sdk.FindFound || got.Effect != effect {
		t.Errorf("found: %+v", got)
	}
	if got := sdk.ClassifyFind(sdk.NotYetKnown()); got.Kind != sdk.FindNotYetKnown {
		t.Errorf("not yet known: %+v", got)
	}
	at := mustTime(t, "2026-12-05T12:00:00Z")
	if got := sdk.ClassifyFind(sdk.AbsentAuthoritative(at)); got.Kind != sdk.FindAbsent || !got.AsOf.Equal(at) {
		t.Errorf("absent: %+v", got)
	}
	for _, raw := range []string{``, `null`, `{}`, `{"result":"FOUND"}`, `{"schema_version":"1.0","operation":"find_effect","kind":"response","result":"GONE"}`, `<html/>`,
		`{"schema_version":"1.0","operation":"find_effect","kind":"response","result":"ABSENT_AUTHORITATIVE"}`} {
		if got := sdk.ClassifyFind(contracts.ActionConnectorV1FindEffectResponse(raw)); got.Kind != sdk.FindNotYetKnown {
			t.Errorf("%q: unreadable is NOT_YET_KNOWN, never absence, got %v", raw, got.Kind)
		}
	}
	if !json.Valid(sdk.NotYetKnown()) {
		t.Error("NotYetKnown must be JSON")
	}
}

func TestAnAnswerOfAnotherMajorVersionIsUnreadableWhateverItsResult(t *testing.T) { // versioned contracts: a new major is another contract
	for _, raw := range []string{
		`{"schema_version":"2.0","operation":"apply","kind":"response","result":"REFUSED","code":"TENANT_MISMATCH"}`,
		`{"schema_version":"2.0","operation":"apply","kind":"response","result":"VERSION_CONFLICT","current_version":"v2"}`,
		`{"schema_version":"2.0","operation":"apply","kind":"response","result":"TRANSPORT_UNKNOWN","transport_class":"TIMEOUT"}`,
		`{"schema_version":"2.0","operation":"apply","kind":"response","result":"DUPLICATE","existing":{"command":"x.c","effect_ref":"a:1","applied_at":"2026-12-05T12:00:00Z"}}`,
		`{"schema_version":"1","operation":"apply","kind":"response","result":"REFUSED","code":"TENANT_MISMATCH"}`,
		`{"schema_version":"1.x","operation":"apply","kind":"response","result":"REFUSED","code":"TENANT_MISMATCH"}`,
	} {
		if o := sdk.Classify(contracts.ActionConnectorV1ApplyResponse(raw)); o.Class != sdk.ClassUnknown || o.Transport != contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE {
			t.Errorf("%s: %+v", raw, o)
		}
	}
	// A later minor of major 1 is the same contract.
	if o := sdk.Classify(contracts.ActionConnectorV1ApplyResponse(`{"schema_version":"1.7","operation":"apply","kind":"response","result":"REFUSED","code":"TENANT_MISMATCH"}`)); o.Class != sdk.ClassRefused {
		t.Errorf("%+v", o)
	}
	for _, raw := range []string{
		`{"schema_version":"2.0","operation":"find_effect","kind":"response","result":"NOT_YET_KNOWN"}`,
		`{"schema_version":"2.0","operation":"find_effect","kind":"response","result":"ABSENT_AUTHORITATIVE","as_of":"2026-12-05T12:00:00Z"}`,
	} {
		if got := sdk.ClassifyFind(contracts.ActionConnectorV1FindEffectResponse(raw)); got.Kind != sdk.FindNotYetKnown {
			t.Errorf("%s: %+v", raw, got)
		}
	}
}

func TestReadableIsTrueOnlyForAWellFormedAnswerOfTheContract(t *testing.T) { // CON-13: a connector must not emit another contract's message
	for _, raw := range []contracts.ActionConnectorV1ApplyResponse{sdk.Applied(effect), sdk.Duplicate(effect), sdk.VersionConflict("v2"), sdk.Refused("TENANT_MISMATCH"),
		sdk.Unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE), sdk.Unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassTIMEOUT)} {
		if !sdk.Readable(raw) {
			t.Errorf("%s", raw)
		}
	}
	for _, raw := range []string{``, `<html>`, `{"schema_version":"2.0","operation":"apply","kind":"response","result":"REFUSED","code":"X_Y"}`,
		`{"schema_version":"1.0","operation":"apply","kind":"response","result":"PARTIALLY_APPLIED"}`, `{"success":true}`} {
		if sdk.Readable(contracts.ActionConnectorV1ApplyResponse(raw)) {
			t.Errorf("%s", raw)
		}
	}
}
