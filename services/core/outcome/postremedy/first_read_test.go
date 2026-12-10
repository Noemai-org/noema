package postremedy_test

// OUT-06 slice 3, round 3 (A1132, A1133, A1134, A1147; REQ-VER-007, REQ-AUD-001, REQ-SEC-004; INV-37, INV-11, INV-12, INV-38; EC-E16, PERD 32.4): the watch takes its first read of the original when it
// opens. The read is the answer of find_effect for the original's key, believed by Outcome and given by the caller; no default stands in for it. It is written on the Record as a VERIFICATION_READ
// (core-outcome), in the watch's own transaction, and when it found the original the incident is opened at once and the watch closes LATE_SUCCESS with the hash of that read, so the room is never
// given back. No slot finding row is written (A1133). SYNTHETIC data only.

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/outcome/postremedy"
)

const readType = "VERIFICATION_READ"

// A1147: the first read is required and has no default. Without it, and with any member of it malformed, nothing is read or written; the same request with a good first read opens the watch.
func TestOpenWatchNeedsAFirstReadOfTheOriginalAndHasNoDefaultForIt(t *testing.T) {
	w := newWorld(t)
	r := w.remedy(t, 1)
	good := r.openRequest(w.clk.Now())
	nilRead := good
	nilRead.FirstRead = nil
	if res, err := w.writerA().OpenWatch(ctx(t), nilRead); !errors.Is(err, postremedy.ErrNoFirstRead) || res.WatchID != "" {
		t.Errorf("no first read: %+v %v, want ErrNoFirstRead and an empty result", res, err)
	}
	for name, mutate := range map[string]func(*postremedy.FirstRead){
		"no correlation":                func(f *postremedy.FirstRead) { f.CorrelationID = "" },
		"a correlation that is none":    func(f *postremedy.FirstRead) { f.CorrelationID = "corr" },
		"no answer":                     func(f *postremedy.FirstRead) { f.Answer = "" },
		"an answer that is none":        func(f *postremedy.FirstRead) { f.Answer = "ABSENT" },
		"a capability that is no pack":  func(f *postremedy.FirstRead) { f.Capability = "write" },
		"a target that is no reference": func(f *postremedy.FirstRead) { f.TargetRef = "rec 1" },
		"no instant":                    func(f *postremedy.FirstRead) { f.AsOf = time.Time{} },
		"an instant from the future":    func(f *postremedy.FirstRead) { f.AsOf = w.clk.Now().Add(time.Second) },
		"no in-flight horizon":          func(f *postremedy.FirstRead) { f.InFlightHorizonSeconds = nil },
		"a negative in-flight horizon":  func(f *postremedy.FirstRead) { f.InFlightHorizonSeconds = i64(-1) },
		"a found answer with no unit":   func(f *postremedy.FirstRead) { f.Answer, f.Magnitude = postremedy.AnswerFound, 5 },
		"a found answer with no magnitude": func(f *postremedy.FirstRead) {
			f.Answer, f.Unit = postremedy.AnswerFound, unit
		},
		"a found answer with a magnitude of zero": func(f *postremedy.FirstRead) {
			f.Answer, f.Unit, f.Magnitude = postremedy.AnswerFound, unit, 0
		},
		"a found answer with a magnitude above 2^53-1": func(f *postremedy.FirstRead) {
			f.Answer, f.Unit, f.Magnitude = postremedy.AnswerFound, unit, 9007199254740992
		},
		"a found answer with a unit that is none": func(f *postremedy.FirstRead) {
			f.Answer, f.Unit, f.Magnitude = postremedy.AnswerFound, "items", 5
		},
		"an absence that carries an exposure": func(f *postremedy.FirstRead) { f.Unit, f.Magnitude = unit, 5 },
	} {
		q := good
		fr := *good.FirstRead
		mutate(&fr)
		q.FirstRead = &fr
		if res, err := w.writerA().OpenWatch(ctx(t), q); !errors.Is(err, postremedy.ErrRequest) || res.WatchID != "" {
			t.Errorf("%s: %+v %v, want ErrRequest and an empty result", name, res, err)
		}
	}
	w.held(t, 0, 0, 0)
	if n := len(w.events(t, tenantA, readType)); n != 0 {
		t.Errorf("%d first reads on the Record after refused requests", n)
	}
	if _, err := w.writerA().OpenWatch(ctx(t), good); err != nil {
		t.Fatalf("control: the same request with a good first read opens the watch: %v", err)
	}
	w.held(t, 1, 1, 0)
}

// A1147 (b of the watch), A1133, REQ-AUD-001: a first read that does not find the original (ABSENT_AUTHORITATIVE or NOT_YET_KNOWN) opens the watch as it was: OPEN, no incident. The read is on the
// Record after the opening event, as core-outcome, at the minor the contract's table gives VERIFICATION_READ, with the contract's EffectFindingPayload; the watch, its events and the read are one
// transaction; no slot finding row is written.
func TestAFirstReadThatDoesNotFindTheOriginalIsOnTheRecordAndTheWatchStaysOpen(t *testing.T) {
	for _, answer := range []string{postremedy.AnswerAbsentAuthoritative, postremedy.AnswerNotYetKnown} {
		t.Run(answer, func(t *testing.T) {
			w := newWorld(t)
			r := w.remedy(t, 1)
			rowsBefore := w.slotFindings(t)
			q := r.openRequest(w.clk.Now())
			q.FirstRead.Answer = answer
			res, err := w.writerA().OpenWatch(ctx(t), q)
			if err != nil || res.Closed != nil || res.FirstReadID == "" || res.FirstReadEventID == "" {
				t.Fatalf("open: %+v %v", res, err)
			}
			evs := w.events(t, tenantA, "POST_REMEDY_WATCH_OPENED", readType, "INCIDENT_OPENED", "POST_REMEDY_WATCH_CLOSED")
			if len(evs) != 2 || evs[0].Type != "POST_REMEDY_WATCH_OPENED" || evs[1].Type != readType || evs[1].Seq <= evs[0].Seq {
				t.Fatalf("events %+v, want the opening event and then the first read", evs)
			}
			e := evs[1]
			minor, ok := contracts.EventMinor(readType)
			if !ok || e.WrittenBy != "core-outcome" || e.Actor != "core-outcome" || e.Column != minor || e.Signed != minor || e.ObjectRef != res.FirstReadID || e.ID != res.FirstReadEventID ||
				e.Correlation != corrOrig || !e.At.Equal(w.clk.Now()) {
				t.Errorf("event %+v, want core-outcome, %q in the column and in the signed body, object_ref %s, the original's correlation %s, the clock's instant", e, minor, res.FirstReadID, corrOrig)
			}
			var p contracts.RecordEventV4EffectFindingPayload
			decodeStrict(t, e.Payload, &p)
			want := contracts.RecordEventV4EffectFindingPayload{FindingAnswer: contracts.RecordEventV4EffectFindingPayloadFindingAnswer(answer), Capability: "ex.cap.write_record",
				TargetRef: "ex.record:rec_synth1", AsOf: "2026-12-10T09:00:00.000Z", InFlightHorizonSeconds: 60}
			if p != want {
				t.Errorf("payload %+v, want %+v", p, want)
			}
			if row := w.watchRow(t, res.WatchID); row.State != "OPEN" || row.Result != "" || row.EvidenceHash != "" || row.Xmin != evs[0].Xmin || row.Xmin != e.Xmin {
				t.Errorf("watch row %+v: want an OPEN watch written by the transaction (%s) of both events", row, e.Xmin)
			}
			if w.slotFindings(t) != rowsBefore {
				t.Errorf("a slot finding row was written by the first read (A1133)")
			}
			w.held(t, 1, 1, 0)
			w.verifies(t, tenantA)
		})
	}
}

// A1147 (a), A1129, A1133, A1134, INV-37: the original's late success happens BEFORE the watch opens. The first read finds it, so the watch opens, the incident opens at once with the full realised
// magnitude, and the watch closes LATE_SUCCESS naming the incident and the payload hash of that read, all in one transaction. The room is never released: the Record holds no NO_LATE_SUCCESS close,
// the database refuses one, and the writer refuses one.
func TestAFirstReadThatFindsTheOriginalOpensTheIncidentAtOnceAndTheRoomIsNeverReleased(t *testing.T) {
	w := newWorld(t)
	r := w.remedy(t, 1)
	w.reserveExposure(t, r, unit, 5)
	rowsBefore := w.slotFindings(t)
	res, err := w.writerA().OpenWatch(ctx(t), r.lateOpenRequest(w.clk.Now(), unit, 8)) // the realised magnitude is above the reservation: it is recorded in full (A1134)
	if err != nil || res.Closed == nil || res.Closed.Result != "LATE_SUCCESS" || res.Closed.IncidentID == "" || res.Closed.EvidenceHash == "" || res.FirstReadEventID == "" {
		t.Fatalf("open: %+v %v", res, err)
	}
	evs := w.events(t, tenantA, allThree[0], readType, allThree[2], allThree[1])
	if len(evs) != 4 || evs[0].Type != "POST_REMEDY_WATCH_OPENED" || evs[1].Type != readType || evs[2].Type != "INCIDENT_OPENED" || evs[3].Type != "POST_REMEDY_WATCH_CLOSED" {
		t.Fatalf("events %+v, want the opening event, the first read, INCIDENT_OPENED and the close, in that order", evs)
	}
	hash := w.payloadHash(t, res.FirstReadEventID)
	if res.Closed.EvidenceHash != hash || !strings.HasPrefix(hash, "sha256:") {
		t.Errorf("evidence hash %q, want the payload_hash of the first read's chain row %q", res.Closed.EvidenceHash, hash)
	}
	var ip contracts.RecordEventV4IncidentOpenedPayload
	decodeStrict(t, evs[2].Payload, &ip)
	if string(ip.Unit) != unit || ip.Magnitude != 8 || string(ip.IncidentId) != res.Closed.IncidentID || string(ip.DecisionId) != r.dec || string(ip.SlotKey) != r.slot {
		t.Errorf("incident payload %+v, want the full realised 8 of %s for %s", ip, unit, r.dec)
	}
	var cp contracts.RecordEventV4PostRemedyWatchClosedPayload
	decodeStrict(t, evs[3].Payload, &cp)
	if cp.Result != contracts.RecordEventV4PostRemedyWatchClosedPayloadResultLATESUCCESS || cp.IncidentId == nil || string(*cp.IncidentId) != res.Closed.IncidentID || cp.EvidenceHash == nil || string(*cp.EvidenceHash) != hash {
		t.Errorf("closing payload %+v, want LATE_SUCCESS naming the incident and the hash %s", cp, hash)
	}
	row := w.watchRow(t, res.WatchID)
	if row.State != "CLOSED" || row.Result != "LATE_SUCCESS" || row.Incident != res.Closed.IncidentID || row.EvidenceHash != hash || row.ClosedEvent != evs[3].ID {
		t.Errorf("watch row %+v, want CLOSED LATE_SUCCESS naming %s and the hash", row, res.Closed.IncidentID)
	}
	for i, e := range evs {
		if e.Xmin != evs[0].Xmin {
			t.Errorf("event %d was written by transaction %s, the first by %s: the watch, the read, the incident and the close are one transaction (EC-E16)", i, e.Xmin, evs[0].Xmin)
		}
	}
	if w.slotFindings(t) != rowsBefore {
		t.Errorf("a slot finding row was written (A1133)")
	}
	// the room is never released: the Record, which is all Trust reads, holds no close with no late success
	for _, e := range w.events(t, tenantA, "POST_REMEDY_WATCH_CLOSED") {
		var c contracts.RecordEventV4PostRemedyWatchClosedPayload
		decodeStrict(t, e.Payload, &c)
		if c.Result == contracts.RecordEventV4PostRemedyWatchClosedPayloadResultNOLATESUCCESS {
			t.Errorf("the Record holds a close with no late success: %+v", c)
		}
	}
	// the database refuses such a close, and so does the writer, and a late close is not repeated
	_, derr := w.outA.Exec(ctx(t), `SELECT post_remedy_watch_close($1, 'NO_LATE_SUCCESS', NULL, NULL, $2)`, res.WatchID, evs[3].ID)
	var pe *pgconn.PgError
	if !errors.As(derr, &pe) || pe.Code != "23000" {
		t.Errorf("post_remedy_watch_close with no late success on a closed watch: %v, want SQLSTATE 23000", derr)
	}
	w.clk.Advance(2 * time.Hour)
	if _, err := w.writerA().CloseWatch(ctx(t), closeReq(postremedy.OpenResult{WatchID: res.WatchID}, nil)); !errors.Is(err, postremedy.ErrClosedDifferently) {
		t.Errorf("CloseWatch with no late success: %v, want ErrClosedDifferently", err)
	}
	w.held(t, 3, 1, 1)
	w.verifies(t, tenantA)
}

// A1132 (the transactional form), EC-E16: OpenIn writes the watch, its first read and, on a found original, the incident and the close in the caller's transaction and commits nothing. A rollback leaves
// nothing, not the caller's own earlier event either; a commit leaves all of it.
func TestOpenInWritesInTheCallersTransactionAndLeavesTheCommitToIt(t *testing.T) {
	for name, found := range map[string]bool{"a first read that does not find the original": false, "a first read that finds the original": true} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			r := w.remedy(t, 1)
			q := r.openRequest(w.clk.Now())
			events := 2
			if found {
				q = r.lateOpenRequest(w.clk.Now(), unit, 5)
				events = 4
			}
			for _, commit := range []bool{false, true} {
				tx, err := w.outA.BeginTx(ctx(t), pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
				if err != nil {
					t.Fatal(err)
				}
				seed := w.appendIn(t, tx, "evr_callers1")
				res, err := w.writerA().OpenIn(ctx(t), tx, q)
				if err != nil || res.WatchID == "" || res.Replayed {
					_ = tx.Rollback(ctx(t))
					t.Fatalf("OpenIn: %+v %v", res, err)
				}
				if (res.Closed != nil) != found {
					t.Errorf("closed %v, want %v", res.Closed != nil, found)
				}
				if !commit {
					if err := tx.Rollback(ctx(t)); err != nil {
						t.Fatal(err)
					}
					w.held(t, 0, 0, 0)
					if n := len(w.events(t, tenantA, readType, "WATCH_CREATED")); n != 0 {
						t.Fatalf("%d events on the Record after a rollback, the caller's own included", n)
					}
					continue
				}
				if err := tx.Commit(ctx(t)); err != nil {
					t.Fatal(err)
				}
				all := w.events(t, tenantA, allThree[0], readType, allThree[1], allThree[2], "WATCH_CREATED")
				if len(all) != events+1 {
					t.Fatalf("%d events after the commit, want %d (the caller's and the writer's)", len(all), events+1)
				}
				for _, e := range all {
					if e.Xmin != all[0].Xmin {
						t.Errorf("%s written by %s, the caller's %s by %s: one transaction", e.Type, e.Xmin, seed, all[0].Xmin)
					}
				}
			}
		})
	}
}

// EC-E16, PERD 32.4: the Record comes first and a failed append leaves nothing. The watch with a first read appends two events, a found original four: a refusal of any one of them leaves no event, no
// row and no incident, and the same request on a healthy Record then opens the watch.
func TestOpenWatchWhoseAppendFailsAtAnyEventLeavesNothing(t *testing.T) {
	w := newWorld(t)
	r := w.remedy(t, 1)
	for _, c := range []struct {
		name   string
		q      postremedy.OpenRequest
		events int32
	}{{"a first read that does not find it", r.openRequest(base), 2}, {"a first read that finds it", r.lateOpenRequest(base, unit, 5), 4}} {
		for n := int32(1); n <= c.events; n++ {
			res, err := w.writer(w.outA, w.readA, n).OpenWatch(ctx(t), c.q)
			if !errors.Is(err, postremedy.ErrRecord) || res.WatchID != "" {
				t.Fatalf("%s, append %d refused: %+v %v, want ErrRecord and an empty result", c.name, n, res, err)
			}
			w.held(t, 0, 0, 0)
			if got := len(w.events(t, tenantA, readType)); got != 0 {
				t.Fatalf("%s, append %d refused: %d reads left on the Record", c.name, n, got)
			}
		}
	}
	if _, err := w.writerA().OpenWatch(ctx(t), r.lateOpenRequest(base, unit, 5)); err != nil {
		t.Fatalf("control: a healthy Record opens it: %v", err)
	}
}

// INV-37 (replay), AGENT-08: a second delivery of the open writes nothing, whether the first one left the watch open or closed it with a late success, and returns the first watch; it does not read the
// original again.
func TestOpenWatchReplayWithAFirstReadWritesNothingTwice(t *testing.T) {
	for name, found := range map[string]bool{"open": false, "closed with a late success": true} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			r := w.remedy(t, 1)
			q := r.openRequest(base)
			if found {
				q = r.lateOpenRequest(base, unit, 5)
			}
			first, err := w.writerA().OpenWatch(ctx(t), q)
			if err != nil {
				t.Fatal(err)
			}
			before := len(w.events(t, tenantA, allThree[0], readType, allThree[1], allThree[2]))
			again, err := w.writerA().OpenWatch(ctx(t), q)
			if err != nil || !again.Replayed || again.WatchID != first.WatchID || again.EventID != first.EventID {
				t.Fatalf("replay: %+v %v, want the first watch %+v, replayed", again, err, first)
			}
			if after := len(w.events(t, tenantA, allThree[0], readType, allThree[1], allThree[2])); after != before {
				t.Errorf("%d events after the replay, %d before", after, before)
			}
		})
	}
}

// A1136 (D8): every event this package writes carries the minor of the contract's table for its type, in the column and in the signed body, and not a literal of its own.
func TestEveryEventCarriesTheVersionOfTheContractTable(t *testing.T) {
	w := newWorld(t)
	r := w.remedy(t, 1)
	if _, err := w.writerA().OpenWatch(ctx(t), r.lateOpenRequest(base, unit, 5)); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, e := range w.events(t, tenantA, allThree[0], readType, allThree[1], allThree[2]) {
		minor, ok := contracts.EventMinor(e.Type)
		if !ok || e.Column != minor || e.Signed != minor {
			t.Errorf("%s: column %q, signed %q, the table says %q", e.Type, e.Column, e.Signed, minor)
		}
		seen[e.Type] = true
	}
	if len(seen) != 4 {
		t.Errorf("saw %v, want all four event types", seen)
	}
}

// INV-37, AGENT-08 (the transactional form): OpenIn of a decision whose watch is on the verified Record writes nothing and returns that watch as a replay, so a redelivery that reaches a store's own
// transaction cannot open a second one.
func TestOpenInOfAWatchThatIsOnTheRecordWritesNothingAndReturnsIt(t *testing.T) {
	w := newWorld(t)
	r := w.remedy(t, 1)
	q := r.openRequest(w.clk.Now())
	first, err := w.writerA().OpenWatch(ctx(t), q)
	if err != nil {
		t.Fatal(err)
	}
	before := len(w.events(t, tenantA, allThree[0], readType, allThree[1], allThree[2]))
	tx, err := w.outA.BeginTx(ctx(t), pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	again, err := w.writerA().OpenIn(ctx(t), tx, q)
	if err != nil || !again.Replayed || again.WatchID != first.WatchID {
		_ = tx.Rollback(ctx(t))
		t.Fatalf("OpenIn of an open watch: %+v %v, want the first watch %s, replayed", again, err, first.WatchID)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	if after := len(w.events(t, tenantA, allThree[0], readType, allThree[1], allThree[2])); after != before {
		t.Errorf("%d events after the replay, %d before", after, before)
	}
	w.held(t, 1, 1, 0)
}
