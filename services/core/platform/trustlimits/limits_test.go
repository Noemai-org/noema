package trustlimits_test

// TRU-06 / REQ-AMB-003 (the ambiguity absolute floor, PERD line 1772), REQ-TRU-006 (the clock phase AT_RISK, PERD line 2134), AGENT-16: the Trust steps read two provisional
// limits as pack data (trust-limits.v3): the ambiguity absolute floor and the clock AT_RISK threshold, both integer basis points. There is no default: a document that is not
// exactly the contract is an error and the returned Limits is the zero value. Ruling A205 Q1. SYNTHETIC data.

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/trustlimits"
)

const (
	packFile    = "../../../../packs/fintech/limits/trust_limits.json"
	fixtureRoot = "../../../../contracts/fixtures/"
)

func doc(floor, atRisk string) string {
	return `{"schema_version":"3.0","pack_id":"samplepack","label":"SYNTHETIC","ambiguity_absolute_floor_bp":` + floor + `,"clock_at_risk_remaining_bp":` + atRisk + `,"confirmation_ttl_ceiling_ms":600000,"clarification_options_expiry_ms":600000,"clarification_dormancy_ms":1800000,"clarification_expiry_ms":259200000}`
}

func mustRefuse(t *testing.T, name, text string) {
	t.Helper()
	l, err := trustlimits.Load(strings.NewReader(text), "samplepack")
	if err == nil {
		t.Errorf("%s was accepted", name)
		return
	}
	var le *trustlimits.Error
	if !errors.As(err, &le) {
		t.Errorf("%s: error %T is not a *trustlimits.Error", name, err)
	}
	if l.Loaded() {
		t.Errorf("%s: an error came with a loaded value", name)
	}
	if v, err := l.AmbiguityAbsoluteFloorBP(); err == nil || v != 0 {
		t.Errorf("%s: the floor of a refused document is %d, %v; want 0 and an error", name, v, err)
	}
	if v, err := l.ClockAtRiskRemainingBP(); err == nil || v != 0 {
		t.Errorf("%s: the AT_RISK limit of a refused document is %d, %v; want 0 and an error", name, v, err)
	}
	if v, err := l.ConfirmationTTLCeilingMS(); err == nil || v != 0 {
		t.Errorf("%s: the confirmation TTL ceiling of a refused document is %d, %v; want 0 and an error", name, v, err)
	}
	for member, get := range clarificationGetters(l) {
		if v, err := get(); err == nil || v != 0 {
			t.Errorf("%s: %s of a refused document is %d, %v; want 0 and an error", name, member, v, err)
		}
	}
}

// The shipped pack file: the floor 0.70 (PERD line 1772) and the AT_RISK threshold 25 percent (PERD line 2134) as integer basis points.
func TestThePacksFileLoadsToSevenThousandAndTwentyFiveHundred(t *testing.T) {
	f, err := os.Open(packFile)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	l, err := trustlimits.Load(f, "fin")
	if err != nil {
		t.Fatal(err)
	}
	floor, ferr := l.AmbiguityAbsoluteFloorBP()
	atRisk, aerr := l.ClockAtRiskRemainingBP()
	if !l.Loaded() || ferr != nil || aerr != nil || floor != 7000 || atRisk != 2500 {
		t.Fatalf("floor %d (%v), at-risk %d (%v), loaded %v; want 7000, 2500, true", floor, ferr, atRisk, aerr, l.Loaded())
	}
}

// A value is never a constant of the loader: other documents give other values.
func TestTheValuesComeFromTheDocument(t *testing.T) {
	for _, c := range [][2]int{{7000, 1000}, {7500, 3000}, {10000, 5000}} {
		l, err := trustlimits.Load(strings.NewReader(doc(strconv.Itoa(c[0]), strconv.Itoa(c[1]))), "samplepack")
		floor, _ := l.AmbiguityAbsoluteFloorBP()
		atRisk, _ := l.ClockAtRiskRemainingBP()
		if err != nil || floor != c[0] || atRisk != c[1] {
			t.Errorf("%v: got %d, %d, %v", c, floor, atRisk, err)
		}
	}
}

// Basis points run 0 to 10000 (BasisPoints, A166): nothing outside is a limit, and 0 is not one either (see TestZeroSwitchesNeitherLimitOff).
func TestAValueOutsideZeroToTenThousandIsRefused(t *testing.T) {
	for _, v := range []string{"10001", "-1", "100000", "9223372036854775807", "99999999999999999999"} {
		mustRefuse(t, "floor "+v, doc(v, "2500"))
		mustRefuse(t, "at-risk "+v, doc("7000", v))
	}
}

// Integers only (A166): a fraction, a string, a boolean and null are refused, never rounded.
func TestAValueThatIsNotAWholeNumberIsRefused(t *testing.T) {
	for _, v := range []string{"7000.5", "0.70", "7000.0", "7e3", `"7000"`, "true", "null", "[]", "{}"} {
		mustRefuse(t, "floor "+v, doc(v, "2500"))
		mustRefuse(t, "at-risk "+v, doc("7000", v))
	}
}

// No default: a missing member is refused, not read as 0 (0 is not a legal value either).
func TestAMissingMemberIsRefusedAndNeverDefaulted(t *testing.T) {
	head := `{"schema_version":"3.0","pack_id":"samplepack","label":"SYNTHETIC"`
	mustRefuse(t, "no floor", head+`,"clock_at_risk_remaining_bp":2500,"confirmation_ttl_ceiling_ms":600000,"clarification_options_expiry_ms":600000,"clarification_dormancy_ms":1800000,"clarification_expiry_ms":259200000}`)
	mustRefuse(t, "no at-risk", head+`,"ambiguity_absolute_floor_bp":7000,"confirmation_ttl_ceiling_ms":600000,"clarification_options_expiry_ms":600000,"clarification_dormancy_ms":1800000,"clarification_expiry_ms":259200000}`)
	mustRefuse(t, "neither", head+`}`)
	mustRefuse(t, "no schema_version", `{"pack_id":"samplepack","label":"SYNTHETIC","ambiguity_absolute_floor_bp":7000,"clock_at_risk_remaining_bp":2500,"confirmation_ttl_ceiling_ms":600000,"clarification_options_expiry_ms":600000,"clarification_dormancy_ms":1800000,"clarification_expiry_ms":259200000}`)
	mustRefuse(t, "no pack_id", `{"schema_version":"3.0","label":"SYNTHETIC","ambiguity_absolute_floor_bp":7000,"clock_at_risk_remaining_bp":2500,"confirmation_ttl_ceiling_ms":600000,"clarification_options_expiry_ms":600000,"clarification_dormancy_ms":1800000,"clarification_expiry_ms":259200000}`)
	mustRefuse(t, "no label", `{"schema_version":"3.0","pack_id":"samplepack","ambiguity_absolute_floor_bp":7000,"clock_at_risk_remaining_bp":2500,"confirmation_ttl_ceiling_ms":600000,"clarification_options_expiry_ms":600000,"clarification_dormancy_ms":1800000,"clarification_expiry_ms":259200000}`)
}

// The contract is closed: another member (the auto-resolve margin and the candidate cap live in the pack's intent nodes, not here) is refused.
func TestAnUnknownMemberIsRefused(t *testing.T) {
	mustRefuse(t, "margin", strings.TrimSuffix(doc("7000", "2500"), "}")+`,"auto_resolve_margin_bp":3500}`)
	mustRefuse(t, "case", strings.TrimSuffix(doc("7000", "2500"), "}")+`,"Ambiguity_Absolute_Floor_Bp":7000}`)
}

func TestAMemberWrittenTwiceIsRefused(t *testing.T) {
	mustRefuse(t, "floor twice", strings.TrimSuffix(doc("7000", "2500"), "}")+`,"ambiguity_absolute_floor_bp":0}`)
	mustRefuse(t, "at-risk twice", strings.TrimSuffix(doc("7000", "2500"), "}")+`,"clock_at_risk_remaining_bp":10000}`)
}

func TestTheEnvelopeIsChecked(t *testing.T) {
	for name, text := range map[string]string{
		"schema_version 4.0":                      `{"schema_version":"4.0","pack_id":"samplepack","label":"SYNTHETIC","ambiguity_absolute_floor_bp":7000,"clock_at_risk_remaining_bp":2500,"confirmation_ttl_ceiling_ms":600000,"clarification_options_expiry_ms":600000,"clarification_dormancy_ms":1800000,"clarification_expiry_ms":259200000}`,
		"schema_version 2.0 (the previous major)": `{"schema_version":"2.0","pack_id":"samplepack","label":"SYNTHETIC","ambiguity_absolute_floor_bp":7000,"clock_at_risk_remaining_bp":2500,"confirmation_ttl_ceiling_ms":600000,"clarification_options_expiry_ms":600000,"clarification_dormancy_ms":1800000,"clarification_expiry_ms":259200000}`,
		"pack_id upper":                           `{"schema_version":"3.0","pack_id":"Samplepack","label":"SYNTHETIC","ambiguity_absolute_floor_bp":7000,"clock_at_risk_remaining_bp":2500,"confirmation_ttl_ceiling_ms":600000,"clarification_options_expiry_ms":600000,"clarification_dormancy_ms":1800000,"clarification_expiry_ms":259200000}`,
		"pack_id newline":                         `{"schema_version":"3.0","pack_id":"fin\n","label":"SYNTHETIC","ambiguity_absolute_floor_bp":7000,"clock_at_risk_remaining_bp":2500,"confirmation_ttl_ceiling_ms":600000,"clarification_options_expiry_ms":600000,"clarification_dormancy_ms":1800000,"clarification_expiry_ms":259200000}`,
		"pack_id empty":                           `{"schema_version":"3.0","pack_id":"","label":"SYNTHETIC","ambiguity_absolute_floor_bp":7000,"clock_at_risk_remaining_bp":2500,"confirmation_ttl_ceiling_ms":600000,"clarification_options_expiry_ms":600000,"clarification_dormancy_ms":1800000,"clarification_expiry_ms":259200000}`,
		"label":                                   `{"schema_version":"3.0","pack_id":"samplepack","label":"PROVISIONAL","ambiguity_absolute_floor_bp":7000,"clock_at_risk_remaining_bp":2500,"confirmation_ttl_ceiling_ms":600000,"clarification_options_expiry_ms":600000,"clarification_dormancy_ms":1800000,"clarification_expiry_ms":259200000}`,
	} {
		mustRefuse(t, name, text)
	}
}

func TestNotExactlyOneObjectIsRefused(t *testing.T) {
	d := doc("7000", "2500")
	for name, text := range map[string]string{"empty": "", "blank": "  ", "null": "null", "array": "[" + d + "]", "two documents": d + d, "trailing junk": d + " x", "truncated": d[:len(d)-1]} {
		mustRefuse(t, name, text)
	}
	if l, err := trustlimits.Load(strings.NewReader(d+"\n"), "samplepack"); err != nil || !l.Loaded() {
		t.Errorf("a trailing newline is not trailing content: %v", err)
	}
}

// Security Reviewer on noema#574, blocking 2: the zero value of Limits must not be the most permissive limit. Its accessors refuse, so a Trust step that forgets to
// ask Loaded() cannot read 0 as a floor or a threshold (AGENT-16, REQ-AMB-003, REQ-TRU-006).
func TestTheZeroLimitsIsNotLoadedAndItsAccessorsRefuse(t *testing.T) {
	var l trustlimits.Limits
	if l.Loaded() {
		t.Fatal("the zero Limits reports it is loaded")
	}
	if v, err := l.AmbiguityAbsoluteFloorBP(); !errors.Is(err, trustlimits.ErrNotLoaded) || v != 0 {
		t.Errorf("floor of the zero Limits: %d, %v; want 0 and ErrNotLoaded", v, err)
	}
	if v, err := l.ClockAtRiskRemainingBP(); !errors.Is(err, trustlimits.ErrNotLoaded) || v != 0 {
		t.Errorf("AT_RISK limit of the zero Limits: %d, %v; want 0 and ErrNotLoaded", v, err)
	}
}

// A233 (interim): the ambiguity floor is at least 7000 (a pack may only tighten it) and the AT_RISK share is between 1000 and 5000 basis points. One below, one above
// and the edges are tested for each; both limits stay provisional until GOV-06 adopts them.
func TestTheBoundsOfA233AreEnforced(t *testing.T) {
	for _, v := range []string{"1", "6999"} {
		mustRefuse(t, "floor "+v, doc(v, "2500"))
	}
	for _, v := range []string{"1", "999", "5001", "10000"} {
		mustRefuse(t, "at-risk "+v, doc("7000", v))
	}
	for _, c := range [][2]string{{"7000", "1000"}, {"7000", "5000"}, {"10000", "2500"}} {
		if _, err := trustlimits.Load(strings.NewReader(doc(c[0], c[1])), "samplepack"); err != nil {
			t.Errorf("%v is inside the bounds and was refused: %v", c, err)
		}
	}
}

// Security Reviewer on noema#574, blocking 1: a pack may make a limit stricter than the ruling's value but not switch it off. A floor of 0 passes every candidate and an
// AT_RISK threshold of 0 means a clock is never AT_RISK, so 0 is refused for each member, by the loader and by the schema (the same two invalid fixtures).
func TestZeroSwitchesNeitherLimitOff(t *testing.T) {
	mustRefuse(t, "floor 0", doc("0", "2500"))
	mustRefuse(t, "at-risk 0", doc("7000", "0"))
	mustRefuse(t, "both 0", doc("0", "0"))
}

// The pack's identity is pinned (Security Reviewer, note 4): a document for another pack, and a call that names no pack, are refused.
func TestThePackIDIsPinned(t *testing.T) {
	if _, err := trustlimits.Load(strings.NewReader(doc("7000", "2500")), "other"); err == nil {
		t.Error("a document of pack samplepack was accepted for pack other")
	}
	if _, err := trustlimits.Load(strings.NewReader(doc("7000", "2500")), ""); err == nil {
		t.Error("a call naming no pack was accepted")
	}
}

// Provisional is data, not prose (Security Reviewer, note 3): the label the document carries is exposed, and a consumer or a report can say the values are SYNTHETIC.
func TestTheLabelIsExposed(t *testing.T) {
	l, err := trustlimits.Load(strings.NewReader(doc("7000", "2500")), "samplepack")
	if err != nil || l.Label() != "SYNTHETIC" {
		t.Errorf("label %q, %v; want SYNTHETIC", l.Label(), err)
	}
	v := strings.Replace(doc("7000", "2500"), "SYNTHETIC", "VALIDATED", 1)
	if l, err := trustlimits.Load(strings.NewReader(v), "samplepack"); err != nil || l.Label() != "VALIDATED" {
		t.Errorf("label %q, %v; want VALIDATED", l.Label(), err)
	}
	var zero trustlimits.Limits
	if zero.Label() != "" {
		t.Errorf("the zero Limits has label %q", zero.Label())
	}
}

// Security Reviewer, note 6: the text of an error carries no part of the document (a decode cause quotes the bad value); the cause stays reachable with errors.Is and As.
func TestTheErrorTextCarriesNoPartOfTheDocument(t *testing.T) {
	_, err := trustlimits.Load(strings.NewReader(strings.Replace(doc("7000", "2500"), "SYNTHETIC", "QUOTEDVALUE", 1)), "samplepack")
	if err == nil {
		t.Fatal("a label that is not allowed was accepted")
	}
	if strings.Contains(err.Error(), "QUOTEDVALUE") {
		t.Errorf("the error text quotes the document: %q", err.Error())
	}
	var le *trustlimits.Error
	if !errors.As(err, &le) || le.Err == nil {
		t.Errorf("the decode cause is not kept for errors.As: %v", err)
	}
}

// The loader refuses every invalid fixture of the contract and accepts every valid one: the same documents the schema validator is tested with (AGENT-11, REQ-TST-003).
func TestTheLoaderAgreesWithTheContractFixtures(t *testing.T) {
	valid, _ := filepath.Glob(fixtureRoot + "valid/trust-limits.v3/*.json")
	invalid, _ := filepath.Glob(fixtureRoot + "invalid/trust-limits.v3/*.json")
	if len(valid) == 0 || len(invalid) < 10 {
		t.Fatalf("fixtures not found: %d valid, %d invalid", len(valid), len(invalid))
	}
	for _, p := range valid {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := trustlimits.Load(strings.NewReader(string(b)), "fin"); err != nil {
			t.Errorf("%s: %v", filepath.Base(p), err)
		}
	}
	for _, p := range invalid {
		if filepath.Base(p) == "expectations.json" {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		mustRefuse(t, filepath.Base(p), string(b))
	}
}

// docWithCeiling is a document whose only variable member is the confirmation TTL ceiling.
func docWithCeiling(v string) string {
	return `{"schema_version":"3.0","pack_id":"samplepack","label":"SYNTHETIC","ambiguity_absolute_floor_bp":7000,"clock_at_risk_remaining_bp":2500,"clarification_options_expiry_ms":600000,"clarification_dormancy_ms":1800000,"clarification_expiry_ms":259200000,"confirmation_ttl_ceiling_ms":` + v + `}`
}

// A561 (interim; PERD v1.23 section 67, the provisional defaults: "confirmation TTL 10 min", adopted by DEC-2026-10-17, OD-P-31): the confirmation TTL ceiling is a required member of
// the pack's trust limits, in milliseconds, and the shipped file holds 600000, ten minutes. The value comes from the document, never from the loader.
func TestTheShippedFileCarriesTheTenMinuteConfirmationCeiling(t *testing.T) {
	f, err := os.Open(packFile)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	l, err := trustlimits.Load(f, "fin")
	if err != nil {
		t.Fatal(err)
	}
	if v, err := l.ConfirmationTTLCeilingMS(); err != nil || v != 600000 {
		t.Fatalf("ceiling %d (%v); want 600000", v, err)
	}
}

func TestTheCeilingComesFromTheDocumentAndMayOnlyTighten(t *testing.T) {
	for _, c := range []int{1, 60000, 599999, 600000} {
		l, err := trustlimits.Load(strings.NewReader(docWithCeiling(strconv.Itoa(c))), "samplepack")
		got, gerr := l.ConfirmationTTLCeilingMS()
		if err != nil || gerr != nil || got != c {
			t.Errorf("%d: got %d, %v, %v", c, got, err, gerr)
		}
	}
}

// No default, no clamp: a document without the ceiling, with 0 or less, above ten minutes, or not a whole number is refused.
func TestAMissingOrIllegalConfirmationCeilingIsRefused(t *testing.T) {
	mustRefuse(t, "no ceiling", `{"schema_version":"3.0","pack_id":"samplepack","label":"SYNTHETIC","ambiguity_absolute_floor_bp":7000,"clock_at_risk_remaining_bp":2500,"clarification_options_expiry_ms":600000,"clarification_dormancy_ms":1800000,"clarification_expiry_ms":259200000}`)
	for _, v := range []string{"0", "-1", "600001", "601000", "9223372036854775807", "600000.5", "6e5", `"600000"`, "true", "null", "[]", "{}"} {
		mustRefuse(t, "ceiling "+v, docWithCeiling(v))
	}
	mustRefuse(t, "ceiling twice", strings.TrimSuffix(docWithCeiling("600000"), "}")+`,"confirmation_ttl_ceiling_ms":1}`)
}

// A596 (interim; AGENT-15, INV-12-style fail closed): trust-limits is v2. A v1 document is refused by Load with no compatibility path, even one that happens to carry every
// v2 member, and a v2 document without the ceiling is refused with nothing filled in. The refusal text never carries the document.
func TestAV1DocumentIsRefusedWithNoCompatibilityPath(t *testing.T) {
	v1WithCeiling := `{"schema_version":"1.0","pack_id":"samplepack","label":"SYNTHETIC","ambiguity_absolute_floor_bp":7000,"clock_at_risk_remaining_bp":2500,"confirmation_ttl_ceiling_ms":600000,"clarification_options_expiry_ms":600000,"clarification_dormancy_ms":1800000,"clarification_expiry_ms":259200000}`
	v1Plain := `{"schema_version":"1.0","pack_id":"samplepack","label":"SYNTHETIC","ambiguity_absolute_floor_bp":7000,"clock_at_risk_remaining_bp":2500}`
	for name, text := range map[string]string{"v1 with the ceiling": v1WithCeiling, "v1 as it was (no ceiling)": v1Plain} {
		l, err := trustlimits.Load(strings.NewReader(text), "samplepack")
		if err == nil {
			t.Fatalf("%s: Load accepted a v1 document", name)
		}
		if l.Loaded() {
			t.Errorf("%s: a refused document returned a loaded Limits", name)
		}
		if _, cerr := l.ConfirmationTTLCeilingMS(); cerr == nil {
			t.Errorf("%s: the ceiling of a refused document was readable", name)
		}
		if strings.Contains(err.Error(), "1.0") || strings.Contains(err.Error(), "600000") {
			t.Errorf("%s: the refusal quotes the document: %v", name, err)
		}
	}
}

// clarificationGetters are the three accessors of the clarification times by the name of the contract's member.
func clarificationGetters(l trustlimits.Limits) map[string]func() (int, error) {
	return map[string]func() (int, error){
		"clarification_options_expiry_ms": l.ClarificationOptionsExpiryMS,
		"clarification_dormancy_ms":       l.ClarificationDormancyMS,
		"clarification_expiry_ms":         l.ClarificationExpiryMS,
	}
}

// docWithClarification is a document whose only variable members are the three clarification times; an empty value leaves the member out.
func docWithClarification(options, dormancy, expiry string) string {
	d := `{"schema_version":"3.0","pack_id":"samplepack","label":"SYNTHETIC","ambiguity_absolute_floor_bp":7000,"clock_at_risk_remaining_bp":2500,"confirmation_ttl_ceiling_ms":600000`
	for _, m := range [][2]string{{"clarification_options_expiry_ms", options}, {"clarification_dormancy_ms", dormancy}, {"clarification_expiry_ms", expiry}} {
		if m[1] != "" {
			d += `,"` + m[0] + `":` + m[1]
		}
	}
	return d + `}`
}

// A803 item 1 (interim, REQ-AMB-006, AGENT-16): the three clarification times are required members of the pack's trust limits and the shipped file holds the PERD and plan values:
// options expiry 10 minutes, dormancy 30 minutes, expiry 72 hours. The values come from the document, never from the loader.
func TestTheShippedFileCarriesTheThreeClarificationTimes(t *testing.T) {
	f, err := os.Open(packFile)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	l, err := trustlimits.Load(f, "fin")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"clarification_options_expiry_ms": 600000, "clarification_dormancy_ms": 1800000, "clarification_expiry_ms": 259200000}
	for member, get := range clarificationGetters(l) {
		if v, err := get(); err != nil || v != want[member] {
			t.Errorf("%s: %d (%v); want %d", member, v, err, want[member])
		}
	}
}

func TestTheClarificationTimesComeFromTheDocument(t *testing.T) {
	for _, c := range [][3]int{{1, 1, 1}, {60000, 120000, 3600000}, {600000, 1800000, 259200000}, {900000, 3600000, 604800000}} {
		l, err := trustlimits.Load(strings.NewReader(docWithClarification(strconv.Itoa(c[0]), strconv.Itoa(c[1]), strconv.Itoa(c[2]))), "samplepack")
		if err != nil {
			t.Fatalf("%v: %v", c, err)
		}
		o, oerr := l.ClarificationOptionsExpiryMS()
		d, derr := l.ClarificationDormancyMS()
		e, eerr := l.ClarificationExpiryMS()
		if oerr != nil || derr != nil || eerr != nil || o != c[0] || d != c[1] || e != c[2] {
			t.Errorf("%v: got %d (%v), %d (%v), %d (%v)", c, o, oerr, d, derr, e, eerr)
		}
	}
}

// No default, no clamp, no fallback to another member: a document without one of the three, with 0 or less, or not a whole number is refused, and no accessor returns a value.
func TestAMissingOrIllegalClarificationTimeIsRefused(t *testing.T) {
	good := [3]string{"600000", "1800000", "259200000"}
	for i, member := range []string{"clarification_options_expiry_ms", "clarification_dormancy_ms", "clarification_expiry_ms"} {
		with := func(v string) string {
			g := good
			g[i] = v
			return docWithClarification(g[0], g[1], g[2])
		}
		mustRefuse(t, member+" missing", with(""))
		for _, v := range []string{"0", "-1", "9223372036854775808", "600000.5", "6e5", `"600000"`, "true", "null", "[]", "{}"} {
			mustRefuse(t, member+" "+v, with(v))
		}
		mustRefuse(t, member+" twice", strings.TrimSuffix(with("600000"), "}")+`,"`+member+`":1}`)
	}
	mustRefuse(t, "none of the three", docWithClarification("", "", ""))
}

// A596 and A803 (AGENT-15): a required member is a new major, so a trust-limits.v2 document is refused by Load with no compatibility path, even one that carries the three members.
func TestAV2DocumentIsRefusedWithNoCompatibilityPath(t *testing.T) {
	v2 := `{"schema_version":"2.0","pack_id":"samplepack","label":"SYNTHETIC","ambiguity_absolute_floor_bp":7000,"clock_at_risk_remaining_bp":2500,"confirmation_ttl_ceiling_ms":600000}`
	v2With := strings.TrimSuffix(v2, "}") + `,"clarification_options_expiry_ms":600000,"clarification_dormancy_ms":1800000,"clarification_expiry_ms":259200000}`
	for name, text := range map[string]string{"v2 as it was (no clarification times)": v2, "v2 with the clarification times": v2With} {
		l, err := trustlimits.Load(strings.NewReader(text), "samplepack")
		if err == nil || l.Loaded() {
			t.Fatalf("%s: Load accepted a v2 document", name)
		}
		if strings.Contains(err.Error(), "2.0") || strings.Contains(err.Error(), "600000") {
			t.Errorf("%s: the refusal quotes the document: %v", name, err)
		}
	}
}

// The zero Limits is not loaded and its three accessors refuse (a zero would be an expiry that never waits).
func TestTheZeroLimitsRefusesTheClarificationTimes(t *testing.T) {
	var zero trustlimits.Limits
	for member, get := range clarificationGetters(zero) {
		if v, err := get(); !errors.Is(err, trustlimits.ErrNotLoaded) || v != 0 {
			t.Errorf("%s: %d, %v; want 0 and ErrNotLoaded", member, v, err)
		}
	}
}
