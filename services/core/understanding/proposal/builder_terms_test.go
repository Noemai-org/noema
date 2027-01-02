package proposal_test

// BEN-39, A2277 (case 35): the agent sends the hold node's own terms, and Trust keeps its A1297 re-check. The pack's ranking floor cannot be reached on the window alone, so the
// node's two other optional slots are mapped the same way: an amount and a counterparty. action-proposal.v1 carries scalar parameters only, so a Quantity slot's value is one
// string, a whole positive number of minor units, one space, and a unit the pack declares (`units[].code`; core holds no list). A Party slot's value is the agent's text, kept
// as its surface form with no status: it names no one; Trust's own ranking compares it with the candidates. Anything else is refused, never guessed. SYNTHETIC.

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/understanding/proposal"
)

const termsPack = `{"pack_id":"work","pack_version":"1.0.0",
 "units":[{"code":"XTS","minor_exponent":2},{"code":"work.unit.crate","minor_exponent":0}],
 "intent_nodes":[
  {"node_id":"work.item.hold","pack":"work","pack_version":"1.0.0","subject_slot":"item","outcome_definitions":["work.outcome.item.held"],
   "slots":[{"name":"item","type":"Resource","resource_kind":"work.item","required":true},
            {"name":"amount","type":"Quantity","required":false},
            {"name":"counterparty","type":"Party","required":false},
            {"name":"cap","type":"Reference","required":false,"references":"capability"}]}],
 "outcome_definitions":[{"outcome_id":"work.outcome.item.held"}],
 "capabilities":[{"capability_id":"work.cap.hold_item","expected_outcome":"work.outcome.item.held"}]}`

func termsBody(name, value string) string {
	return `{"request_id":"0b6f1c8e-4d7a-4b52-9a3e-2f1d5c6b7a80","capability_id":"work.cap.hold_item","target_ref":"work.item:IT-7","params":{"` + name + `":` + value + `}}`
}

func slotOf(t *testing.T, raw []byte, name string) map[string]any {
	t.Helper()
	var doc struct {
		Slots map[string]map[string]any `json:"slots"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber() // the amount is compared as its exact digits, never as a float
	if err := dec.Decode(&doc); err != nil {
		t.Fatal(err)
	}
	s, ok := doc.Slots[name]
	if !ok {
		t.Fatalf("the intent has no %s slot", name)
	}
	return s
}

func TestA2277AnAmountParameterFillsTheQuantitySlotInAUnitThePackDeclares(t *testing.T) {
	b, err := proposal.NewBuilder([]byte(termsPack))
	if err != nil {
		t.Fatal(err)
	}
	for value, want := range map[string]struct {
		minor json.Number
		unit  string
	}{"125000 XTS": {"125000", "XTS"}, "3 work.unit.crate": {"3", "work.unit.crate"}, "9007199254740991 XTS": {"9007199254740991", "XTS"}} {
		raw, err := b.Build(proposalOf(t, termsBody("amount", `"`+value+`"`)), agent(), ref)
		if err != nil {
			t.Fatalf("%q is refused: %v", value, err)
		}
		s := slotOf(t, raw, "amount")
		if s["type"] != "Quantity" || s["value"] != want.minor || s["unit"] != want.unit || s["status"] != "RESOLVED" || s["surface_form"] != value || len(s) != 5 {
			t.Fatalf("%q: the amount slot is %v", value, s)
		}
	}
}

func TestA2277AnAmountThatIsNotAWholePositiveNumberAndADeclaredUnitIsRefused(t *testing.T) {
	b, err := proposal.NewBuilder([]byte(termsPack))
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{
		`"125000"`, `"XTS 125000"`, `"125000 ABC"`, `"125000 xts"`, `"0 XTS"`, `"00 XTS"`, `"0125000 XTS"`, `"-5 XTS"`, `"+5 XTS"`, `"1.5 XTS"`, `"1e3 XTS"`,
		`"125000  XTS"`, `" 125000 XTS"`, `"125000 XTS "`, `"125000\tXTS"`, `"9007199254740992 XTS"`, `"99999999999999999999 XTS"`, `"125000 XTS XTS"`, `"١٢٣ XTS"`,
	} {
		_, err := b.Build(proposalOf(t, termsBody("amount", value)), agent(), ref)
		var e *proposal.Error
		if !errors.As(err, &e) || e.Reason != proposal.ReasonParamValue {
			t.Fatalf("%s: err = %v, want PARAM_VALUE", value, err)
		}
	}
	for _, value := range []string{`125000`, `true`} {
		_, err := b.Build(proposalOf(t, termsBody("amount", value)), agent(), ref)
		var e *proposal.Error
		if !errors.As(err, &e) || e.Reason != proposal.ReasonParamType {
			t.Fatalf("%s: err = %v, want PARAM_TYPE", value, err)
		}
	}
}

func TestA2277APackThatDeclaresNoUnitsTakesNoAmount(t *testing.T) {
	var pack map[string]any
	if err := json.Unmarshal([]byte(termsPack), &pack); err != nil {
		t.Fatal(err)
	}
	delete(pack, "units")
	raw, _ := json.Marshal(pack)
	b, err := proposal.NewBuilder(raw)
	if err != nil {
		t.Fatal(err)
	}
	_, err = b.Build(proposalOf(t, termsBody("amount", `"125000 XTS"`)), agent(), ref)
	var e *proposal.Error
	if !errors.As(err, &e) || e.Reason != proposal.ReasonParamValue {
		t.Fatalf("err = %v, want PARAM_VALUE: with no units declared there is no unit to hold an amount in", err)
	}
}

func TestA2277ACounterpartyParameterIsKeptAsTheSurfaceOfThePartySlotAndClaimsNoResolution(t *testing.T) {
	b, err := proposal.NewBuilder([]byte(termsPack))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := b.Build(proposalOf(t, termsBody("counterparty", `"Kestrel Supplies"`)), agent(), ref)
	if err != nil {
		t.Fatalf("a counterparty is refused: %v", err)
	}
	s := slotOf(t, raw, "counterparty")
	if s["type"] != "Party" || s["surface_form"] != "Kestrel Supplies" || len(s) != 2 {
		t.Fatalf("the counterparty slot is %v, want only its type and surface form: the agent's text resolves no one", s)
	}
}

func TestA2277ACounterpartyWithAControlCharacterOrOfAnotherTypeIsRefused(t *testing.T) {
	b, err := proposal.NewBuilder([]byte(termsPack))
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{`"Kestrel\nSupplies"`, `"Kestrel\u0000"`, `"\u001bKestrel"`, `"Kestrel\u007f"`, `"Kestrel\u0085"`} {
		_, err := b.Build(proposalOf(t, termsBody("counterparty", value)), agent(), ref)
		var e *proposal.Error
		if !errors.As(err, &e) || e.Reason != proposal.ReasonParamValue {
			t.Fatalf("%s: err = %v, want PARAM_VALUE", value, err)
		}
	}
	for _, value := range []string{`7`, `false`} {
		_, err := b.Build(proposalOf(t, termsBody("counterparty", value)), agent(), ref)
		var e *proposal.Error
		if !errors.As(err, &e) || e.Reason != proposal.ReasonParamType {
			t.Fatalf("%s: err = %v, want PARAM_TYPE", value, err)
		}
	}
}
