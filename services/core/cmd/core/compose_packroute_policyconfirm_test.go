package main

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/intake"
)

type servesConfirm struct{ serves bool }

func (servesConfirm) Status(context.Context, intake.AdmittedIntent, intake.FreshBinding) (intake.Confirmation, error) {
	return intake.Confirmation{}, nil
}
func (s servesConfirm) ServesPolicyConfirm() bool { return s.serves }

type plainConfirm struct{}

func (plainConfirm) Status(context.Context, intake.AdmittedIntent, intake.FreshBinding) (intake.Confirmation, error) {
	return intake.Confirmation{}, nil
}

// A1565 (REQ-TRU-015; INV-17, EC-E16): the routed Confirmations port says it records a policy CONFIRM only when every pack's own port does and there is at least one; one that does not, or none, keeps the CONFIRM terminal.
func TestTheRoutedConfirmationsServeAPolicyConfirmOnlyWhenEveryPackDoes(t *testing.T) {
	for _, c := range []struct {
		name string
		by   map[string]decisionParts
		want bool
	}{
		{"every pack serves it", map[string]decisionParts{"a@1": {Confirmations: servesConfirm{true}}, "b@1": {Confirmations: servesConfirm{true}}}, true},
		{"one pack does not say so", map[string]decisionParts{"a@1": {Confirmations: servesConfirm{true}}, "b@1": {Confirmations: plainConfirm{}}}, false},
		{"one pack says no", map[string]decisionParts{"a@1": {Confirmations: servesConfirm{false}}}, false},
		{"one pack has no port", map[string]decisionParts{"a@1": {}}, false},
		{"no pack", map[string]decisionParts{}, false},
	} {
		r := &routedDecisions{byRef: c.by}
		if got := r.ServesPolicyConfirm(); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
