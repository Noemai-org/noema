package webhook_test

// CON-15 (INV-38, AGENT-13, AGENT-16): what the connector refuses to start with. SYNTHETIC.

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/webhook"
)

func TestBindRefusesAnotherReceiverAndACredentialThatDoesNotWork(t *testing.T) {
	s := startSim(t)
	raw, err := os.ReadFile(s.file("HOOK_SECRET"))
	if err == nil {
		err = os.WriteFile(s.file("COPY"), raw, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*webhook.Config){
		"another system":         func(c *webhook.Config) { c.System = "another" },
		"another account":        func(c *webhook.Config) { c.Account = "another" },
		"a wrong status token":   func(c *webhook.Config) { c.StatusTokenFile = s.file("BENCH_CREDENTIAL") },
		"a wrong receipt secret": func(c *webhook.Config) { c.ReceiptSecretFile = s.file("BENCH_CREDENTIAL") },
		"no signing secret":      func(c *webhook.Config) { c.SigningSecretFile = s.file("NOTHING") },
		"one word in two credentials": func(c *webhook.Config) {
			c.StatusTokenFile, c.SigningSecretFile = s.file("STATUS_TOKEN"), s.file("COPY")
			c.ReceiptSecretFile = s.file("HOOK_SECRET")
		},
	} {
		cfg := config(s, s.url, 5*time.Second)
		change(&cfg)
		e, err := webhook.New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.Bind(context.Background()); err == nil || strings.Contains(err.Error(), "SYNTHETIC-") {
			t.Errorf("%s: %v", name, err)
		}
		if o := send(e, request("hof_A1", key, none)); o.Code != "NOT_BOUND" || s.count() != 0 {
			t.Errorf("%s: %+v", name, o)
		}
	}
}

func TestAnIncompleteOrUnsafeConfigurationIsRefused(t *testing.T) {
	s := startSim(t)
	absence := func(a webhook.Absence) func(*webhook.Config) { return func(c *webhook.Config) { c.Absence = &a } }
	for name, change := range map[string]func(*webhook.Config){
		"plain http outside the simulator":   func(c *webhook.Config) { c.Synthetic = false },
		"another host":                       func(c *webhook.Config) { c.Host = "example.invalid" },
		"no host":                            func(c *webhook.Config) { c.Host = "" },
		"a user in the address":              func(c *webhook.Config) { c.BaseURL = strings.Replace(c.BaseURL, "http://", "http://u@", 1) },
		"another scheme":                     func(c *webhook.Config) { c.BaseURL = strings.Replace(c.BaseURL, "http://", "ftp://", 1) },
		"a query":                            func(c *webhook.Config) { c.BaseURL += "?a=b" },
		"no tenant":                          func(c *webhook.Config) { c.Tenant = "" },
		"no system":                          func(c *webhook.Config) { c.System = "" },
		"no account":                         func(c *webhook.Config) { c.Account = "" },
		"no timeout":                         func(c *webhook.Config) { c.Timeout = 0 },
		"no answer size":                     func(c *webhook.Config) { c.MaxAnswerBytes = 0 },
		"no clock":                           func(c *webhook.Config) { c.Clock = nil },
		"no signing secret":                  func(c *webhook.Config) { c.SigningSecretFile = "" },
		"one file for two credentials":       func(c *webhook.Config) { c.StatusTokenFile = c.ReceiptSecretFile },
		"an absence with no window":          absence(webhook.Absence{SoleSender: true}),
		"an absence with another sender":     absence(webhook.Absence{ReplayWindow: time.Minute}),
		"an absence with a part of a second": absence(webhook.Absence{ReplayWindow: 1500 * time.Millisecond, SoleSender: true}),
		"an absence with a negative lag":     absence(webhook.Absence{ReplayWindow: time.Minute, StatusLag: -time.Second, SoleSender: true}),
		"an absence beyond a year":           absence(webhook.Absence{ReplayWindow: 366 * 24 * time.Hour, SoleSender: true}),
	} {
		cfg := config(s, s.url, time.Second)
		change(&cfg)
		if _, err := webhook.New(cfg); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	cfg := config(s, "https://desk.example.invalid", time.Second)
	cfg.Synthetic = false
	if _, err := webhook.New(cfg); err != nil {
		t.Errorf("https on the configured host: %v", err)
	}
}
