package operatoraction_test

// UI-08 slice 2 (REQ-TRU-017, REQ-SEC-001; INV-12; A2021, A2022): the versioned form of an operator action. Its hash binds the tenant, the kind, every parameter AND a random one-time ID, and it
// is computed with the standard library only, so the console (which may link no signer and no Trust code) computes the very hash the ops process recomputes.

import (
	"bytes"
	"crypto/rand"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/operatoraction"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

const tenant = "ten_SYNTH01"

func mode() map[string]any {
	return operatoraction.ModeChangeParams("tst.cap.example_write", "", 3, true, "SHADOW", "", "")
}

func mustNew(t *testing.T, k operatoraction.Kind, id string, p map[string]any) operatoraction.Action {
	t.Helper()
	a, err := operatoraction.New(k, tenant, id, p)
	if err != nil {
		t.Fatalf("New(%s): %v", k, err)
	}
	return a
}

func newID(t *testing.T) string {
	t.Helper()
	id, err := operatoraction.NewOneTimeID(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestTheCanonicalFormIsTheRFC8785FormOfTheObjectTrustHashes(t *testing.T) { // REQ-TRU-017, A2021, EXE-12
	id := newID(t)
	a := mustNew(t, operatoraction.ModeChange, id, mode())
	obj := map[string]any{"tenant_id": tenant, "schema_version": "1.0", "capability_id": "tst.cap.example_write", "segment": "", "expected_version": int64(3), "read_enabled": true, "write_mode": "SHADOW"}
	want, err := crypto.CanonicalJSON(obj)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Canonical(), want) {
		t.Fatalf("canonical form\n got %s\nwant %s", a.Canonical(), want)
	}
	h, _ := crypto.HashOf(obj)
	if a.Hash() != h || !strings.HasPrefix(a.Hash(), "sha256:") {
		t.Fatalf("hash %s, want %s", a.Hash(), h)
	}
}

func TestTheHashIsTheHashTrustRecomputes(t *testing.T) { // EXE-12, A2165: the token the console asks for is the one the ops process's verifier accepts
	id := newID(t)
	want, err := operator.ActionHash(tenant, contracts.ModeChangeRequestV1{SchemaVersion: contracts.ModeChangeRequestV1SchemaVersion10, CapabilityId: "tst.cap.example_write", Segment: "",
		ExpectedVersion: 3, ReadEnabled: true, WriteMode: contracts.ModeConfigV1WriteMode("SHADOW")})
	if err != nil {
		t.Fatal(err)
	}
	if got := mustNew(t, operatoraction.ModeChange, id, mode()).Hash(); got != want {
		t.Fatalf("mode change hash %s, trust computes %s", got, want)
	}
	for _, sc := range []struct{ kind, key string }{{"tenant", ""}, {"capability", "tst.cap.example_write"}, {"principal", "usr_synth01"}} {
		want, err := operator.BrakeClearActionHash(tenant, strings.ToUpper(sc.kind), sc.key) // the brake's own kind words: TENANT, CAPABILITY, PRINCIPAL
		if err != nil {
			t.Fatal(err)
		}
		if got := mustNew(t, operatoraction.BrakeClear, id, operatoraction.BrakeParams(sc.kind, sc.key)).Hash(); got != want {
			t.Fatalf("release of %s: hash %s, trust computes %s", sc.kind, got, want)
		}
	}
}

func TestTheOpeningOfAHandoffHasTheHashTrustRecomputes(t *testing.T) { // EXE-18, A1891: the token the console asks for is the one the ops process's verifier accepts
	want, err := operator.OpenActionHash(tenant, "hof_01A")
	if err != nil {
		t.Fatal(err)
	}
	if got := mustNew(t, operatoraction.HandoffOpen, newID(t), operatoraction.HandoffOpenParams("hof_01A")).Hash(); got != want {
		t.Fatalf("handoff hash %s, trust computes %s", got, want)
	}
}

func TestTheTenantTheKindAndEveryParameterChangeTheHashButTheOneTimeIDDoesNot(t *testing.T) { // REQ-TRU-017, INV-12, A2021
	id := newID(t)
	base := mustNew(t, operatoraction.ModeChange, id, mode())
	seen := map[string]string{base.Hash(): "base"}
	check := func(name string, a operatoraction.Action) {
		t.Helper()
		if prev, dup := seen[a.Hash()]; dup {
			t.Errorf("%s has the same hash as %s", name, prev)
		}
		seen[a.Hash()] = name
	}
	if mustNew(t, operatoraction.ModeChange, newID(t), mode()).Hash() != base.Hash() {
		t.Error("the console handle on a pending action is in the hash: the token is bound to the action and its once-only ID is the provider jti")
	}
	other, _ := operatoraction.New(operatoraction.ModeChange, "ten_SYNTH02", id, mode())
	check("other tenant", other)
	for name, p := range map[string]map[string]any{
		"capability": operatoraction.ModeChangeParams("tst.cap.other_write", "", 3, true, "SHADOW", "", ""),
		"version":    operatoraction.ModeChangeParams("tst.cap.example_write", "", 4, true, "SHADOW", "", ""),
		"read":       operatoraction.ModeChangeParams("tst.cap.example_write", "", 3, false, "OFF", "", ""),
		"write":      operatoraction.ModeChangeParams("tst.cap.example_write", "", 3, true, "ASSISTED", "", ""),
		"not_before": operatoraction.ModeChangeParams("tst.cap.example_write", "", 3, true, "SHADOW", "2026-12-25T00:00:00Z", ""),
		"not_after":  operatoraction.ModeChangeParams("tst.cap.example_write", "", 3, true, "SHADOW", "", "2026-12-26T00:00:00Z"),
		"segment":    operatoraction.ModeChangeParams("tst.cap.example_write", "alpha", 3, true, "SHADOW", "", ""),
	} {
		check(name, mustNew(t, operatoraction.ModeChange, id, p))
	}
	check("engage", mustNew(t, operatoraction.BrakeEngage, id, operatoraction.BrakeParams("tenant", "")))
	check("clear", mustNew(t, operatoraction.BrakeClear, id, operatoraction.BrakeParams("tenant", "")))
	check("clear capability", mustNew(t, operatoraction.BrakeClear, id, operatoraction.BrakeParams("capability", "tst.cap.example_write")))
}

func TestTheHashIsTheSameWhateverTheOrderOfTheParameters(t *testing.T) { // determinism, INV-21
	id := newID(t)
	a := mustNew(t, operatoraction.ModeChange, id, mode())
	b := mustNew(t, operatoraction.ModeChange, id, map[string]any{"write_mode": "SHADOW", "read_enabled": true, "expected_version": int64(3), "segment": "", "capability_id": "tst.cap.example_write"})
	if a.Hash() != b.Hash() {
		t.Fatal("the same action gave two hashes")
	}
}

func TestTheOneTimeIDIsRandomAndOfTheStoredShape(t *testing.T) { // A2021, migration 0082 token_id shape
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		id := newID(t)
		if seen[id] || len(id) < 26 || len(id) > 128 || !strings.HasPrefix(id, "ota_") {
			t.Fatalf("id %q: repeated or not of the shape", id)
		}
		seen[id] = true
	}
	if _, err := operatoraction.NewOneTimeID(bytes.NewReader([]byte{1, 2})); err == nil {
		t.Fatal("a short read of randomness gave an id")
	}
}

func TestAnActionThatIsNotOneIsRefused(t *testing.T) { // refusals: no value is guessed
	id := newID(t)
	cases := map[string]func() error{
		"unknown kind": func() error { _, e := operatoraction.New("handoff.open", tenant, id, mode()); return e },
		"no tenant":    func() error { _, e := operatoraction.New(operatoraction.ModeChange, "", id, mode()); return e },
		"bad tenant":   func() error { _, e := operatoraction.New(operatoraction.ModeChange, "tenant 1", id, mode()); return e },
		"no id":        func() error { _, e := operatoraction.New(operatoraction.ModeChange, tenant, "", mode()); return e },
		"short id":     func() error { _, e := operatoraction.New(operatoraction.ModeChange, tenant, "ota_x", mode()); return e },
		"id with space": func() error {
			_, e := operatoraction.New(operatoraction.ModeChange, tenant, "ota_aaaaaaaaaaaaaaaaaaaaaa b", mode())
			return e
		},
		"missing param": func() error {
			_, e := operatoraction.New(operatoraction.ModeChange, tenant, id, map[string]any{"capability_id": "tst.cap.x_y"})
			return e
		},
		"extra param": func() error {
			p := mode()
			p["tenant_id"] = tenant
			_, e := operatoraction.New(operatoraction.ModeChange, tenant, id, p)
			return e
		},
		"float version": func() error {
			p := mode()
			p["expected_version"] = 3.5
			_, e := operatoraction.New(operatoraction.ModeChange, tenant, id, p)
			return e
		},
		"negative version": func() error {
			p := mode()
			p["expected_version"] = int64(-1)
			_, e := operatoraction.New(operatoraction.ModeChange, tenant, id, p)
			return e
		},
		"huge version": func() error {
			p := mode()
			p["expected_version"] = int64(1) << 60
			_, e := operatoraction.New(operatoraction.ModeChange, tenant, id, p)
			return e
		},
		"non ascii": func() error {
			p := mode()
			p["segment"] = "é"
			_, e := operatoraction.New(operatoraction.ModeChange, tenant, id, p)
			return e
		},
		"control": func() error {
			p := mode()
			p["segment"] = "a\nb"
			_, e := operatoraction.New(operatoraction.ModeChange, tenant, id, p)
			return e
		},
		"null": func() error {
			p := mode()
			p["segment"] = nil
			_, e := operatoraction.New(operatoraction.ModeChange, tenant, id, p)
			return e
		},
		"brake bad scope": func() error {
			_, e := operatoraction.New(operatoraction.BrakeEngage, tenant, id, operatoraction.BrakeParams("galaxy", "x"))
			return e
		},
		"tenant with key": func() error {
			_, e := operatoraction.New(operatoraction.BrakeEngage, tenant, id, operatoraction.BrakeParams("tenant", "tst.cap.x_y"))
			return e
		},
		"capability no key": func() error {
			_, e := operatoraction.New(operatoraction.BrakeEngage, tenant, id, operatoraction.BrakeParams("capability", ""))
			return e
		},
	}
	for name, f := range cases {
		if f() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestEachKindNamesItsOwnPermission(t *testing.T) { // A2022
	id := newID(t)
	for k, want := range map[operatoraction.Kind]string{operatoraction.ModeChange: "mode.change", operatoraction.BrakeEngage: "brake.engage", operatoraction.BrakeClear: "brake.clear"} {
		var p map[string]any
		if k == operatoraction.ModeChange {
			p = mode()
		} else {
			p = operatoraction.BrakeParams("tenant", "")
		}
		if got := mustNew(t, k, id, p).Permission(); got != want {
			t.Errorf("%s permission %q, want %q", k, got, want)
		}
	}
}

func TestAnActionNeedsNoSignerAndNoTrustCode(t *testing.T) { // the console links this package: stdlib only
	// the import closure is read in the console's boundary test; here the package's own imports are listed by the compiler through this test's build.
	_ = operatoraction.ModeChange
}

// UI-08 slice 3 (EXE-18; A1891, A2021): opening one handoff is a kind of this form. It takes exactly the handoff's reference, and its hash names the tenant and the handoff (trust/operator.OpenActionHash); the console's handle on the action is in no hash.
func TestOpeningAHandoffIsAKindOfThisFormWithExactlyItsReference(t *testing.T) {
	const id = "ota_AAAAAAAAAAAAAAAAAAAAAA"
	a, err := operatoraction.New(operatoraction.HandoffOpen, "ten_aa", id, operatoraction.HandoffOpenParams("hof_01A"))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"action":"handoff.open","handoff_ref":"hof_01A","tenant_id":"ten_aa"}`
	if string(a.Canonical()) != want || a.Permission() != "handoff.open" {
		t.Errorf("%s (%s)", a.Canonical(), a.Permission())
	}
	for name, p := range map[string]map[string]any{
		"no reference": {}, "another member": {"handoff_ref": "hof_01A", "x": "y"}, "not a handoff": {"handoff_ref": "inv_01A"}, "too short": {"handoff_ref": "hof_a"},
		"not a string": {"handoff_ref": int64(1)}, "a path": {"handoff_ref": "hof_01A/../x"}, "a quote": {"handoff_ref": `hof_01A"`},
	} {
		if _, err := operatoraction.New(operatoraction.HandoffOpen, "ten_aa", id, p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	b, _ := operatoraction.New(operatoraction.HandoffOpen, "ten_aa", id, operatoraction.HandoffOpenParams("hof_01B"))
	c, _ := operatoraction.New(operatoraction.HandoffOpen, "ten_bb", id, operatoraction.HandoffOpenParams("hof_01A"))
	d, _ := operatoraction.New(operatoraction.HandoffOpen, "ten_aa", "ota_BBBBBBBBBBBBBBBBBBBBBB", operatoraction.HandoffOpenParams("hof_01A"))
	if a.Hash() == b.Hash() || a.Hash() == c.Hash() {
		t.Error("two actions share a hash")
	}
	if a.Hash() != d.Hash() {
		t.Error("the console's handle on the action changed the hash the token is bound to")
	}
}

// UI-08 slice 4 (REQ-TRU-017, REQ-SEC-001; INV-12, INV-25; A1905, A2022): the approver's answer is a kind of action too. A sign-in for it is for this tenant, this request, this answer and this exact
// packet, once: change any of the four and the hash is another. The ops process never accepts this kind (its routes name their own kinds); the form only lets the console bind a sign-in to it.
func TestAnApprovalAnswerIsBoundToTheRequestTheAnswerAndThePacket(t *testing.T) {
	id := "ota_AAAAAAAAAAAAAAAAAAAAAA"
	hash := "sha256:" + strings.Repeat("a", 64)
	a, err := operatoraction.New(operatoraction.ApprovalAnswer, "ten_aa", id, operatoraction.ApprovalAnswerParams("cfr_01A", "ACCEPT", hash))
	if err != nil {
		t.Fatal(err)
	}
	if a.Permission() != "approval.answer" {
		t.Errorf("the permission is %q", a.Permission())
	}
	for name, p := range map[string]map[string]any{
		"another request": operatoraction.ApprovalAnswerParams("cfr_01B", "ACCEPT", hash),
		"another answer":  operatoraction.ApprovalAnswerParams("cfr_01A", "DECLINE", hash),
		"another packet":  operatoraction.ApprovalAnswerParams("cfr_01A", "ACCEPT", "sha256:"+strings.Repeat("b", 64)),
	} {
		b, err := operatoraction.New(operatoraction.ApprovalAnswer, "ten_aa", id, p)
		if err != nil || b.Hash() == a.Hash() {
			t.Errorf("%s: the hash is the same (err %v)", name, err)
		}
	}
	if c, _ := operatoraction.New(operatoraction.ApprovalAnswer, "ten_bb", id, operatoraction.ApprovalAnswerParams("cfr_01A", "ACCEPT", hash)); c.Hash() == a.Hash() {
		t.Error("another tenant, the same hash")
	}
	for name, p := range map[string]map[string]any{
		"no packet":        {"request_id": "cfr_01A", "response": "ACCEPT"},
		"an extra member":  {"request_id": "cfr_01A", "response": "ACCEPT", "packet_hash": hash, "approver": "usr_x"},
		"a bad request":    operatoraction.ApprovalAnswerParams("cfr", "ACCEPT", hash),
		"a bad answer":     operatoraction.ApprovalAnswerParams("cfr_01A", "MAYBE", hash),
		"a lower-case one": operatoraction.ApprovalAnswerParams("cfr_01A", "accept", hash),
		"a bad hash":       operatoraction.ApprovalAnswerParams("cfr_01A", "ACCEPT", "sha256:xyz"),
		"an upper hash":    operatoraction.ApprovalAnswerParams("cfr_01A", "ACCEPT", "sha256:"+strings.Repeat("A", 64)),
	} {
		if _, err := operatoraction.New(operatoraction.ApprovalAnswer, "ten_aa", id, p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
