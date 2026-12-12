package main

// A1000: Compose reads the Evidence adapter's five settings. Some but not all is a named gap in /readyz ("evidence: NAME missing", fixed text, no value); one of a wrong shape stops
// the process and names the setting, never the value. REQ-EVD-001; INV-14, AGENT-13, AGENT-16. Every value is SYNTHETIC.

import (
	"slices"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/standinsource"
)

func evidenceGivenEnv(t *testing.T, drop string) envMap {
	t.Helper()
	e := ucEnv(t)
	g := evidenceEnv(drop, nil)
	for _, n := range evidenceSettingNames {
		if v := g(n); v != "" {
			e[n] = v
		}
	}
	return e
}

func TestComposeNamesEachMissingEvidenceSettingAndNeverItsValue(t *testing.T) { // A1000
	for _, drop := range evidenceSettingNames {
		c, closer, err := ucBuild(t, evidenceGivenEnv(t, drop))
		if err != nil {
			t.Fatalf("without %s: error %v; want a gap", drop, err)
		}
		reason := ucReason(c)
		closer()
		if want := "evidence: " + drop + " missing"; !strings.Contains(reason, want) {
			t.Errorf("without %s: /readyz says %q; want %q", drop, reason, want)
		}
		for _, v := range []string{"slot_one", "acme.thing", "acme.src.primary"} {
			if strings.Contains(reason, v) {
				t.Errorf("without %s: /readyz carries the value %q", drop, v)
			}
		}
	}
}

// A1000: with the five settings given none of them is named missing. (Since A1022 EvidenceUnbuilt also names the adapter's other parts, so the test no longer asks for an empty list: it asks that
// none of the five is in it, and the next test pins the parts that are.)
func TestComposeWithTheFiveEvidenceSettingsNamesNoneOfThemMissing(t *testing.T) {
	c, closer, err := ucBuild(t, evidenceGivenEnv(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	defer closer()
	for _, n := range []string{EnvEvidenceTransactionSlot, EnvEvidenceResourceKind, EnvEvidenceSourcePrimary, EnvEvidenceSourceSwitch, EnvEvidenceSourceDestination} {
		if slices.Contains(c.EvidenceUnbuilt, n) {
			t.Errorf("%s is named missing though it is given; gaps %v", n, c.EvidenceUnbuilt)
		}
	}
}

// A1022 (REQ-CTX-004): with the five settings and no stand-in, no pack key, no Trust key and no bounds, Ports.Evidence stays nil and the gaps name the parts, in fixed text.
func TestComposeWithTheFiveSettingsAlonePlugsNoEvidenceAndNamesTheParts(t *testing.T) {
	c, closer, err := ucBuild(t, evidenceGivenEnv(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	defer closer()
	if c.Ports.Evidence != nil {
		t.Error("Ports.Evidence is plugged without its parts")
	}
	for _, n := range []string{standinsource.EnvURL, EnvTrustKeyDir, EnvEvidenceRecordTimeout} {
		if !slices.Contains(c.EvidenceUnbuilt, n) {
			t.Errorf("%s is not named; gaps %v", n, c.EvidenceUnbuilt)
		}
	}
}

func TestComposeWithNoEvidenceSettingNamesNoSettingGap(t *testing.T) { // A1000: "evidence" itself is named by the readiness table
	c, closer, err := ucBuild(t, ucEnv(t))
	if err != nil {
		t.Fatal(err)
	}
	defer closer()
	if len(c.EvidenceUnbuilt) != 0 || !strings.Contains(ucReason(c), "evidence") {
		t.Errorf("gaps %v, reason %q; want no setting gap and evidence named", c.EvidenceUnbuilt, ucReason(c))
	}
}

func TestComposeStopsOnAnEvidenceSettingOfAWrongShapeAndNamesItNotItsValue(t *testing.T) { // A1000
	e := evidenceGivenEnv(t, "")
	e[EnvEvidenceResourceKind] = "not a kind"
	_, closer, err := ucBuild(t, e)
	if closer != nil {
		closer()
	}
	if err == nil || !strings.Contains(err.Error(), EnvEvidenceResourceKind) || strings.Contains(err.Error(), "not a kind") {
		t.Errorf("err %v; want an error that names the setting and not its value", err)
	}
}
