package clocks_test

// REQ-TRU-006, REQ-AUD-001 (PERD 23.5, 32.1; A1862, A1887, A1975): the payload of SLA_EVALUATED is the clock and its phase, as integers and strings. Every value is SYNTHETIC.

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/clocks"
)

func TestEventPayloadCarriesTheClockAsIntegersAndStringsAndNothingElse(t *testing.T) { // the member set is exact, so a queue or a priority cannot come back (A1887)
	started, deadline, remaining := int64(1_000), int64(1_000)+duration, int64(100)
	st := clocks.Status{ClockID: "syn.clock.test_72h", Label: contracts.ClockV1LabelSYNTHETIC, StartedAt: &started, DeadlineAt: &deadline, Elapsed: duration - 100, Remaining: &remaining, Phase: clocks.AtRisk}
	want := map[string]any{
		"clock_id": "syn.clock.test_72h", "label": "SYNTHETIC", "phase": "AT_RISK", "started_at": started, "deadline_at": deadline,
		"elapsed": duration - 100, "remaining": remaining,
	}
	if got := st.EventPayload(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
}

func TestEventPayloadOfAClockNotStartedAssumesNothing(t *testing.T) { // PERD 23.5: a missing anchor is never assumed
	st, err := clocks.Evaluate(clock(contracts.ClockV1LabelSYNTHETIC), nil, 5_000, quarter)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"clock_id": "syn.clock.test_72h", "label": "SYNTHETIC", "phase": "NOT_STARTED", "elapsed": int64(0)}
	if got := st.EventPayload(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
}

func TestTheClockCodeReadsNoClockAndDoesNoIO(t *testing.T) { // INV-21, INV-14, AGENT-16
	for _, f := range []string{"clocks.go", "event.go"} {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, banned := range []string{"time.Now", "\"time\"", "math/rand", "net/http", "database/sql", "pgx"} {
			if strings.Contains(string(src), banned) {
				t.Errorf("%s contains %q", f, banned)
			}
		}
	}
}
