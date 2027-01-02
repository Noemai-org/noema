package proposalgateway

// BEN-39 P7 (A2101, AGENT-16, INV-21): the loader of the agent-edge limits. The numbers in these tests are SYNTHETIC test inputs (AGENT-25): they prove the loader reads
// what it is given and refuses what it is not given. They are not settings and are not a default of any deployment.

import (
	"errors"
	"strings"
	"testing"
	"time"
)

const syntheticLimits = `{"agent_requests":7,"agent_window_s":11,"target_denials":5,"denial_window_s":13,"security_events":3,"security_window_s":17}`

func TestTheLoaderReadsEverySettingItIsGiven(t *testing.T) {
	l, err := LoadLimits(strings.NewReader(syntheticLimits))
	if err != nil {
		t.Fatalf("a complete document was refused: %v", err)
	}
	want := Limits{AgentRequests: 7, AgentWindow: 11 * time.Second, TargetDenials: 5, DenialWindow: 13 * time.Second, SecurityEvents: 3, SecurityWindow: 17 * time.Second}
	if l != want {
		t.Fatalf("read %+v, want %+v", l, want)
	}
	if err := l.Valid(); err != nil {
		t.Fatalf("what the loader returns is not Valid: %v", err)
	}
}

func TestTheLoaderRefusesAMissingOrNonPositiveSettingAndInventsNone(t *testing.T) {
	for name, doc := range map[string]string{
		"empty document":               ``,
		"empty object":                 `{}`,
		"agent_requests missing":       `{"agent_window_s":11,"target_denials":5,"denial_window_s":13,"security_events":3,"security_window_s":17}`,
		"agent_window_s missing":       `{"agent_requests":7,"target_denials":5,"denial_window_s":13,"security_events":3,"security_window_s":17}`,
		"target_denials missing":       `{"agent_requests":7,"agent_window_s":11,"denial_window_s":13,"security_events":3,"security_window_s":17}`,
		"denial_window_s missing":      `{"agent_requests":7,"agent_window_s":11,"target_denials":5,"security_events":3,"security_window_s":17}`,
		"security_events missing":      `{"agent_requests":7,"agent_window_s":11,"target_denials":5,"denial_window_s":13,"security_window_s":17}`,
		"security_window_s missing":    `{"agent_requests":7,"agent_window_s":11,"target_denials":5,"denial_window_s":13,"security_events":3}`,
		"agent_requests zero":          `{"agent_requests":0,"agent_window_s":11,"target_denials":5,"denial_window_s":13,"security_events":3,"security_window_s":17}`,
		"agent_window_s negative":      `{"agent_requests":7,"agent_window_s":-1,"target_denials":5,"denial_window_s":13,"security_events":3,"security_window_s":17}`,
		"target_denials zero":          `{"agent_requests":7,"agent_window_s":11,"target_denials":0,"denial_window_s":13,"security_events":3,"security_window_s":17}`,
		"denial_window_s zero":         `{"agent_requests":7,"agent_window_s":11,"target_denials":5,"denial_window_s":0,"security_events":3,"security_window_s":17}`,
		"security_events negative":     `{"agent_requests":7,"agent_window_s":11,"target_denials":5,"denial_window_s":13,"security_events":-3,"security_window_s":17}`,
		"security_window_s zero":       `{"agent_requests":7,"agent_window_s":11,"target_denials":5,"denial_window_s":13,"security_events":3,"security_window_s":0}`,
		"a setting that is null":       `{"agent_requests":null,"agent_window_s":11,"target_denials":5,"denial_window_s":13,"security_events":3,"security_window_s":17}`,
		"a setting that is a string":   `{"agent_requests":"7","agent_window_s":11,"target_denials":5,"denial_window_s":13,"security_events":3,"security_window_s":17}`,
		"a setting that is a fraction": `{"agent_requests":7.5,"agent_window_s":11,"target_denials":5,"denial_window_s":13,"security_events":3,"security_window_s":17}`,
		"a window that overflows":      `{"agent_requests":7,"agent_window_s":9223372036854775807,"target_denials":5,"denial_window_s":13,"security_events":3,"security_window_s":17}`,
	} {
		l, err := LoadLimits(strings.NewReader(doc))
		if !errors.Is(err, ErrLimitsNotSet) {
			t.Errorf("%s: err %v, want ErrLimitsNotSet", name, err)
		}
		if l != (Limits{}) {
			t.Errorf("%s: the loader returned %+v with its refusal, want the zero value", name, l)
		}
	}
}

func TestTheLoaderRefusesAnUnknownSettingAndAnythingAfterTheDocument(t *testing.T) {
	for name, doc := range map[string]string{
		"an unknown setting": `{"agent_requests":7,"agent_window_s":11,"target_denials":5,"denial_window_s":13,"security_events":3,"security_window_s":17,"burst":2}`,
		"a repeated setting": `{"agent_requests":7,"agent_requests":8,"agent_window_s":11,"target_denials":5,"denial_window_s":13,"security_events":3,"security_window_s":17}`,
		"a second document":  syntheticLimits + syntheticLimits,
		"trailing text":      syntheticLimits + ` x`,
		"an array of one":    `[` + syntheticLimits + `]`,
		"not json":           `agent_requests=7`,
	} {
		if _, err := LoadLimits(strings.NewReader(doc)); !errors.Is(err, ErrLimitsNotSet) {
			t.Errorf("%s: err %v, want ErrLimitsNotSet", name, err)
		}
	}
}

func TestTheLoaderIsNotGivenADefaultByAnyOtherPath(t *testing.T) {
	if _, err := LoadLimits(strings.NewReader(``)); !errors.Is(err, ErrLimitsNotSet) {
		t.Fatalf("an empty reader is not a setting: %v", err)
	}
	var zero Limits
	if err := zero.Valid(); !errors.Is(err, ErrLimitsNotSet) {
		t.Fatalf("the zero Limits is valid: %v", err)
	}
}
