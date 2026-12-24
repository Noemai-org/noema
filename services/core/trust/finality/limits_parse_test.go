package finality_test

// TRU-17 slice 4 (A893, A873, A892; REQ-TRU-014, REQ-TRU-015; INV-32, INV-14; AGENT-16): the limits and the residual-risk envelope are read from the fin pack's governed-write limits file
// (PCK-08, noema#1205), the verified bytes packload returns for the `limits` entry the manifest pins. The reader holds no value and no default: it takes the file's members by their exact names,
// refuses any member that is missing, repeated, unknown or in another letter case, and refuses a set that is not one currency. SYNTHETIC: the figures are test data in a neutral currency code.

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/finality"
)

const goodLimits = `{
  "schema_version": "1.0", "pack_id": "fin", "label": "SYNTHETIC", "owner": "Founder", "values_version": 2, "source": "synthetic test data",
  "remedies_per_principal_per_day": {"max_count": 4, "max_value": {"amount_minor": 7000, "currency": "XTS"}},
  "value_per_tenant_per_day": {"amount_minor": 90000, "currency": "XTS"},
  "revocability_window_ms": 120000, "late_arrival_watch_ms": 3600000, "approver_step_up_max_age_ms": 60000, "contact_cooling_off_ms": 7200000,
  "approval": {"confirm_strictly_above": {"amount_minor": 1500, "currency": "XTS"}, "approval_validity_ms": 30000},
  "residual_risk_envelope": {"open_exposure_per_tenant": {"amount_minor": 8000, "currency": "XTS"}}
}`

func TestTheGovernedWriteLimitsAreReadFromThePackFileAndNothingElse(t *testing.T) {
	g, err := finality.ParseLimits([]byte(goodLimits))
	if err != nil {
		t.Fatal(err)
	}
	want := finality.Limits{Unit: "XTS", ApprovalAbove: 1500, ApprovalValiditySeconds: 30, StepUpMaxAgeSeconds: 60, PrincipalRemediesPerDay: 4, PrincipalMagnitudePerDay: 7000, TenantMagnitudePerDay: 90000, WatchWindowSeconds: 3600}
	if g.Limits != want {
		t.Errorf("limits %+v; want %+v", g.Limits, want)
	}
	if g.Envelope != 8000 || g.RevocabilityWindowSeconds != 120 || g.LateArrivalWatchSeconds != 3600 || g.ContactCoolingOffSeconds != 7200 || g.ValuesVersion != 2 {
		t.Errorf("envelope %d, windows %d/%d/%d, version %d", g.Envelope, g.RevocabilityWindowSeconds, g.LateArrivalWatchSeconds, g.ContactCoolingOffSeconds, g.ValuesVersion)
	}
	if err := g.Limits.Validate(); err != nil {
		t.Errorf("a parsed set is a whole set: %v", err)
	}
}

func TestAnyFileThatIsNotExactlyTheFinPackLimitsIsRefusedWhole(t *testing.T) {
	sub := func(old, new string) string {
		if !strings.Contains(goodLimits, old) {
			t.Fatalf("the fixture has no %q", old)
		}
		return strings.Replace(goodLimits, old, new, 1)
	}
	bad := map[string]string{
		"empty":                                ``,
		"null":                                 `null`,
		"not JSON":                             `limits`,
		"trailing data":                        goodLimits + ` {}`,
		"a member that is not defined":         sub(`"owner": "Founder",`, `"owner": "Founder", "note": "x",`),
		"a member in another letter case":      sub(`"owner": "Founder"`, `"Owner": "Founder"`),
		"a member repeated":                    sub(`"values_version": 2,`, `"values_version": 2, "values_version": 3,`),
		"a repeat in another letter case":      sub(`"values_version": 2,`, `"values_version": 2, "Values_version": 3,`),
		"a nested member in another case":      sub(`"max_count": 4`, `"Max_count": 4`),
		"no envelope":                          sub(",\n  \"residual_risk_envelope\": {\"open_exposure_per_tenant\": {\"amount_minor\": 8000, \"currency\": \"XTS\"}}", ``),
		"no tenant value":                      sub(`"value_per_tenant_per_day": {"amount_minor": 90000, "currency": "XTS"},`, ``),
		"no approval":                          sub(`"approval": {"confirm_strictly_above": {"amount_minor": 1500, "currency": "XTS"}, "approval_validity_ms": 30000},`, ``),
		"no step-up age":                       sub(`"approver_step_up_max_age_ms": 60000,`, ``),
		"a second currency":                    sub(`"value_per_tenant_per_day": {"amount_minor": 90000, "currency": "XTS"}`, `"value_per_tenant_per_day": {"amount_minor": 90000, "currency": "XTT"}`),
		"a currency not of three capitals":     strings.ReplaceAll(goodLimits, `"XTS"`, `"xts"`),
		"a zero cap":                           sub(`"max_count": 4`, `"max_count": 0`),
		"a zero threshold":                     sub(`"amount_minor": 1500`, `"amount_minor": 0`),
		"a negative amount":                    sub(`"amount_minor": 7000`, `"amount_minor": -1`),
		"a fractional amount":                  sub(`"amount_minor": 7000`, `"amount_minor": 7000.5`),
		"an amount past 2^53-1":                sub(`"amount_minor": 7000`, `"amount_minor": 9007199254740992`),
		"an amount of 17 digits":               sub(`"amount_minor": 7000`, `"amount_minor": 90071992547409910`),
		"an amount past int64":                 sub(`"amount_minor": 7000`, `"amount_minor": 99999999999999999999`),
		"an amount as a string":                sub(`"amount_minor": 7000`, `"amount_minor": "7000"`),
		"a duration that is not whole seconds": sub(`"approver_step_up_max_age_ms": 60000`, `"approver_step_up_max_age_ms": 60500`),
		"a zero duration":                      sub(`"approver_step_up_max_age_ms": 60000`, `"approver_step_up_max_age_ms": 0`),
		"a negative duration":                  sub(`"late_arrival_watch_ms": 3600000`, `"late_arrival_watch_ms": -1000`),
		"a validity that is not whole seconds": sub(`"approval_validity_ms": 30000`, `"approval_validity_ms": 30001`),
		"a values version of zero":             sub(`"values_version": 2`, `"values_version": 0`),
		"not labelled synthetic":               sub(`"label": "SYNTHETIC"`, `"label": "REAL"`),
		"another owner":                        sub(`"owner": "Founder"`, `"owner": "Agent"`),
		"an unknown schema version":            sub(`"schema_version": "1.0"`, `"schema_version": "2.0"`),
	}
	for name, doc := range bad {
		t.Run(name, func(t *testing.T) {
			g, err := finality.ParseLimits([]byte(doc))
			if err == nil || !errors.Is(err, finality.ErrLimits) {
				t.Fatalf("accepted, or the wrong error: %v", err)
			}
			if g != (finality.GovernedLimits{}) {
				t.Fatalf("a refused file must give the zero set, which admits nothing: %+v", g)
			}
		})
	}
}

// A1321 (REQ-TRU-014, REQ-TRU-015, AGENT-16): the reader accepts the shipped pack file as it is, with the D1 section 5 values. A reader whose member names drift from the file refuses the whole file.
func TestTheShippedPackLimitsFileIsAcceptedAndCarriesTheFoundersValues(t *testing.T) {
	raw, err := os.ReadFile("../../../../packs/fintech/limits/governed_write_limits.json")
	if err != nil {
		t.Fatal(err)
	}
	g, err := finality.ParseLimits(raw)
	if err != nil {
		t.Fatalf("the shipped file is refused: %v", err)
	}
	if g.Limits.PrincipalRemediesPerDay != 3 || g.Limits.PrincipalMagnitudePerDay != 500000000 || g.Limits.TenantMagnitudePerDay != 5000000000 ||
		g.Limits.ApprovalAbove != 100000000 || g.Limits.ApprovalValiditySeconds != 900 || g.Limits.StepUpMaxAgeSeconds != 300 ||
		g.RevocabilityWindowSeconds != 1800 || g.LateArrivalWatchSeconds != 259200 || g.ContactCoolingOffSeconds != 86400 || g.Envelope != 500000000 {
		t.Errorf("the file's values are not the section 5 values: %+v", g)
	}
}
