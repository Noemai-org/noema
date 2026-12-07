package targetread

import "testing"

// ENV-26 (INV-12, INV-14): the core passes the pack's reference form, "<kind>:<id>" (evidence/portread), and answers must name it back. The record service
// is asked by the id alone, under its own subject kind.
func TestTheCoresReferenceFormIsReadAndEchoed(t *testing.T) {
	f, _, r := rail(t)
	r.prefix = "x.tx:"
	f.body = state(switchFacts("SETTLED", "true", "SYN-00"))
	got, err := r.SwitchStatus(deadline(t), scope, "x.tx:TX3001")
	if err != nil {
		t.Fatalf("the core's own reference was refused: %v", err)
	}
	if got.Record.TransactionRef != "x.tx:TX3001" || len(f.asked) != 1 || f.asked[0] != "GET /v1/records/x.transfer:TX3001?tenant_id=ten_aa Bearer read-token" {
		t.Fatalf("%+v, asked %v", got.Record, f.asked)
	}
}
