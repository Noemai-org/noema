package intake_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/intake"
)

type expiryLimits struct {
	ms  int
	err error
}

func (e expiryLimits) ClarificationExpiryMS() (int, error) { return e.ms, e.err }

// A803 item 1, A808: a question's expiry is the pack's clarification expiry, read through the accessor; nothing here holds a number.
func TestTheQuestionExpiryIsThePacksClarificationExpiry(t *testing.T) {
	le := intake.LimitsExpiry{Limits: func(context.Context, string) (intake.ExpiryLimits, error) { return expiryLimits{ms: 259200000}, nil }}
	got, err := le.Expiry(context.Background(), "ten_demo")
	if err != nil || got != 72*time.Hour {
		t.Errorf("expiry %v, %v; want 72h", got, err)
	}
}

func TestAnExpiryThatCannotBeReadIsAnErrorAndNeverAZeroOrADefault(t *testing.T) { // INV-16
	boom := errors.New("no limits")
	for name, le := range map[string]intake.LimitsExpiry{
		"no limits for the tenant": {Limits: func(context.Context, string) (intake.ExpiryLimits, error) { return nil, boom }},
		"an accessor that fails":   {Limits: func(context.Context, string) (intake.ExpiryLimits, error) { return expiryLimits{err: boom}, nil }},
		"a zero expiry":            {Limits: func(context.Context, string) (intake.ExpiryLimits, error) { return expiryLimits{ms: 0}, nil }},
		"a negative expiry":        {Limits: func(context.Context, string) (intake.ExpiryLimits, error) { return expiryLimits{ms: -5}, nil }},
		"no lookup":                {},
	} {
		if got, err := le.Expiry(context.Background(), "ten_demo"); err == nil || got != 0 {
			t.Errorf("%s: %v, %v; want an error and no duration", name, got, err)
		}
	}
	for name, le := range map[string]intake.LimitsExpiry{
		"no limits for the tenant": {Limits: func(context.Context, string) (intake.ExpiryLimits, error) { return nil, boom }},
		"an accessor that fails":   {Limits: func(context.Context, string) (intake.ExpiryLimits, error) { return expiryLimits{err: boom}, nil }},
	} {
		if _, err := le.Expiry(context.Background(), "ten_demo"); !errors.Is(err, boom) {
			t.Errorf("%s: error %v; want the cause kept", name, err)
		}
	}
}
