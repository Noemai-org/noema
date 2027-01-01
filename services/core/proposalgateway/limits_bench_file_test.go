package proposalgateway

// A2399 (the Founder's ruling of 29 Dec 2026), AGENT-16, A2101: the bench copy of the six agent-edge limits. The values are SYNTHETIC and bench only: 12 requests, 8 target
// denials and 6 security events, each in 60 s. The file lives in the bench overlay's folder, never in a file the core reads by default, and the loader still refuses a missing,
// zero or negative value. Each limit is tested at the value minus one, the value and the value plus one. SYNTHETIC data only (AGENT-25).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var benchLimitsFile = filepath.Join("..", "..", "..", "deploy", "compose", "agent-ingress", "edge-limits.bench.json")

func benchLimits(t *testing.T) Limits {
	t.Helper()
	f, err := os.Open(benchLimitsFile)
	if err != nil {
		t.Fatalf("the bench limits file cannot be opened: %v", err)
	}
	defer f.Close()
	l, err := LoadLimits(f)
	if err != nil {
		t.Fatalf("the bench limits file is refused by the loader: %v", err)
	}
	return l
}

func TestTheBenchLimitsFileCarriesTheApprovedValuesAndNoOther(t *testing.T) {
	want := Limits{AgentRequests: 12, AgentWindow: 60 * time.Second, TargetDenials: 8, DenialWindow: 60 * time.Second, SecurityEvents: 6, SecurityWindow: 60 * time.Second}
	if got := benchLimits(t); got != want {
		t.Fatalf("the bench file reads %+v, want the approved %+v", got, want)
	}
}

func TestEachBenchLimitIsOverAtTheValueAndNotBelowIt(t *testing.T) {
	l := benchLimits(t)
	for _, c := range []struct {
		name  string
		over  func(int) bool
		value int
	}{
		{"agent_requests", l.agentOver, l.AgentRequests},
		{"target_denials", l.targetOver, l.TargetDenials},
		{"security_events", l.securityOver, l.SecurityEvents},
	} {
		if c.over(c.value-1) || !c.over(c.value) || !c.over(c.value+1) {
			t.Errorf("%s=%d: over at %d is %v, at %d %v, at %d %v; want false, true, true", c.name, c.value, c.value-1, c.over(c.value-1), c.value, c.over(c.value), c.value+1, c.over(c.value+1))
		}
	}
}

func TestTheWindowsOfTheBenchFileCountBackSixtySecondsAndNoLess(t *testing.T) {
	l := benchLimits(t)
	at := time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
	for name, since := range map[string]time.Time{"agent": l.agentSince(at), "denial": l.denialSince(at), "security": l.securitySince(at)} {
		if !since.Equal(at.Add(-60 * time.Second)) {
			t.Errorf("%s window starts %v, want 60 s back", name, since)
		}
	}
}

func TestTheBenchFileLosesNoValueAndTheLoaderStillRefusesWhatIsMissingOrZero(t *testing.T) {
	raw, err := os.ReadFile(benchLimitsFile)
	if err != nil {
		t.Fatal(err)
	}
	doc := string(raw)
	for _, key := range []string{"agent_requests", "agent_window_s", "target_denials", "denial_window_s", "security_events", "security_window_s"} {
		if !strings.Contains(doc, `"`+key+`"`) {
			t.Fatalf("the bench file names no %s", key)
		}
		missing := strings.Replace(doc, `"`+key+`"`, `"x_`+key+`"`, 1)
		if _, err := LoadLimits(strings.NewReader(missing)); err == nil {
			t.Errorf("a file with %s missing was accepted", key)
		}
		for _, bad := range []string{"0", "-1", "null", `"60"`} {
			v := regexpValue(t, doc, key)
			broken := strings.Replace(doc, `"`+key+`": `+v, `"`+key+`": `+bad, 1)
			if broken == doc {
				t.Fatalf("could not break %s in the bench file", key)
			}
			if _, err := LoadLimits(strings.NewReader(broken)); err == nil {
				t.Errorf("%s = %s was accepted", key, bad)
			}
		}
	}
}

// regexpValue is the text of a setting's value in the document, as written.
func regexpValue(t *testing.T, doc, key string) string {
	t.Helper()
	i := strings.Index(doc, `"`+key+`": `)
	if i < 0 {
		t.Fatalf("the bench file writes no `%s: ` member", key)
	}
	rest := doc[i+len(key)+4:]
	j := strings.IndexAny(rest, ",\n}")
	return strings.TrimSpace(rest[:j])
}
