package main

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation"
)

// A1538 (observe first), REQ-EXP-002: a blocked explanation leaves its rule codes in the core's log, in fixed words, so a run's artifact says why the text was withheld; never the text.
func TestABlockedExplanationLogsItsRuleCodesAndNothingElse(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	logBlocked(explanation.Explanation{Blocked: true, Rules: []string{"NO_TEMPLATE", "SLOT_UNRESOLVED"}, Text: "private words"})
	out := buf.String()
	if !strings.Contains(out, `"msg":"explanation blocked"`) || !strings.Contains(out, "NO_TEMPLATE,SLOT_UNRESOLVED") {
		t.Fatalf("the blocked explanation is not logged with its rule codes: %s", out)
	}
	if strings.Contains(out, "private words") {
		t.Fatalf("the log carries the text: %s", out)
	}
	buf.Reset()
	logBlocked(explanation.Explanation{Text: "rendered"})
	if buf.Len() != 0 {
		t.Fatalf("an explanation that was not blocked is logged: %s", buf.String())
	}
}
