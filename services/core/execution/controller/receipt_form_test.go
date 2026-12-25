package controller_test

// SEC-24 (A2130, A2016; REQ-SEC-005, REQ-EXE-002; INV-03, INV-07; AGENT-15): the Controller writes a receipt as execution-receipt.v2 (signed in the fixed-size digest form) only when the composition says so,
// that is when the active signer is a managed one; otherwise as v1, exactly as before. The version is on the receipt it writes, signed with it, for the dispatch path and the recovery sweeper alike.
// SYNTHETIC.

import "testing"

func TestAReceiptIsWrittenAsMajorTwoOnlyWhenTheCompositionSaysSo(t *testing.T) {
	for _, tc := range []struct {
		digest bool
		want   string
	}{{false, "1.0"}, {true, "2.0"}} {
		_, c, g := setup(t)
		c.ReceiptDigestForm = tc.digest
		out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
		if err != nil || out.Receipt == nil {
			t.Fatalf("%+v %v", out, err)
		}
		if got := out.Receipt.Document()["schema_version"]; got != tc.want {
			t.Errorf("digest form %v: the receipt is major %v, want %v", tc.digest, got, tc.want)
		}
	}
}
