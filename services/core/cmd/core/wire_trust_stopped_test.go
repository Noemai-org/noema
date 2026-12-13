package main

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
)

// SYNTHETIC fixtures only (AGENT-25). A1264: the composed Trust port logs where an unrecorded decision stopped. Proves REQ-TRU-002, AGENT-13.
func TestTheComposedTrustPortLogsAnUnrecordedDecision(t *testing.T) {
	var buf bytes.Buffer
	got := reportUnrecordedDecisions(trustport.Port{}, slog.New(slog.NewJSONHandler(&buf, nil)))
	p, ok := got.(trustport.Port)
	if !ok || p.Stopped == nil {
		t.Fatalf("no hook: %T", got)
	}
	p.Stopped("UNKNOWN", "7 FAIL not_built", []string{"INTERNAL_ERROR"})
	for _, want := range []string{"trust decision not recorded", "UNKNOWN", "7 FAIL not_built", "INTERNAL_ERROR"} {
		if !strings.Contains(buf.String(), want) {
			t.Fatalf("log %q lacks %q", buf.String(), want)
		}
	}
}

func TestANilLoggerLeavesTrustAsItIs(t *testing.T) {
	if p, _ := reportUnrecordedDecisions(trustport.Port{}, nil).(trustport.Port); p.Stopped != nil {
		t.Fatal("a hook with no logger")
	}
}
