package main

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	interpreterport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/interpreter"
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
	p.Stopped("UNKNOWN", "7 FAIL not_built", []string{"INTERNAL_ERROR"}, fmt.Errorf("read: %w", errors.New("secret 1234567890")))
	for _, want := range []string{"trust decision not recorded", "UNKNOWN", "7 FAIL not_built", "INTERNAL_ERROR"} {
		if !strings.Contains(buf.String(), want) {
			t.Fatalf("log %q lacks %q", buf.String(), want)
		}
	}
	for _, want := range []string{`"error_layers":"read:"`, `"error_leaf_class":"*errors.errorString"`} {
		if !strings.Contains(buf.String(), want) {
			t.Fatalf("log %q lacks %q (A1310)", buf.String(), want)
		}
	}
	if strings.Contains(buf.String(), "secret") || strings.Contains(buf.String(), "1234567890") {
		t.Fatalf("the error's message reached the log: %q", buf.String())
	}
}

func TestANilLoggerLeavesTrustAsItIs(t *testing.T) {
	if p, _ := reportUnrecordedDecisions(trustport.Port{}, nil).(trustport.Port); p.Stopped != nil {
		t.Fatal("a hook with no logger")
	}
}

// SYNTHETIC. A1401: the composed Interpreter port says which required slots of which node are not resolved, in names and a count; a nil logger or another Interpreter is left as it is. Proves AGENT-13.
func TestTheComposedInterpreterPortIsLeftAloneWithoutALoggerOrWhenItIsNotThePort(t *testing.T) {
	port := &interpreterport.Port{}
	if got := reportStalledTurns(port, nil); got != orchestrator.Interpreter(port) {
		t.Fatalf("a nil logger changed the port: %T", got)
	}
	var other orchestrator.Interpreter
	if got := reportStalledTurns(other, slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))); got != nil {
		t.Fatalf("another Interpreter was changed: %T", got)
	}
	if got, ok := reportStalledTurns(port, slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))).(*interpreterport.Port); !ok || got == port {
		t.Fatalf("no copy with the report set: %T", got)
	}
}
