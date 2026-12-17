package vellum_test

// SYNTHETIC. GW1 (A1320, A1333; REQ-CAP-007, REQ-EXE-010, REQ-VER-001; INV-05): the binding names exactly the commands the packs bind to a connector, so a command the packs do not bind has no callable path.

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters/native"
)

func commandsOf(t *testing.T, pack string, only func(string) bool) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "packs", pack))
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		Capabilities []struct {
			ID      string `json:"capability_id"`
			Binding *struct {
				Command string `json:"command"`
			} `json:"adapter_binding"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, c := range p.Capabilities {
		if c.Binding != nil && only(c.ID) {
			out = append(out, c.Binding.Command)
		}
	}
	return out
}

func TestTheBindingHoldsExactlyTheGovernedCommandsTheTwoPacksBind(t *testing.T) {
	raw, err := os.ReadFile("binding.json")
	if err != nil {
		t.Fatal(err)
	}
	b, err := native.ParseBinding(raw)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	read := filepath.Join(dir, "read")
	if err := os.WriteFile(read, []byte("r"), 0o600); err != nil {
		t.Fatal(err)
	}
	targets := map[string]native.Target{}
	for _, name := range b.Kinds {
		targets[name] = native.Target{BaseURL: "http://127.0.0.1:1", ReadTokenFile: read, HTTP: http.DefaultClient}
	}
	if _, err := native.New("ten_synthetic01", b, targets); err != nil {
		t.Fatalf("the binding does not build: %v", err)
	}
	var want, got []string
	want = append(commandsOf(t, "fintech_v1.json", func(id string) bool {
		return id == "fin.cap.reverse_failed_debit" || id == "fin.cap.refund_unmatched_charge" || id == "fin.cap.place_dispute_hold"
	}), commandsOf(t, "acct_v1.json", func(string) bool { return true })...)
	for name := range b.Commands {
		got = append(got, name)
	}
	sort.Strings(want)
	sort.Strings(got)
	if len(want) != 4 || len(got) != len(want) {
		t.Fatalf("pack %v, binding %v", want, got)
	}
	for i := range want {
		if want[i] != got[i] {
			t.Fatalf("pack %v, binding %v", want, got)
		}
	}
}

// A1400 (REQ-EXE-010, REQ-EXE-011, A916): a governed step carries a case reason that is a key input only. The connector's command takes every parameter the pack's param_map sends, including the
// value hash that binds the write to the approved value (A1373 D6), and drops the case reason, which the target never receives.
func TestTheContactCommandTakesEveryParamTheWriteSendsAndDropsTheCaseReason(t *testing.T) {
	raw, err := os.ReadFile("binding.json")
	if err != nil {
		t.Fatal(err)
	}
	b, err := native.ParseBinding(raw)
	if err != nil {
		t.Fatal(err)
	}
	pack, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "packs", "acct_v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		Capabilities []struct {
			Binding struct {
				Command  string            `json:"command"`
				ParamMap map[string]string `json:"param_map"`
			} `json:"adapter_binding"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(pack, &p); err != nil || len(p.Capabilities) != 1 {
		t.Fatalf("pack: %v", err)
	}
	cmd, ok := b.Commands[p.Capabilities[0].Binding.Command]
	if !ok {
		t.Fatal("the binding has no command for the contact write")
	}
	taken := map[string]bool{}
	for name := range cmd.Rename {
		taken[name] = true
	}
	for _, name := range cmd.Drop {
		taken[name] = true
	}
	for name := range p.Capabilities[0].Binding.ParamMap {
		if !taken[name] {
			t.Errorf("the write sends %q and the connector would refuse it as an invalid parameter", name)
		}
	}
	if !taken["reason_code"] {
		t.Error("the case reason the step carries as a key input is not dropped by the connector")
	}
	for _, name := range cmd.Drop {
		if name != "reason_code" {
			t.Errorf("the command drops %q: only the case reason is a key-only parameter", name)
		}
	}
}
