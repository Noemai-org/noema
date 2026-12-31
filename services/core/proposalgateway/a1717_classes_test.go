package proposalgateway

// BEN-39 P6, the Founder's ruling A1717 (OD-P-230, a closed set of nine classes; DEC-2026-12-22-rulings-a1717-a1723 §1) and SR's and EL's carry from noema#1575
// (INV-07, AGENT-07): every CoreReasonCode and every ErrorCode the gateway can emit maps to exactly one class, an agent reply carries a class of the closed enum
// and nothing else, and a timeout on the write path reads OUTCOME_UNCONFIRMED, never TRY_LATER. SYNTHETIC data throughout (AGENT-25).

import (
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

func enumOf(t *testing.T, file, def string) []string {
	t.Helper()
	raw, err := os.ReadFile("../../../contracts/schemas/" + file)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Defs map[string]struct {
			Enum []string `json:"enum"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Defs[def].Enum) == 0 {
		t.Fatalf("%s has no %s enum", file, def)
	}
	return doc.Defs[def].Enum
}

// A1717: every CoreReasonCode of enums.v4 (read through the generated type, so the list is the contract's) and every ErrorCode of errors.v5 is in the table, and
// every class the table names is one of the nine of the generated AgentReasonClass. A code added to either enum without a class fails here.
func TestEveryCoreReasonCodeAndErrorCodeMapsToOneClass(t *testing.T) {
	core := enumOf(t, "enums.v4.json", "CoreReasonCode")
	for _, code := range core {
		var c contracts.EnumsV4CoreReasonCode
		if err := c.UnmarshalJSON([]byte(`"` + code + `"`)); err != nil {
			t.Fatalf("%s is in the schema and not in the generated type: %v", code, err)
		}
	}
	for _, code := range append(core, enumOf(t, "errors.v5.json", "ErrorCode")...) {
		class, ok := classOf[code]
		if !ok {
			t.Errorf("%s has no class (A1717: every code maps to exactly one class)", code)
			continue
		}
		var k contracts.ErrorsV5AgentReasonClass
		if err := k.UnmarshalJSON([]byte(`"` + string(class) + `"`)); err != nil {
			t.Errorf("%s maps to %q, which is not one of the nine classes: %v", code, class, err)
		}
	}
	if got := enumOf(t, "errors.v5.json", "AgentReasonClass"); len(got) != 9 {
		t.Fatalf("%d classes; A1717 approves exactly nine: %v", len(got), got)
	}
}

// A1717: a reply carries a class of the closed enum and nothing else, never a code; an unmapped code reads as the generic class the gateway falls back to
// (UNDETERMINED, fail closed), never as itself.
func TestNoReplyCarriesANonClassValue(t *testing.T) {
	codes := []string{"SYNTHETIC_UNMAPPED_CODE"}
	for code := range classOf {
		codes = append(codes, code)
	}
	for _, code := range codes {
		out, r := reply(Receipt{ProposalID: "prp_SYNTH01", CorrelationID: "corr_SYNTH01", EventID: "evt_SYNTH01"},
			View{Progress: contracts.ProposalReplyV1ProposalProgressDECIDEDNOACTION, DecisionID: "dec_SYNTH01", Outcome: contracts.EnumsV4DecisionOutcomeREJECT, Codes: []string{code}})
		if r != nil {
			t.Fatalf("%s: %+v", code, r)
		}
		env := Envelope(refuse(http.StatusBadRequest, code), "corr_SYNTH01")
		for _, v := range []any{out, env} {
			b, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(b), `"`+code+`"`) && !isClass(code) {
				t.Errorf("%s: the reply carries the code: %s", code, b)
			}
		}
		classes := append(slices.Clone(out.Decision.ReasonClasses), env.Error.ReasonClass)
		for _, c := range classes {
			var k contracts.ErrorsV5AgentReasonClass
			if err := k.UnmarshalJSON([]byte(`"` + string(c) + `"`)); err != nil {
				t.Errorf("%s: the reply carries %q, not a class: %v", code, c, err)
			}
		}
		if _, mapped := classOf[code]; !mapped && (env.Error.ReasonClass != contracts.ErrorsV5AgentReasonClassUNDETERMINED ||
			!slices.Equal(out.Decision.ReasonClasses, []contracts.ErrorsV5AgentReasonClass{contracts.ErrorsV5AgentReasonClassUNDETERMINED})) {
			t.Errorf("an unmapped code reads %v and %s; want the generic class", out.Decision.ReasonClasses, env.Error.ReasonClass)
		}
	}
}

func isClass(s string) bool {
	var k contracts.ErrorsV5AgentReasonClass
	return k.UnmarshalJSON([]byte(`"`+s+`"`)) == nil
}

// INV-07, AGENT-07 (SR and EL on noema#1575): a timeout on the write path (a decision that authorised a write) is OUTCOME_UNCONFIRMED, never TRY_LATER: the
// write may have happened, and TRY_LATER would invite the identical request again. A read's timeout (no write) stays TRY_LATER, as errors.v5 partitions it.
// Under A1728 (proposal-reply.v1) an ALLOW carries no reason class at all, so a write-path reply can never show TRY_LATER: a view that pairs an ALLOW with a
// code reads UNDETERMINED. The class map itself is pinned here, and every write-path reply is checked never to carry TRY_LATER.
func TestAWritePathTimeoutIsOutcomeUnconfirmedNeverTryLater(t *testing.T) {
	if got := classes([]string{"TARGET_TIMEOUT"}, true); !slices.Equal(got, []contracts.ErrorsV5AgentReasonClass{contracts.ErrorsV5AgentReasonClassOUTCOMEUNCONFIRMED}) {
		t.Errorf("a write-path TARGET_TIMEOUT maps to %v; want OUTCOME_UNCONFIRMED only", got)
	}
	if got := classes([]string{"TARGET_TIMEOUT"}, false); !slices.Equal(got, []contracts.ErrorsV5AgentReasonClass{contracts.ErrorsV5AgentReasonClassTRYLATER}) {
		t.Errorf("a read's TARGET_TIMEOUT maps to %v; want TRY_LATER", got)
	}
	r := Receipt{ProposalID: "prp_SYNTH01", CorrelationID: "corr_SYNTH01", EventID: "evt_SYNTH01"}
	for _, p := range []contracts.ProposalReplyV1ProposalProgress{contracts.ProposalReplyV1ProposalProgressEXECUTIONSTARTED, contracts.ProposalReplyV1ProposalProgressNOTEXECUTED,
		contracts.ProposalReplyV1ProposalProgressEFFECTCONFIRMED, contracts.ProposalReplyV1ProposalProgressEFFECTNOTESTABLISHED} {
		out, refused := reply(r, View{Progress: p, DecisionID: "dec_SYNTH01", Outcome: contracts.EnumsV4DecisionOutcomeALLOW, Codes: []string{"TARGET_TIMEOUT"}})
		if refused == nil && slices.Contains(out.Decision.ReasonClasses, contracts.ErrorsV5AgentReasonClassTRYLATER) {
			t.Errorf("%s with TARGET_TIMEOUT reads TRY_LATER on the write path", p)
		}
	}
}
