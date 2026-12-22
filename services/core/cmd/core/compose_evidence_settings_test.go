package main

// A1000: the Evidence adapter's slot, resource kind and source roles are required settings with no default in code, opaque to the core, and /readyz refuses while any is missing
// (REQ-EVD-001; INV-14, AGENT-16).

import (
	"strings"
	"testing"
)

var evidenceSettingNames = []string{EnvEvidenceTransactionSlot, EnvEvidenceResourceKind, EnvEvidenceSourcePrimary, EnvEvidenceSourceSwitch, EnvEvidenceSourceDestination,
	EnvEvidenceSourceFinality, EnvEvidenceSourceCase, EnvEvidenceSourceComplaint, EnvEvidenceCaseKind, EnvEvidenceComplaintKind, EnvEvidenceMaxListBytes}

func evidenceEnv(skip string, over map[string]string) func(string) string {
	m := map[string]string{
		EnvEvidenceTransactionSlot:   "slot_one",
		EnvEvidenceResourceKind:      "acme.thing",
		EnvEvidenceSourcePrimary:     "acme.src.primary",
		EnvEvidenceSourceSwitch:      "acme.src.switch",
		EnvEvidenceSourceDestination: "acme.src.destination",
		EnvEvidenceSourceFinality:    "acme.src.final",
		EnvEvidenceSourceCase:        "acme.src.case",
		EnvEvidenceSourceComplaint:   "acme.src.case",
		EnvEvidenceCaseKind:          "acme.case",
		EnvEvidenceComplaintKind:     "acme.complaint",
		EnvEvidenceMaxListBytes:      "65536",
	}
	for k, v := range over {
		m[k] = v
	}
	delete(m, skip)
	return func(k string) string { return m[k] }
}

func TestAllFiveEvidenceSettingsGiveTheSettings(t *testing.T) { // A1000
	s, gaps, err := buildEvidenceAdapterSettings(evidenceEnv("", nil))
	if err != nil || len(gaps) != 0 || s == nil {
		t.Fatalf("settings %v gaps %v err %v; want settings only", s, gaps, err)
	}
	if s.TransactionSlot != "slot_one" || s.ResourceKind != "acme.thing" || s.PrimarySource != "acme.src.primary" || s.SwitchSource != "acme.src.switch" || s.DestinationSource != "acme.src.destination" ||
		s.FinalitySource != "acme.src.final" || s.CaseSource != "acme.src.case" || s.ComplaintSource != "acme.src.case" || s.CaseKind != "acme.case" || s.ComplaintKind != "acme.complaint" || s.MaxListBytes != 65536 {
		t.Errorf("settings %+v do not carry the given values", *s)
	}
}

func TestNoEvidenceSettingIsNotConfiguredAndHasNoDefault(t *testing.T) { // A1000, AGENT-16
	s, gaps, err := buildEvidenceAdapterSettings(func(string) string { return "" })
	if s != nil || gaps != nil || err != nil {
		t.Fatalf("settings %v gaps %v err %v; want nothing at all", s, gaps, err)
	}
}

func TestEachMissingEvidenceSettingIsNamedAndNothingIsBuilt(t *testing.T) { // A1000
	for _, drop := range evidenceSettingNames {
		s, gaps, err := buildEvidenceAdapterSettings(evidenceEnv(drop, nil))
		if s != nil || err != nil || len(gaps) != 1 || gaps[0] != drop {
			t.Errorf("without %s: settings %v gaps %v err %v; want the one name and no settings", drop, s, gaps, err)
		}
	}
}

func TestAnEvidenceSettingOfAWrongShapeStopsTheProcessAndNamesIt(t *testing.T) { // A1000
	bad := map[string]string{
		EnvEvidenceTransactionSlot:   "Slot One",
		EnvEvidenceResourceKind:      "nokind",
		EnvEvidenceSourcePrimary:     "has space",
		EnvEvidenceSourceSwitch:      "x\ny",
		EnvEvidenceSourceDestination: strings.Repeat("a", 200),
		EnvEvidenceSourceFinality:    "has space",
		EnvEvidenceSourceCase:        "x\ny",
		EnvEvidenceSourceComplaint:   "UPPER",
		EnvEvidenceCaseKind:          "nokind",
		EnvEvidenceComplaintKind:     "nokind",
		EnvEvidenceMaxListBytes:      "-5",
	}
	for name, v := range bad {
		_, _, err := buildEvidenceAdapterSettings(evidenceEnv("", map[string]string{name: v}))
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s=%q: err %v; want an error naming the setting", name, v, err)
		}
		if err != nil && strings.Contains(err.Error(), v) && v != "" {
			t.Errorf("%s: the error repeats the value", name)
		}
	}
}

func TestReadyzRefusesWhileAnEvidenceSettingIsMissing(t *testing.T) { // A1000
	c := full()
	c.Ports.Evidence = nil
	c.EvidenceUnbuilt = []string{EnvEvidenceSourceSwitch}
	got := strings.Join(missing(c, okAPI), ",")
	if want := "evidence,evidence: " + EnvEvidenceSourceSwitch + " missing"; got != want {
		t.Errorf("missing = %q; want %q", got, want)
	}
}

// A1252: the size limit of one case list has no default and is a positive whole number: zero, a sign or text stops the process and names the setting.
func TestTheListSizeLimitIsRequiredAndMustBePositive(t *testing.T) {
	for _, v := range []string{"0", "-1", "ten", "1.5", ""} {
		s, gaps, err := buildEvidenceAdapterSettings(evidenceEnv("", map[string]string{EnvEvidenceMaxListBytes: v}))
		if v == "" {
			if s != nil || err != nil || len(gaps) != 1 || gaps[0] != EnvEvidenceMaxListBytes {
				t.Errorf("limit %q: settings %v gaps %v err %v; want the one gap", v, s, gaps, err)
			}
			continue
		}
		if s != nil || err == nil || !strings.Contains(err.Error(), EnvEvidenceMaxListBytes) {
			t.Errorf("limit %q: settings %v err %v; want an error that names the setting", v, s, err)
		}
	}
}
