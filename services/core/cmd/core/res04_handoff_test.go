package main

// RES-04 (REQ-RES-004, REQ-TRU-010; INV-04, INV-20; A1965, A2153; SYNTHETIC): after a confirmed correction nothing more is written to the corrected target, and the matter still reaches a person. Trust's real intake and
// recorder, the operator's opening and Outcome's verification run over one PostgreSQL.

import "testing"

func TestA2153AfterAConfirmedCorrectionNothingIsWrittenAndTheHandoffIsStillDelivered(t *testing.T) {
	w, _, adm := newHandoffWorld(t)
	rs, _ := tiParts(t, tiVerified(t))
	w.svc.Ports.Reconciler = fzCompensated{rs}
	w.seal("AA1", us18Pack.After)
	res, err := w.run.RunWrite(deadline(t), us18Session, us18Turn)
	if err != nil || res.Investigation.State != "ESCALATING" {
		t.Fatalf("%+v, %v; want the matter handed over", res.Investigation, err)
	}
	if n := w.count(`SELECT count(*) FROM record_event WHERE event_type = 'CONTRADICTION_FREEZE_SET' AND payload ->> 'cause' = '` + fzPack.CompensationCause + `'`); n != 1 {
		t.Errorf("%d freeze rows for the correction; want 1", n)
	}
	for what, query := range map[string]string{
		"grants": `SELECT count(*) FROM decision_grant`,
		"writes": `SELECT count(*) FROM record_event WHERE event_type IN ('GRANT_ISSUED', 'GRANT_SPENT', 'DISPATCH_ATTEMPTED', 'RECEIPT')`,
	} {
		if n := w.count(query); n != 0 || w.executed != 0 {
			t.Errorf("%d %s and %d executions after a confirmed correction; want none", n, what, w.executed)
		}
	}
	rows := handoffs(t, w, adm)
	if len(rows) != 1 || !rows[0].Waiting || rows[0].Reason != "TARGET_FROZEN" {
		t.Fatalf("%+v; want one handoff, waiting for a person", rows)
	}
	if _, first := w.openRef(adm, rows[0].Ref); !first {
		t.Fatal("the operator's opening was not the first")
	}
	w.arrivals()(1)
	if s := w.stateOf(); s != "ESCALATED" {
		t.Errorf("the investigation is %s; want ESCALATED, because the handoff was delivered and verified", s)
	}
}
