package handoffconn_test

// EXE-18 (AGENT-13, AGENT-16, INV-12): the targets file is closed, one bad target refuses it, and an error names the setting and never a value. SYNTHETIC.

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/handoffconn"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

const (
	good = `{"tenant_id":"ten_synthetic01","connector_id":"main-desk","kind":"notebook","config":{"page":"one"}}`
	head = `{"schema_version":"1.0","targets":[`
)

func load(t *testing.T, content string) (*handoffconn.Registry, []string, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "SYNTHETIC-path")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return handoffconn.Load(func(name string) string { return map[string]string{"NOEMA_HANDOFF_TARGETS_FILE": path}[name] }, (&notebook{}).Builders(), clock.NewManual(start))
}

func TestAnUnsetSettingIsAnEmptyRegistryThatIsReported(t *testing.T) {
	r, missing, err := handoffconn.Load(func(string) string { return "" }, (&notebook{}).Builders(), clock.NewManual(start))
	if err != nil || r == nil || r.Len() != 0 || len(missing) != 1 || missing[0] != "NOEMA_HANDOFF_TARGETS_FILE" {
		t.Fatalf("%v %v %v", r, missing, err)
	}
	if _, ok := r.Connector("ten_synthetic01", "main-desk"); ok {
		t.Error("an empty registry has a connector")
	}
	if _, ok := (*handoffconn.Registry)(nil).Connector("ten_synthetic01", "main-desk"); ok {
		t.Error("no registry has a connector")
	}
}

func TestATargetsFileGivesEachTenantItsOwnConnectors(t *testing.T) {
	r, missing, err := load(t, head+good+","+strings.Replace(good, "main-desk", "second", 1)+","+strings.Replace(good, "synthetic01", "synthetic02", 1)+"]}")
	if err != nil || len(missing) != 0 || r.Len() != 3 {
		t.Fatalf("%v %v", missing, err)
	}
	a, _ := r.Connector("ten_synthetic01", "main-desk")
	b, _ := r.Connector("ten_synthetic02", "main-desk")
	if a == nil || b == nil || a == b {
		t.Error("two tenants share a connector")
	}
	if _, ok := r.Connector("ten_synthetic02", "second"); ok {
		t.Error("a tenant got the connector of another")
	}
	if r, _, err := load(t, head+"]}"); err != nil || r.Len() != 0 {
		t.Errorf("a file with no targets: %v", err)
	}
}

func TestATargetsFileThatIsNotExactlyRightIsRefusedWithoutAValueInTheError(t *testing.T) {
	for name, content := range map[string]string{
		"not JSON":               "SYNTHETIC-value",
		"an array":               "[]",
		"another version":        strings.Replace(head, "1.0", "1.1", 1) + good + "]}",
		"no version":             `{"targets":[]}`,
		"targets that are null":  `{"schema_version":"1.0","targets":null}`,
		"an unknown member":      head + `],"note":"SYNTHETIC-value"}`,
		"another letter case":    `{"schema_version":"1.0","Targets":[]}`,
		"a repeated member":      `{"schema_version":"1.0","targets":[],"targets":[]}`,
		"data after it":          head + good + "]} {}",
		"cut short":              head + good + "]",
		"an unknown kind":        head + strings.Replace(good, `"notebook"`, `"SYNTHETIC-kind"`, 1) + "]}",
		"a duplicate pair":       head + good + "," + good + "]}",
		"a member of a target":   head + strings.Replace(good, `"kind"`, `"note":"SYNTHETIC-value","kind"`, 1) + "]}",
		"a target with no kind":  head + strings.Replace(good, `"kind":"notebook",`, "", 1) + "]}",
		"a kind that is null":    head + strings.Replace(good, `"notebook"`, "null", 1) + "]}",
		"a tenant of no shape":   head + strings.Replace(good, "ten_synthetic01", "SYNTHETIC-tenant", 1) + "]}",
		"a connector in capital": head + strings.Replace(good, "main-desk", "SYNTHETIC-id", 1) + "]}",
		"a connector too short":  head + strings.Replace(good, "main-desk", "m", 1) + "]}",
		"a config of no shape":   head + strings.Replace(good, `"one"`, `"SYNTHETIC-value"`, 1) + "]}",
		"a second bad target":    head + good + "," + strings.Replace(strings.Replace(good, "main-desk", "second", 1), `"one"`, `"two"`, 1) + "]}",
	} {
		r, _, err := load(t, content)
		if !errors.Is(err, handoffconn.ErrTargets) || r != nil {
			t.Errorf("%s: %v %v", name, r, err)
			continue
		}
		if !strings.Contains(err.Error(), "NOEMA_HANDOFF_TARGETS_FILE") || strings.Contains(err.Error(), "SYNTHETIC-") {
			t.Errorf("%s: the error is %q", name, err)
		}
	}
	_, _, err := handoffconn.Load(func(string) string { return "/SYNTHETIC-nowhere" }, nil, clock.NewManual(start))
	if !errors.Is(err, handoffconn.ErrTargets) || strings.Contains(err.Error(), "SYNTHETIC-") {
		t.Errorf("a file that is not there: %v", err)
	}
	if _, err := handoffconn.New([]byte(head+"]}"), nil, nil); err == nil {
		t.Error("a registry with no clock was built")
	}
	// The registry's own rules, with a kind that takes any tenant and any configuration.
	lax := map[string]handoffconn.Builder{"notebook": func(json.RawMessage, contracts.CommonV1TenantId, clock.Clock) (connectorsdk.Connector, error) {
		return &scripted{}, nil
	}}
	if _, err := handoffconn.New([]byte(head+good+"]}"), lax, clock.NewManual(start)); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{
		"a tenant of no shape":         strings.Replace(good, "ten_synthetic01", "tenant", 1),
		"no config":                    strings.Replace(good, `,"config":{"page":"one"}`, "", 1),
		"another member for config":    strings.Replace(good, `"config"`, `"note"`, 1),
		"one member more than allowed": strings.Replace(good, `"kind"`, `"note":"x","kind"`, 1),
	} {
		if _, err := handoffconn.New([]byte(head+target+"]}"), lax, clock.NewManual(start)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	for name, b := range map[string]handoffconn.Builder{
		"no connector": func(json.RawMessage, contracts.CommonV1TenantId, clock.Clock) (connectorsdk.Connector, error) {
			return nil, nil
		},
		"a connector and an error": func(json.RawMessage, contracts.CommonV1TenantId, clock.Clock) (connectorsdk.Connector, error) {
			return &scripted{}, errors.New("no")
		},
	} {
		if _, err := handoffconn.New([]byte(head+good+"]}"), map[string]handoffconn.Builder{"notebook": b}, clock.NewManual(start)); err == nil {
			t.Errorf("a builder that gave %s was accepted", name)
		}
	}
}
