package db_test

import "testing"

// TST (A1054 (d); INV-31). SYNTHETIC data only. Regression case for the failure on main at c119ef2c4 (the `tests (0)` shard, rapid seed 5213010355000024632):
// the key check read "the key carries the wording of the request" as true when the drawn wording was empty, because every string contains the empty string, and it could also
// match an agent or channel string that sits inside the evidence-resolved subject.
func TestA1054AKeyIsNotSaidToCarryAnEmptyWording(t *testing.T) {
	base := "orig:SUBJ321zcz2016"
	if requestLeaksIntoKey(base, base, correction{Agent: "agt_659", Channel: "email", Text: ""}) {
		t.Fatalf("an empty wording was read as carried by the key %q", base)
	}
}

func TestA1054ATokenInsideTheEvidenceResolvedSubjectIsNotALeak(t *testing.T) {
	base := "orig:SUBJ9web42"
	if requestLeaksIntoKey(base, base, correction{Agent: "agt_1", Channel: "web", Text: "please"}) {
		t.Fatalf("a channel that already sits inside the subject was read as a leak in %q", base)
	}
}

func TestA1054ADerivationThatEmbedsTheRequestIsStillCaught(t *testing.T) {
	base := "orig:SUBJ9"
	for _, r := range []correction{
		{Agent: "agt_659", Channel: "email", Text: "please correct"},
	} {
		for _, key := range []string{base + ":" + r.Agent, base + ":" + r.Channel, base + ":" + r.Text} {
			if !requestLeaksIntoKey(base, key, r) {
				t.Fatalf("the key %q carries the request %+v and was not caught", key, r)
			}
		}
	}
}
