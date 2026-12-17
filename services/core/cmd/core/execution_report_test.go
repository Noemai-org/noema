package main

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

type stubController struct{ out controller.Outcome }

func (s stubController) Execute(context.Context, string, string) (controller.Outcome, error) {
	return s.out, nil
}

// A1405 (diagnostics, log only): an Execute that does not dispatch says why, by the void reason or the held slot code, never by an identifier or a value.
func TestAnExecuteThatDoesNotDispatchNamesItsReasonCode(t *testing.T) {
	var buf bytes.Buffer
	l := slog.New(slog.NewJSONHandler(&buf, nil))
	for want, out := range map[string]controller.Outcome{
		`"void":"STATE_CHANGED"`:      {Void: controller.VoidStateChanged},
		`"slot_held":"VERIFY_BY_KEY"`: {SlotHeld: "VERIFY_BY_KEY"},
		`"budget_spent":true`:         {BudgetSpent: true},
	} {
		buf.Reset()
		if _, err := (reportingController{inner: stubController{out}, log: l}).Execute(context.Background(), "ten_x", "grt_secret_1"); err != nil {
			t.Fatal(err)
		}
		got := buf.String()
		if !strings.Contains(got, want) || !strings.Contains(got, "execute did not dispatch") {
			t.Fatalf("want %s in %s", want, got)
		}
		if strings.Contains(got, "grt_secret_1") || strings.Contains(got, "ten_x") {
			t.Fatalf("an identifier reached the log: %s", got)
		}
	}
	buf.Reset()
	_, _ = (reportingController{inner: stubController{controller.Outcome{Receipt: &controller.Receipt{}}}, log: l}).Execute(context.Background(), "t", "g")
	if buf.Len() != 0 {
		t.Fatalf("a dispatched write logs nothing here: %s", buf.String())
	}
}
