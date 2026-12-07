package main

// A1000: Compose reads the Evidence adapter's five settings. Some but not all is a named gap in /readyz ("evidence: NAME missing", fixed text, no value); one of a wrong shape stops
// the process and names the setting, never the value. REQ-EVD-001; INV-14, AGENT-13, AGENT-16. Every value is SYNTHETIC.

import (
	"strings"
	"testing"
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
		for _, v := range []string{"slot_one", "acme.thing", "acme.src.ledger"} {
			if strings.Contains(reason, v) {
				t.Errorf("without %s: /readyz carries the value %q", drop, v)
			}
		}
	}
}

func TestComposeWithTheFiveEvidenceSettingsHasNoEvidenceGap(t *testing.T) { // A1000
	c, closer, err := ucBuild(t, evidenceGivenEnv(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	defer closer()
	if len(c.EvidenceUnbuilt) != 0 {
		t.Errorf("gaps %v; want none", c.EvidenceUnbuilt)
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
