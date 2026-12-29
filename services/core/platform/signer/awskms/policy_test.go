package awskms

// SEC-24 (A2146, A1899; REQ-SEC-005; SoT §47.4 "at least quarterly"; AGENT-16): the rotation interval is a required setting. It has no default in code. The Founder's value is in the setup file only;
// the code refuses zero, a negative, a missing value and anything over the ceiling (a quarter: 90 days, the Founder's A2146). SYNTHETIC test values, none a proposal.

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const goodPolicy = `{"schema_version":"1.0","label":"SYNTHETIC","rotation_interval_days":45,"source":"test value, not a proposal"}`

func TestTheRotationIntervalLoadsFromADocument(t *testing.T) {
	p, err := LoadRotationPolicy([]byte(goodPolicy))
	if err != nil {
		t.Fatal(err)
	}
	if p.Interval != 45*24*time.Hour || p.Label != "SYNTHETIC" {
		t.Fatalf("loaded %+v", p)
	}
}

func TestEveryMemberOfTheRotationPolicyIsRequired(t *testing.T) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal([]byte(goodPolicy), &members); err != nil {
		t.Fatal(err)
	}
	for m := range members {
		without := map[string]json.RawMessage{}
		for k, v := range members {
			if k != m {
				without[k] = v
			}
		}
		doc, _ := json.Marshal(without)
		if _, err := LoadRotationPolicy(doc); err == nil {
			t.Errorf("a policy with no %s was accepted: there must be no default", m)
		}
	}
}

// The ceiling is a quarter (A1899, A2146): 90 days is allowed, one day more is not; zero, negative, fractional and absent are refused.
func TestTheRotationIntervalIsAboveZeroAndAtMostTheCeiling(t *testing.T) {
	if MaxRotationInterval != 90*24*time.Hour {
		t.Fatalf("the ceiling is %v", MaxRotationInterval)
	}
	for days, ok := range map[string]bool{"1": true, "89": true, "90": true, "91": false, "0": false, "-1": false, "60.5": false, "\"60\"": false, "null": false, "1e2": false, "9999999999999": false} {
		doc := `{"schema_version":"1.0","label":"SYNTHETIC","rotation_interval_days":` + days + `,"source":"s"}`
		_, err := LoadRotationPolicy([]byte(doc))
		if (err == nil) != ok {
			t.Errorf("rotation_interval_days %s: err=%v want ok=%v", days, err, ok)
		}
	}
}

func TestThePolicyIsStrict(t *testing.T) {
	for name, doc := range map[string]string{
		"unknown member":  strings.Replace(goodPolicy, `"source"`, `"extra":1,"source"`, 1),
		"trailing data":   goodPolicy + `{}`,
		"empty label":     strings.Replace(goodPolicy, `"SYNTHETIC"`, `""`, 1),
		"empty source":    strings.Replace(goodPolicy, `"test value, not a proposal"`, `""`, 1),
		"wrong schema":    strings.Replace(goodPolicy, `"1.0"`, `"2.0"`, 1),
		"not json":        `rotation: 45`,
		"empty":           ``,
		"duplicate field": strings.Replace(goodPolicy, `"rotation_interval_days":45`, `"rotation_interval_days":45,"rotation_interval_days":46`, 1),
	} {
		if _, err := LoadRotationPolicy([]byte(doc)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// A real tenant does not run on a policy labelled SYNTHETIC (bench values).
func TestARealTenantRefusesABenchPolicy(t *testing.T) {
	p, err := LoadRotationPolicy([]byte(goodPolicy))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Check(true); err == nil {
		t.Fatal("a real tenant ran on a SYNTHETIC policy")
	}
	if err := p.Check(false); err != nil {
		t.Fatal(err)
	}
}

// A2146: 60 days is the Founder's choice and lives in the setup file. No non-test file of the packages that hold a rotation value contains it, so it cannot be a default in code.
func TestTheFoundersSixtyDaysIsNotInCode(t *testing.T) {
	re := regexp.MustCompile(`\b60\b`)
	for _, root := range []string{".", "../../../trust/keycustody", "../managed", "../rotation", "../managedcustody"} {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			b, rerr := os.ReadFile(p)
			if rerr != nil {
				return rerr
			}
			if re.Match(b) {
				t.Errorf("%s contains the number 60: the rotation interval is a setting, never a default", p)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// The bench setup file records the Founder's choice, labelled, and passes the same check. The file is the only place the value is written.
func TestTheBenchSetupFileRecordsTheFoundersChoice(t *testing.T) {
	b, err := os.ReadFile("../../../../../deploy/compose/bench-key-rotation.json")
	if err != nil {
		t.Fatal(err)
	}
	p, err := LoadRotationPolicy(b)
	if err != nil {
		t.Fatal(err)
	}
	if p.Label != "SYNTHETIC" || !strings.Contains(p.Source, "Founder choice A2146") || p.Interval <= 0 || p.Interval > MaxRotationInterval {
		t.Fatalf("the bench file is %+v", p)
	}
}

// A2402: the rotation interval (the Founder's 60 days) and the ceiling (90 days) arrive by configuration; an absent, empty or null document is refused, so the code cannot run on a default.
func TestAnAbsentOrEmptyRotationPolicyIsRefused(t *testing.T) {
	for _, doc := range []string{"", " ", "{}", "null", "[]", `{"rotation_interval_days":60}`} {
		if _, err := LoadRotationPolicy([]byte(doc)); err == nil {
			t.Errorf("the document %q was accepted: there must be no default interval", doc)
		}
	}
	if err := (RotationPolicy{}).Check(false); err == nil {
		t.Error("a zero policy passed Check: an unset interval must be refused")
	}
}
