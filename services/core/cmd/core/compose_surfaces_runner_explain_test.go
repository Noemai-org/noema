package main

import (
	"errors"
	"fmt"
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation/factsource/rowreader"
)

// gw1-run-21 (REQ-EXP-001; AGENT-13): a run that failed in the explanation's fact source said only `explanation: facts:` and a bare error. Each refusal of the fact source is named by a fixed word, never by
// its text, so the log says which rows the source could not agree on.
func TestARunThatFailedInTheExplanationsFactsNamesTheRefusalByAFixedWord(t *testing.T) {
	for want, err := range map[string]error{
		"EXPLAIN_NO_VERDICT": rowreader.ErrNoVerdict, "EXPLAIN_LOCALE": rowreader.ErrLocale, "EXPLAIN_MISMATCH": rowreader.ErrMismatch, "EXPLAIN_AMBIGUOUS": rowreader.ErrAmbiguous,
		"EXPLAIN_NO_CLASSIFICATION": rowreader.ErrNoClassification, "EXPLAIN_NOT_FOUND": rowreader.ErrNotFound, "EXPLAIN_STORE": rowreader.ErrStore, "EXPLAIN_NO_LOGIN": rowreader.ErrNoLogin,
		"EXPLAIN_BAD_REQUEST": rowreader.ErrBadRequest, "EXPLAIN_READ": rowreader.ErrRead, "EXPLAIN_CONFIG": rowreader.ErrConfig,
	} {
		wrapped := fmt.Errorf("orchestrator: explain: %w", fmt.Errorf("explanation: facts: %w", err))
		if got := runSentinelName(wrapped); got != want {
			t.Errorf("%v is named %q, want %q", err, got, want)
		}
	}
	if runSentinelName(errors.New("anything else")) != "none" {
		t.Error("an unknown error is none")
	}
}
