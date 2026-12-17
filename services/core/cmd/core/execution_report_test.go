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

// A1405 (diagnostics, log only): a revalidation that does not pass names the facts that changed and no value.
func TestARevalidationThatDoesNotPassNamesTheChangedFactsAndNeverAValue(t *testing.T) {
	var buf bytes.Buffer
	l := slog.New(slog.NewJSONHandler(&buf, nil))
	inner := stubReval{rev: controller.Revalidation{Passed: false, ChangedFacts: []string{"case_status", "ownership"}}}
	rev, err := (reportingRevalidator{inner: inner, log: l}).Revalidate(context.Background(), controller.Grant{GrantID: "grt_secret_1"}, controller.PlanStep{RevalidationReads: []string{"case_status"}})
	if err != nil || rev.Passed {
		t.Fatalf("the answer changed: %+v %v", rev, err)
	}
	out := buf.String()
	if !strings.Contains(out, `"changed_facts":"case_status,ownership"`) || !strings.Contains(out, `"declared_reads":"case_status"`) || strings.Contains(out, "grt_secret_1") {
		t.Fatalf("unexpected line: %s", out)
	}
	buf.Reset()
	_, _ = (reportingRevalidator{inner: stubReval{rev: controller.Revalidation{Passed: true}}, log: l}).Revalidate(context.Background(), controller.Grant{}, controller.PlanStep{})
	if buf.Len() != 0 {
		t.Fatalf("a pass logs nothing: %s", buf.String())
	}
}

type stubReval struct{ rev controller.Revalidation }

func (s stubReval) Revalidate(context.Context, controller.Grant, controller.PlanStep) (controller.Revalidation, error) {
	return s.rev, nil
}

// A1405: the shape of a version token is named, never its value.
func TestATokenFormNamesTheShapeAndNeverTheValue(t *testing.T) {
	for in, want := range map[string]string{"": "none", "v7": "short", strings.Repeat("a1", 32): "hex64", strings.Repeat("Zz", 20): "other"} {
		if got := tokenForm(in); got != want {
			t.Errorf("%q: %s, want %s", in, got, want)
		}
	}
}
