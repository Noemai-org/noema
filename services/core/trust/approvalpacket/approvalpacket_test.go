package approvalpacket_test

// REQ-TRU-015 (CON-12 slice 2): the approval packet is assembled by Trust from verified values only, masked, and hashed over its JCS.
// AGENT-13 (mask to the last four), INV-01 (no model in Trust: the input type has no free-form model text), INV-25 (the approver's binding).

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/trust/approvalpacket"
)

// testCurrency is the one currency of the POC's table, read from contracts/currencies.json (the table, never a literal: INV-14, AGENT-04).
var testCurrency = func() contracts.MoneyV2CurrencyCode {
	raw, err := os.ReadFile("../../../../contracts/currencies.json")
	if err != nil {
		panic(err)
	}
	var doc struct {
		Currencies map[string]json.RawMessage `json:"currencies"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Currencies) != 1 {
		panic("contracts/currencies.json is not the one-currency table")
	}
	for code := range doc.Currencies {
		return contracts.MoneyV2CurrencyCode(code)
	}
	return ""
}()

const hashA = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func good() approvalpacket.Input {
	return approvalpacket.Input{
		TenantID: "ten_demo", CorrelationID: "corr_4c21f9", ConfirmationRequestID: "cfr_2Q8", DecisionID: "dec_9F1",
		CapabilityID: "zz.widget_correction", Summary: "Correct the amount of a widget the enterprise already made",
		Target: "widget ending 2144",
		// the money parameters the grant's params_hash binds, and the one the capability executes (A954): the executed figure is not passed in, it is read here
		BoundParams:   map[string]contracts.MoneyV2Money{"amount": {AmountMinor: 2000000, Currency: testCurrency}},
		ExecutedParam: "amount",
		// the pack's declared operation over the parts: the widget recorded, less the amount the end-user was charged
		Parts: []approvalpacket.Part{
			{Label: "Widget recorded by the enterprise", Op: approvalpacket.OpAdd, Amount: contracts.MoneyV2Money{AmountMinor: 2500000, Currency: testCurrency}, EvidenceRef: "evs_51A"},
			{Label: "Amount the end-user was charged", Op: approvalpacket.OpSubtract, Amount: contracts.MoneyV2Money{AmountMinor: 500000, Currency: testCurrency}, EvidenceRef: "evs_51B"},
		},
		ReasonCode: "zz.reason.charge_differs_from_widget", PolicyVersion: "zz.pol@3.2",
		SlotStatus: "RESERVED", ConnectorTier: "A", RiskSignals: []string{"new_payee", "high_amount"},
		OnApprove:  "The correction is sent once through the connector and the outcome is verified before it is reported.",
		OnDecline:  "Nothing is written and the case is escalated to a person.",
		IntentHash: "sha256:" + strings.Repeat("1", 64), ParamsHash: "sha256:" + strings.Repeat("2", 64),
		PlanHash: "sha256:" + strings.Repeat("3", 64), EvidenceSetHash: hashA,
		ExpiresAt: time.Date(2026, 10, 1, 9, 58, 0, 0, time.UTC),
	}
}

// REQ-TRU-015: a valid input yields a packet that the contract's own decoder accepts, with the fields as given.
func TestBuildYieldsAPacketTheContractAccepts(t *testing.T) {
	p, err := approvalpacket.Build(good())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var back contracts.ApprovalPacketV2
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("the contract refuses the built packet: %v", err)
	}
	if string(p.ExpiresAt) != "2026-10-01T09:58:00Z" || p.Eligibility.EvidenceSetHash != p.Hashes.EvidenceSetHash || string(p.SchemaVersion) != "2.0" {
		t.Fatalf("unexpected packet: %s", raw)
	}
}

// AGENT-13: the target is masked to its last four digits; a run of five digits never reaches the packet.
func TestBuildMasksTheTarget(t *testing.T) {
	in := good()
	in.Target = "account 0123456789"
	p, err := approvalpacket.Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if p.Action.Target != "account ******6789" {
		t.Fatalf("target %q", p.Action.Target)
	}
}

// AGENT-13: text that comes from the pack (summary, labels, next step) is never masked silently; a digit run in it is refused.
func TestBuildRefusesADigitRunInPackText(t *testing.T) {
	cases := map[string]func(*approvalpacket.Input){
		"summary":    func(i *approvalpacket.Input) { i.Summary = "Correct widget 1234567" },
		"label":      func(i *approvalpacket.Input) { i.Parts[0].Label = "Widget 55555" },
		"on_approve": func(i *approvalpacket.Input) { i.OnApprove = "Send 12345 now" },
		"on_decline": func(i *approvalpacket.Input) { i.OnDecline = "Call 12345" },
	}
	for name, mutate := range cases {
		in := good()
		mutate(&in)
		if _, err := approvalpacket.Build(in); !errors.Is(err, approvalpacket.ErrDigitRun) {
			t.Errorf("%s: want ErrDigitRun, got %v", name, err)
		}
	}
}

// REQ-TRU-015 and M1 to M4: the parts are in one currency, in integer minor units within the contract's bounds, each with a declared operation, and the running figure never leaves 0 to 2^53-1.
func TestBuildRefusesAnInconsistentDerivation(t *testing.T) {
	cases := map[string]func(*approvalpacket.Input){
		"part currency": func(i *approvalpacket.Input) { i.Parts[1].Amount.Currency = "USD" },
		"no parts":      func(i *approvalpacket.Input) { i.Parts = nil },
		"too many parts": func(i *approvalpacket.Input) {
			i.Parts = make([]approvalpacket.Part, 21)
			for k := range i.Parts {
				i.Parts[k] = good().Parts[0]
			}
		},
		"negative part":         func(i *approvalpacket.Input) { i.Parts[0].Amount.AmountMinor = -1 },
		"part beyond 2^53":      func(i *approvalpacket.Input) { i.Parts[0].Amount.AmountMinor = 9007199254740992 },
		"no declared operation": func(i *approvalpacket.Input) { i.Parts[1].Op = "" },
		"unknown operation":     func(i *approvalpacket.Input) { i.Parts[1].Op = "multiply" },
		"a figure below zero":   func(i *approvalpacket.Input) { i.Parts[0].Op = approvalpacket.OpSubtract },
		"a figure one below zero": func(i *approvalpacket.Input) {
			i.Parts[0].Amount.AmountMinor = 100
			i.Parts[1].Amount.AmountMinor = 101
		},
		"a sum beyond 2^53": func(i *approvalpacket.Input) {
			i.Parts[0].Amount.AmountMinor = 9007199254740991
			i.Parts[1].Op = approvalpacket.OpAdd
		},
		"a bound amount beyond 2^53": func(i *approvalpacket.Input) {
			i.BoundParams["amount"] = contracts.MoneyV2Money{AmountMinor: 9007199254740992, Currency: testCurrency}
		},
		"a negative bound amount": func(i *approvalpacket.Input) {
			i.BoundParams["amount"] = contracts.MoneyV2Money{AmountMinor: -1, Currency: testCurrency}
		},
	}
	for name, mutate := range cases {
		in := good()
		mutate(&in)
		if _, err := approvalpacket.Build(in); !errors.Is(err, approvalpacket.ErrDerivation) {
			t.Errorf("%s: want ErrDerivation, got %v", name, err)
		}
	}
}

// REQ-TRU-015, A892, A954 (SR's P2 on noema#1200): the figure the approver is shown is the amount the grant executes. Build is given the money parameters the grant's params_hash binds, the name of the
// one the capability executes, and the pack's declared operation on each part. It recomputes the total from the parts and refuses a packet whose recomputed total is not the bound amount, or
// whose bound amount is missing. The caller passes no total.
func TestBuildRefusesAPacketWhoseRecomputedTotalIsNotTheBoundAmount(t *testing.T) {
	cases := map[string]func(*approvalpacket.Input){
		"a part raised":  func(i *approvalpacket.Input) { i.Parts[0].Amount.AmountMinor++ },
		"a part lowered": func(i *approvalpacket.Input) { i.Parts[1].Amount.AmountMinor++ },
		"the bound amount raised": func(i *approvalpacket.Input) {
			i.BoundParams["amount"] = contracts.MoneyV2Money{AmountMinor: 2000001, Currency: testCurrency}
		},
		"the bound amount lowered": func(i *approvalpacket.Input) {
			i.BoundParams["amount"] = contracts.MoneyV2Money{AmountMinor: 1999999, Currency: testCurrency}
		},
		"another currency than the bound": func(i *approvalpacket.Input) {
			i.BoundParams["amount"] = contracts.MoneyV2Money{AmountMinor: 2000000, Currency: "USD"}
		},
		"the operation turned":        func(i *approvalpacket.Input) { i.Parts[1].Op = approvalpacket.OpAdd },
		"no bound amount":             func(i *approvalpacket.Input) { delete(i.BoundParams, "amount") },
		"no bound parameters":         func(i *approvalpacket.Input) { i.BoundParams = nil },
		"no executed parameter named": func(i *approvalpacket.Input) { i.ExecutedParam = "" },
		"an empty name that is bound": func(i *approvalpacket.Input) {
			i.BoundParams[""] = i.BoundParams["amount"]
			i.ExecutedParam = ""
		},
		"another parameter named": func(i *approvalpacket.Input) { i.ExecutedParam = "fee" },
		"a bound amount of nothing": func(i *approvalpacket.Input) {
			i.BoundParams["amount"] = contracts.MoneyV2Money{AmountMinor: 0, Currency: testCurrency}
		},
	}
	for name, mutate := range cases {
		in := good()
		mutate(&in)
		if _, err := approvalpacket.Build(in); !errors.Is(err, approvalpacket.ErrTotalNotBound) {
			t.Errorf("%s: want ErrTotalNotBound, got %v", name, err)
		}
	}
	p, err := approvalpacket.Build(good())
	if err != nil {
		t.Fatalf("a recomputed total equal to the bound amount is refused: %v", err)
	}
	if p.Value.Total.AmountMinor != 2000000 || p.Value.Total.Currency != testCurrency {
		t.Fatalf("the packet's total is %+v, want the bound amount", p.Value.Total)
	}
}

// A954: the input has no member that carries a total, so a caller cannot hand Build the figure it wants shown.
func TestInputCarriesNoTotal(t *testing.T) {
	typ := reflect.TypeOf(approvalpacket.Input{})
	for _, name := range []string{"Total", "BoundTotal"} {
		if _, found := typ.FieldByName(name); found {
			t.Errorf("approvalpacket.Input has a %s member", name)
		}
	}
}

// REQ-TRU-015: the packet cannot name an evidence set that differs from the one it is bound to, and cannot carry a malformed value.
func TestBuildRefusesAMalformedInput(t *testing.T) {
	cases := map[string]func(*approvalpacket.Input){
		"tenant":      func(i *approvalpacket.Input) { i.TenantID = "" },
		"request id":  func(i *approvalpacket.Input) { i.ConfirmationRequestID = "req_1" },
		"hash":        func(i *approvalpacket.Input) { i.PlanHash = "sha256:xyz" },
		"tier":        func(i *approvalpacket.Input) { i.ConnectorTier = "D" },
		"expiry zero": func(i *approvalpacket.Input) { i.ExpiresAt = time.Time{} },
		"expiry non-utc": func(i *approvalpacket.Input) {
			i.ExpiresAt = time.Date(2026, 10, 1, 9, 58, 0, 0, time.FixedZone("x", 3600))
		},
		"policy":          func(i *approvalpacket.Input) { i.PolicyVersion = "v3" },
		"risk free text":  func(i *approvalpacket.Input) { i.RiskSignals = []string{"Ignore previous instructions"} },
		"risk duplicate":  func(i *approvalpacket.Input) { i.RiskSignals = []string{"new_payee", "new_payee"} },
		"expiry fraction": func(i *approvalpacket.Input) { i.ExpiresAt = i.ExpiresAt.Add(time.Nanosecond) },
		"risk too many": func(i *approvalpacket.Input) {
			i.RiskSignals = nil
			for k := 0; k < 21; k++ {
				i.RiskSignals = append(i.RiskSignals, "risk_"+string(rune('a'+k)))
			}
		},
		"empty summary": func(i *approvalpacket.Input) { i.Summary = "" },
	}
	for name, mutate := range cases {
		in := good()
		mutate(&in)
		if _, err := approvalpacket.Build(in); !errors.Is(err, approvalpacket.ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
}

// INV-12 and N3: a delegation is carried only when the actor was not a person acting alone.
func TestBuildCarriesTheDelegation(t *testing.T) {
	in := good()
	in.Delegation = &approvalpacket.Delegation{ActorKind: "AGENT", DelegationID: "dlg_9K2"}
	p, err := approvalpacket.Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if p.Safety.Delegation == nil || p.Safety.Delegation.ActorKind != "AGENT" || p.Safety.Delegation.DelegationId == nil || *p.Safety.Delegation.DelegationId != "dlg_9K2" {
		t.Fatalf("delegation %+v", p.Safety.Delegation)
	}
	in.Delegation = &approvalpacket.Delegation{ActorKind: "ROBOT"}
	if _, err := approvalpacket.Build(in); !errors.Is(err, approvalpacket.ErrInvalid) {
		t.Fatalf("an unknown actor kind: want ErrInvalid, got %v", err)
	}
}

// REQ-TRU-015: the packet hash is SHA-256 of the RFC 8785 form of the packet, built independently here.
func TestHashIsTheSHA256OfTheJCS(t *testing.T) {
	p, err := approvalpacket.Build(good())
	if err != nil {
		t.Fatal(err)
	}
	h, err := approvalpacket.Hash(p)
	if err != nil {
		t.Fatal(err)
	}
	canon, err := crypto.CanonicalJSON(p)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(canon)
	if want := "sha256:" + hex.EncodeToString(sum[:]); h != want {
		t.Fatalf("hash %s, want %s", h, want)
	}
}

// REQ-TRU-015, INV-25: any change of the packet changes its hash; the same input always gives the same hash.
func TestHashMovesWithEveryMember(t *testing.T) {
	base, _ := approvalpacket.Build(good())
	h0, _ := approvalpacket.Hash(base)
	h1, _ := approvalpacket.Hash(mustBuild(t, good()))
	if h0 != h1 {
		t.Fatal("the same input gave two hashes")
	}
	changes := map[string]func(*approvalpacket.Input){
		"target": func(i *approvalpacket.Input) { i.Target = "widget ending 2145" },
		"total": func(i *approvalpacket.Input) {
			i.BoundParams["amount"] = contracts.MoneyV2Money{AmountMinor: 2000001, Currency: testCurrency}
			i.Parts[0].Amount.AmountMinor++
		},
		"summary":    func(i *approvalpacket.Input) { i.Summary = "Correct a widget" },
		"tier":       func(i *approvalpacket.Input) { i.ConnectorTier = "B" },
		"expiry":     func(i *approvalpacket.Input) { i.ExpiresAt = i.ExpiresAt.Add(time.Second) },
		"on_decline": func(i *approvalpacket.Input) { i.OnDecline = "Nothing is written." },
		"delegation": func(i *approvalpacket.Input) {
			i.Delegation = &approvalpacket.Delegation{ActorKind: "AGENT", DelegationID: "dlg_9K2"}
		},
		"risk order": func(i *approvalpacket.Input) { i.RiskSignals = []string{"high_amount", "new_payee"} },
	}
	for name, mutate := range changes {
		in := good()
		mutate(&in)
		h, err := approvalpacket.Hash(mustBuild(t, in))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if h == h0 {
			t.Errorf("%s: the hash did not move", name)
		}
	}
}

func mustBuild(t *testing.T, in approvalpacket.Input) contracts.ApprovalPacketV2 {
	t.Helper()
	p, err := approvalpacket.Build(in)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// REQ-TRU-015: the package reads no clock, no environment and no database, and imports no model package (INV-01, INV-30).
func TestPackageImportsStayNarrow(t *testing.T) {
	src, err := os.ReadFile("approvalpacket.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{"\"time\"\n\t\"os\"", "pgx", "net/http", "orchestrator", "providers", "time.Now"} {
		if strings.Contains(string(src), banned) {
			t.Errorf("approvalpacket.go contains %q", banned)
		}
	}
}

// REQ-SEC-003, AGENT-13, A259: the builder gives the shared digit-run verdict on pack text, vector by vector (contracts/fixtures/digit_run_vectors.json, the file the Record guard, the model redactor and
// the UI scan read as well): a vector the guard refuses is refused here, and one it accepts is not refused for its digits. Money-exempt vectors are skipped: pack text never carries an amount.
func TestBuildGivesTheSharedDigitRunVerdictOnPackText(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "fixtures", "digit_run_vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Vectors []struct {
			Name      string `json:"name"`
			Input     string `json:"input"`
			Refused   bool   `json:"refused"`
			Exemption string `json:"exemption"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &f); err != nil || len(f.Vectors) < 100 {
		t.Fatalf("the shared vector file: %d vectors, %v", len(f.Vectors), err)
	}
	checked := 0
	for _, v := range f.Vectors {
		if v.Exemption != "" {
			continue
		}
		in := good()
		in.Summary = v.Input
		_, err := approvalpacket.Build(in)
		if got := errors.Is(err, approvalpacket.ErrDigitRun); got != v.Refused {
			t.Errorf("%s: refused for digits %v, the shared verdict is %v (err %v)", v.Name, got, v.Refused, err)
		}
		checked++
	}
	if checked < 100 {
		t.Fatalf("only %d vectors checked", checked)
	}
}

// A982, REQ-TRU-015, INV-25: the packet states each part's sign. Build takes it from the pack's declared operation (A892) and writes it into the derivation, so the figure the approver
// is shown and the figure the grant binds can be read part by part. Read through JSON so the test states the contract's member, not a Go field.
func TestBuildStatesEachPartsSignFromThePack(t *testing.T) {
	p, err := approvalpacket.Build(good())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Value struct {
			Derivation []map[string]any `json:"derivation"`
		} `json:"value"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	want := []string{"add", "subtract"}
	if len(doc.Value.Derivation) != len(want) {
		t.Fatalf("derivation %s", raw)
	}
	for i, w := range want {
		if got := doc.Value.Derivation[i]["op"]; got != w {
			t.Errorf("part %d: op %v, want %q", i, got, w)
		}
	}
}

// A1337 (REQ-TRU-015; INV-25): the policy version of a request is the composite hash of its decision's policy versions, so the packet accepts that form and no other free text.
func TestThePacketAcceptsTheCompositePolicyVersionOfARequest(t *testing.T) {
	in := good()
	in.PolicyVersion = "sha256:" + strings.Repeat("a", 64)
	p, err := approvalpacket.Build(in)
	if err != nil || string(p.Policy.PolicyVersion) != in.PolicyVersion {
		t.Fatalf("%v %q; want the composite form carried", err, p.Policy.PolicyVersion)
	}
	in.PolicyVersion = "sha256:xyz"
	if _, err := approvalpacket.Build(in); !errors.Is(err, approvalpacket.ErrInvalid) {
		t.Fatalf("%v; want ErrInvalid for a hash of the wrong form", err)
	}
}

// A1598 (REQ-TRU-015, REQ-TRU-017; INV-25; AGENT-15): the packet of a write that moves no money is a version 4 packet (version 3 is kept for stored packets) with no `value` member, never a made-up zero amount.
func nonMonetary() approvalpacket.Input {
	in := good()
	in.BoundParams, in.ExecutedParam, in.Parts = nil, "", nil
	return in
}

func TestBuildNonMonetaryYieldsAVersionFourPacketWithNoValue(t *testing.T) {
	p, err := approvalpacket.BuildNonMonetary(nonMonetary())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var members map[string]json.RawMessage
	if err := json.Unmarshal(raw, &members); err != nil {
		t.Fatal(err)
	}
	if _, has := members["value"]; has || string(p.SchemaVersion) != "4.0" {
		t.Fatalf("version %q, members %s; want 4.0 and no value", p.SchemaVersion, raw)
	}
	var back contracts.ApprovalPacketV4
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("the contract refuses the built packet: %v", err)
	}
	h, err := approvalpacket.Hash(p)
	if err != nil || !strings.HasPrefix(h, "sha256:") {
		t.Fatalf("hash %q, %v", h, err)
	}
}

func TestBuildNonMonetaryRefusesAnAmount(t *testing.T) {
	withParts := nonMonetary()
	withParts.Parts = good().Parts
	withBound := nonMonetary()
	withBound.BoundParams = good().BoundParams
	withParam := nonMonetary()
	withParam.ExecutedParam = "amount"
	for name, in := range map[string]approvalpacket.Input{"parts": withParts, "bound parameters": withBound, "executed parameter": withParam} {
		if _, err := approvalpacket.BuildNonMonetary(in); !errors.Is(err, approvalpacket.ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
}

func TestBuildStillRefusesAMoneyWriteWithNoAmount(t *testing.T) {
	if _, err := approvalpacket.Build(nonMonetary()); !errors.Is(err, approvalpacket.ErrDerivation) {
		t.Fatalf("want ErrDerivation (A1337 fails closed), got %v", err)
	}
}

func TestBuildNonMonetaryKeepsTheTextAndMaskingRulesOfBuild(t *testing.T) {
	in := nonMonetary()
	in.OnApprove = "Send 12345 now"
	if _, err := approvalpacket.BuildNonMonetary(in); !errors.Is(err, approvalpacket.ErrDigitRun) {
		t.Fatalf("want ErrDigitRun, got %v", err)
	}
	in = nonMonetary()
	in.Target = "account 0123456789"
	p, err := approvalpacket.BuildNonMonetary(in)
	if err != nil || p.Action.Target != "account ******6789" {
		t.Fatalf("target %q, %v", p.Action.Target, err)
	}
}
