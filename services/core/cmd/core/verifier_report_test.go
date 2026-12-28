package main

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	outcomeverifier "github.com/Noemai-org/noema/services/core/outcome/verifier"
)

type stubVerifier struct{ res outcomeverifier.Result }

func (s stubVerifier) Verify(context.Context, outcomeverifier.Request) (outcomeverifier.Result, error) {
	return s.res, nil
}

// A1405 (diagnostics, log only): a verdict is logged with its fixed reason code, and with no identifier or value; the answer is the inner verifier's, unchanged.
func TestAVerdictIsLoggedWithItsReasonCodeAndTheAnswerIsUnchanged(t *testing.T) {
	var buf bytes.Buffer
	in := outcomeverifier.Result{VerdictID: "vdt_secret_1", Verdict: outcomeverifier.NotAchieved, Reason: outcomeverifier.Reason("EFFECT_NOT_FOUND")}
	got, err := (reportingVerifier{inner: stubVerifier{in}, log: slog.New(slog.NewJSONHandler(&buf, nil))}).Verify(context.Background(), outcomeverifier.Request{TenantID: "ten_x"})
	if err != nil || got != in {
		t.Fatalf("the answer changed: %v %v", got, err)
	}
	out := buf.String()
	if !strings.Contains(out, `"reason":"EFFECT_NOT_FOUND"`) || !strings.Contains(out, `"verdict":"NOT_ACHIEVED"`) {
		t.Fatalf("the verdict is not named: %s", out)
	}
	if strings.Contains(out, "vdt_secret_1") || strings.Contains(out, "ten_x") {
		t.Fatalf("an identifier reached the log: %s", out)
	}
}
