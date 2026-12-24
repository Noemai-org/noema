package main

// A1316, AGENT-13: when a verification is refused, the log line names the sentinel that refused it and never its message. SYNTHETIC identifiers.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/request"
	"github.com/Noemai-org/noema/services/core/workflows"
)

type refusingVerifier struct{ err error }

func (r refusingVerifier) VerifyGrant(context.Context, workflows.VerifyRequest) (string, error) {
	return "", r.err
}

func TestARefusedVerificationIsLoggedByTheNameOfItsSentinelAndNeverByItsMessage(t *testing.T) {
	for name, err := range map[string]error{
		"the pack gives no outcome":          fmt.Errorf("request: the pack's outcome: %w", ErrOutcomeBinding),
		"a binding the inputs cannot supply": fmt.Errorf("variable %q: %w", "case_id", request.ErrBinding),
	} {
		var buf bytes.Buffer
		l := loggedVerifier{inner: refusingVerifier{err}, log: slog.New(slog.NewJSONHandler(&buf, nil))}
		if _, got := l.VerifyGrant(context.Background(), workflows.VerifyRequest{GrantID: "grt_1"}); !errors.Is(got, err) {
			t.Fatalf("%s: the refusal is not passed on: %v", name, got)
		}
		out := buf.String()
		want := map[string]string{"the pack gives no outcome": "ErrOutcomeBinding", "a binding the inputs cannot supply": "request.ErrBinding"}[name]
		if !strings.Contains(out, want) {
			t.Errorf("%s: the log %q does not name %s", name, out, want)
		}
		if strings.Contains(out, "the pack gives no outcome for this capability") || strings.Contains(out, "cannot be built from the inputs") || strings.Contains(out, `"case_id"`) {
			t.Errorf("%s: the log carries the message: %q", name, out)
		}
	}
	if sentinelName(errors.New("anything else")) != "none" {
		t.Error("an error that wraps no sentinel is named none")
	}
}
