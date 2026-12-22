package main

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
)

// A1405 (diagnostics, log only): a run that fails with one of the orchestrator's own sentinel errors names that sentinel, a static program constant, and nothing else of the error.
func TestAFailedRunNamesTheOrchestratorSentinelAndNeverTheRequestText(t *testing.T) {
	var buf bytes.Buffer
	report := surfaceRunFailed(slog.New(slog.NewJSONHandler(&buf, nil)))
	report("inv_x", fmt.Errorf("the write path: %w", orchestrator.ErrBadPortAnswer))
	out := buf.String()
	if !strings.Contains(out, `"error_sentinel":"ErrBadPortAnswer"`) {
		t.Fatalf("the sentinel is not named: %s", out)
	}
	if strings.Contains(out, "write path: orchestrator") {
		t.Fatalf("request text reached the log: %s", out)
	}
	buf.Reset()
	report("inv_y", errors.New("some other error with 99999"))
	if strings.Contains(buf.String(), "error_sentinel\":\"Err") || strings.Contains(buf.String(), "99999") {
		t.Fatalf("an unknown error must name no sentinel and keep its text out: %s", buf.String())
	}
}
