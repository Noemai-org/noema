package vellum_test

// SYNTHETIC. GW1 (A1320, A1333; REQ-CAP-007, REQ-EXE-010, REQ-VER-001; INV-05): the binding names exactly the commands the packs bind to a connector, so a command the packs do not bind has no callable path.

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters/native"
)

// tenantsOwn is the connector_ref of a handoff's delivery: the tenant's setting names the connector, so no enterprise binding has the command (A1867, A1900).
const tenantsOwn = "tenant_setting"

// commandsOf are the commands the pack binds to an enterprise system.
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
				Connector string `json:"connector_ref"`
				Command   string `json:"command"`
			} `json:"adapter_binding"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, c := range p.Capabilities {
		if c.Binding != nil && c.Binding.Connector != tenantsOwn && only(c.ID) {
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
				Connector string            `json:"connector_ref"`
				Command   string            `json:"command"`
				ParamMap  map[string]string `json:"param_map"`
			} `json:"adapter_binding"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(pack, &p); err != nil {
		t.Fatalf("pack: %v", err)
	}
	for i := len(p.Capabilities) - 1; i >= 0; i-- {
		if p.Capabilities[i].Binding.Connector == tenantsOwn {
			p.Capabilities = slices.Delete(p.Capabilities, i, i+1)
		}
	}
	if len(p.Capabilities) != 1 {
		t.Fatalf("%d writes to an enterprise system, want one", len(p.Capabilities))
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
	// GW1 run 34 (A916): the step also carries the key's subject (the descriptor's slot_key subject), which the pack passes on and the binding drops, as the grant itself names the subject.
	if _, sends := p.Capabilities[0].Binding.ParamMap["subject_ref"]; !sends {
		t.Error("the pack does not pass the key's subject parameter, so the plan's step is refused at the binding")
	}
	if !taken["subject_ref"] {
		t.Error("the key's subject parameter is not dropped by the connector, so the target would refuse it")
	}
	for _, name := range cmd.Drop {
		if name != "reason_code" && name != "subject_ref" {
			t.Errorf("the command drops %q: only the case reason and the key's subject are key-only parameters", name)
		}
	}
}

// A1400 (GW1; PERD 27.2, A916): the pack's governed steps carry a `reason_code` that keys the write. The pack's param_map passes it to the connector layer, and the binding drops it there, so the target never
// receives it, and every other parameter of the pack's param_map is the subject, renamed or dropped (none would refuse the apply).
func TestTheBindingDropsTheReasonCodeAndLeavesNoParameterTheTargetWouldRefuse(t *testing.T) {
	raw, err := os.ReadFile("binding.json")
	if err != nil {
		t.Fatal(err)
	}
	b, err := native.ParseBinding(raw)
	if err != nil {
		t.Fatal(err)
	}
	packRaw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "packs", "fintech_v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		Capabilities []struct {
			ID      string `json:"capability_id"`
			Binding *struct {
				Command  string            `json:"command"`
				ParamMap map[string]string `json:"param_map"`
			} `json:"adapter_binding"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(packRaw, &p); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, c := range p.Capabilities {
		if c.Binding == nil || (c.ID != "fin.cap.reverse_failed_debit" && c.ID != "fin.cap.refund_unmatched_charge" && c.ID != "fin.cap.place_dispute_hold") {
			continue
		}
		seen++
		cmd, ok := b.Commands[c.Binding.Command]
		if !ok {
			t.Fatalf("%s: no command %q in the binding", c.ID, c.Binding.Command)
		}
		if _, sends := c.Binding.ParamMap["reason_code"]; !sends {
			t.Errorf("%s: the pack does not pass reason_code, so the plan's step is refused at the binding", c.ID)
		}
		if !slices.Contains(cmd.Drop, "reason_code") {
			t.Errorf("%s: the binding does not drop reason_code, so it would reach the target", c.ID)
		}
		for name := range c.Binding.ParamMap {
			if name != cmd.Subject && cmd.Rename[name] == "" && !slices.Contains(cmd.Drop, name) {
				t.Errorf("%s: parameter %q is neither the subject, renamed nor dropped: the apply would be refused PARAMETER_INVALID", c.ID, name)
			}
		}
	}
	if seen != 3 {
		t.Fatalf("expected three governed fin capabilities, saw %d", seen)
	}
}

// run 36 (REQ-VER-001, INV-04): the verifier types the effect row by the pack's descriptor and an enum status the descriptor lists must be one of its values, or the evidence is
// INCONSISTENT; so the row each effect of the profile entity yields carries a status the descriptor lists.
func TestEveryEffectRowCarriesAStatusTheDescriptorOfItsEntityLists(t *testing.T) {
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
		Descriptors []struct {
			Entity string `json:"entity"`
			Fields map[string]struct {
				Type   string   `json:"type"`
				Values []string `json:"values"`
			} `json:"fields"`
		} `json:"evidence_descriptors"`
	}
	if err := json.Unmarshal(pack, &p); err != nil || len(p.Descriptors) == 0 {
		t.Fatalf("pack: %v", err)
	}
	seen := 0
	for _, d := range p.Descriptors {
		status, ok := d.Fields["status"]
		spec, bound := b.Entities[d.Entity]
		if !ok || status.Type != "Enum" || !bound {
			continue
		}
		for _, e := range spec.Effects {
			seen++
			if !slices.Contains(status.Values, e.Fields["status"]) {
				t.Errorf("an effect row of entity %s carries no status the descriptor lists", d.Entity)
			}
		}
	}
	if seen == 0 {
		t.Fatal("no effect was checked")
	}
}
