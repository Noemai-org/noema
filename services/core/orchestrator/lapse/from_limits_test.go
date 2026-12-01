package lapse_test

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/lapse"
)

type fakeLimits struct {
	options, dormancy, expiry int
	err                       error // every accessor
	errOn                     string
}

func (f fakeLimits) fail(which string) error {
	if f.err != nil && (f.errOn == "" || f.errOn == which) {
		return f.err
	}
	return nil
}
func (f fakeLimits) ClarificationOptionsExpiryMS() (int, error) { return f.options, f.fail("options") }
func (f fakeLimits) ClarificationDormancyMS() (int, error)      { return f.dormancy, f.fail("dormancy") }
func (f fakeLimits) ClarificationExpiryMS() (int, error)        { return f.expiry, f.fail("expiry") }

// REQ-AMB-006, A803 item 1, A808: the Config is built from the pack's three times, read through the accessors; the lapse package holds no number.
func TestTheConfigIsBuiltFromThePacksThreeTimes(t *testing.T) {
	c, err := lapse.FromLimits(fakeLimits{options: 600000, dormancy: 1800000, expiry: 259200000})
	if err != nil {
		t.Fatalf("FromLimits: %v", err)
	}
	if c.OptionsTTL != 10*time.Minute || c.DormantAfter != 30*time.Minute || c.ExpireAfter != 72*time.Hour {
		t.Errorf("config %+v; want 10 minutes, 30 minutes and 72 hours", c)
	}
}

func TestAnAccessorThatCannotAnswerGivesNoConfig(t *testing.T) { // INV-16: fail closed
	boom := errors.New("not loaded")
	c, err := lapse.FromLimits(fakeLimits{options: 600000, dormancy: 1800000, expiry: 259200000, err: boom})
	if !errors.Is(err, boom) {
		t.Errorf("error %v; want the accessor's own error", err)
	}
	if c != (lapse.Config{}) {
		t.Errorf("config %+v; want none", c)
	}
}

func TestEachAccessorThatCannotAnswerAloneGivesNoConfig(t *testing.T) {
	boom := errors.New("not loaded")
	for _, which := range []string{"options", "dormancy", "expiry"} {
		c, err := lapse.FromLimits(fakeLimits{options: 600000, dormancy: 1800000, expiry: 259200000, err: boom, errOn: which})
		if !errors.Is(err, boom) || c != (lapse.Config{}) {
			t.Errorf("%s: %+v, %v; want the accessor's error and no config", which, c, err)
		}
	}
}

func TestTimesThatAreNotPositiveAndOrderedGiveNoConfig(t *testing.T) { // the order of A808, checked again where the timer is built
	for name, f := range map[string]fakeLimits{
		"zero options":           {0, 1800000, 259200000, nil, ""},
		"negative dormancy":      {600000, -1, 259200000, nil, ""},
		"dormancy over expiry":   {600000, 259200000, 1800000, nil, ""},
		"dormancy equals expiry": {600000, 259200000, 259200000, nil, ""},
		"options over dormancy":  {2000000, 1800000, 259200000, nil, ""},
	} {
		if c, err := lapse.FromLimits(f); !errors.Is(err, lapse.ErrConfig) || c != (lapse.Config{}) {
			t.Errorf("%s: %+v, %v; want ErrConfig and no config", name, c, err)
		}
	}
}
