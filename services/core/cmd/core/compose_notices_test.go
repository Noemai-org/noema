package main

// OUT-04 (REQ-API-008, REQ-RCV-004, REQ-RES-005; INV-07, INV-12, INV-19, INV-20, INV-30; EC-S16, EC-S21, EC-X17, EC-E07, EC-T01): a notice asks for one fresh evaluation of what waits on its subject, and is
// never a fact. All data is SYNTHETIC.

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/notices"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

// REQ-API-008, EC-S16, EC-X17: a duplicate delivery adds nothing. The evaluation is the investigation's own, as its own recorded session, on the latest version of its intent.
func TestOUT04ANoticeSentTwiceHasTheWaitingInvestigationEvaluatedOnce(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.waits()
	wtEvent(w, 1)
	wtEvent(w, 1)
	w.pass()
	w.pass()
	calls := w.runner.made()
	if len(calls) != 1 {
		t.Fatalf("%d evaluations; want one", len(calls))
	}
	c := calls[0]
	if c.s.TenantID != clzTenant || c.s.PrincipalID != clzUser || c.s.AuthnRef != resSession(clzUser, apiEpoch.Unix()) || c.ref != ansIntent+"@2" || c.inv.State != "EVALUATING" || c.inv.Version != 4 || c.t.InputReceivedRef != resInput || c.t.RequestID != resRequest {
		t.Errorf("evaluated %+v", c)
	}
	if !regexp.MustCompile(`\A[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}\z`).MatchString(c.turn) || c.turn == resRequest {
		t.Errorf("the evaluation is keyed %q; want an id of its own", c.turn)
	}
	if n := w.count("INBOUND_EVENT_RECEIVED"); n != 1 {
		t.Errorf("INBOUND_EVENT_RECEIVED %d times; want once", n)
	}
	if w.state() != "EVALUATING" || w.inbox() != "evt-1 TRIGGERED" || w.triggers() != "NOTICE 4" {
		t.Errorf("state %s, inbox %s, triggers %s", w.state(), w.inbox(), w.triggers())
	}
}

// With the real runner the source is read again, once, and Trust answers on that reading: in this world its gates refuse, which no notice could have said.
func TestOUT04TheSourceIsReadAgainAndTrustAnswers(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.cont.runner = w.resWorld.runner
	w.waits()
	before := len(w.events())
	wtEvent(w, 1)
	w.pass()
	if after := w.events()[before:]; !wtHas(after, "INBOUND_EVENT_RECEIVED INVESTIGATION_STATE_CHANGED") || !wtHas(after, "EVIDENCE_READ INVESTIGATION_STATE_CHANGED") || len(w.ev.reads) != 1 || w.state() != "REJECTED" {
		t.Errorf("state %s, events %v", w.state(), after)
	}
}

// INV-19, EC-S21: a delivery that does not fit, or names a source, a tenant or a subject nobody bound, changes nothing. Its text cannot choose a tenant.
func TestOUT04ADeliveryThatDoesNotFitChangesNothing(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.waits()
	before := len(w.events())
	for _, body := range []string{
		`not json`, `{}`, `{"event":"synthetic","synthetic":true}`,
		wtNotice("syn.src.unknown", "evt-a", "thing_a"),
		wtNotice(wtOther, "evt-b", "thing_a"), // the other tenant's source, the same words
		wtNotice(wtSource, "evt-c", "thing_nobody_asked_about"),
		wtNotice(wtSource, "evt-d", "thing a'; --"),
		strings.Replace(wtNotice(wtSource, "evt-e", "thing_a"), `"payload"`, `"tenant_id":"ten_bb","payload"`, 1),
		strings.Replace(wtNotice(wtSource, "evt-f", "thing_a"), "2026-12-09T08:00:00Z", "yesterday", 1),
		strings.Replace(wtNotice(wtSource, "evt-g", "thing_a"), `"1.0"`, `"9.0"`, 1),
	} {
		w.relay.send(body)
	}
	w.pass()
	if len(w.events()) != before || w.state() != "WAITING" || len(w.runner.made()) != 0 {
		t.Errorf("state %s, events %v", w.state(), w.events()[before:])
	}
	if got := w.inbox(); got != "evt-b NO_SUBJECT, evt-c NO_SUBJECT" {
		t.Errorf("inbox %s", got)
	}
	if w.puller.after != int64(len(w.relay.held)) {
		t.Errorf("the place is %d: a misfit holds the ones behind it", w.puller.after)
	}
}

// INV-19: a notice that lies. The source still says what it said, so the investigation waits again, and the same notice does not ask twice; a later one does.
func TestOUT04ANoticeTheSourceDoesNotBearOutLeavesTheWait(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.again()
	w.waits()
	wtEvent(w, 1)
	w.pass()
	w.pass()
	if len(w.runner.made()) != 1 || w.state() != "WAITING" {
		t.Fatalf("%d evaluations, state %s", len(w.runner.made()), w.state())
	}
	wtEvent(w, 2)
	w.pass()
	calls := w.runner.made()
	if len(calls) != 2 || calls[0].turn == calls[1].turn || w.inbox() != "evt-1 TRIGGERED, evt-2 TRIGGERED" {
		t.Errorf("%d evaluations, inbox %s", len(calls), w.inbox())
	}
}

// EC-E07: a thousand notices about one subject, out of order, are one fresh reading.
func TestOUT04AThousandNoticesAreOneEvaluation(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.again()
	w.waits()
	for n := 1000; n > 0; n-- {
		wtEvent(w, n)
	}
	w.pass()
	w.pass()
	if n := len(w.runner.made()); n != 1 {
		t.Errorf("%d evaluations; want one", n)
	}
	if strings.Contains(w.inbox(), "open") || w.count("INBOUND_EVENT_RECEIVED") != 1000 {
		t.Errorf("%d on the Record, some still open: %v", w.count("INBOUND_EVENT_RECEIVED"), strings.Contains(w.inbox(), "open"))
	}
}

// The id of an event names one body: another body under it is not taken, and the first stands.
func TestOUT04AnEventIdWithAnotherBodyIsNotTaken(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.again()
	w.waits()
	wtEvent(w, 1)
	w.relay.send(strings.Replace(wtNotice(wtSource, "evt-1", "thing_a"), "DONE", "UNDONE", 1))
	w.pass()
	if len(w.runner.made()) != 1 || w.count("INBOUND_EVENT_RECEIVED") != 1 || w.inbox() != "evt-1 TRIGGERED" {
		t.Errorf("%d evaluations, inbox %s", len(w.runner.made()), w.inbox())
	}
}

// What the store answers: the first body, the same again, another one under its id. A notice that already ended the wait does not end the next one, though the process stopped before it was settled.
func TestOUT04TheInboxSaysWhatItDidWithAnEvent(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.again()
	w.waits()
	st := w.in.rec.stores[clzTenant]
	put := func(id, hash string) investigations.Accepted {
		t.Helper()
		got, err := st.Accept(clzCtx(t), clzTenant, id, investigations.Inbound{Source: wtSource, EventID: "evt-1", EventType: "thing.changed", SubjectRef: wtSubject, BodyHash: "sha256:" + strings.Repeat(hash, 64), OccurredAt: w.clk.Now()}, w.clk.Now())
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if a, b, c := put("ibe_01", "a"), put("ibe_02", "a"), put("ibe_03", "b"); a != investigations.AcceptedNew || b != investigations.AcceptedRepeat || c != investigations.AcceptedConflict {
		t.Errorf("answers %s, %s, %s", a, b, c)
	}
	if moved, err := w.cont.begin(clzCtx(t), clzTenant, w.about(), investigations.CauseNotice, "ibe_01"); err != nil || !moved {
		t.Fatal(moved, err)
	}
	w.cont.wg.Wait()
	if w.inbox() != "evt-1 open" || w.state() != "WAITING" {
		t.Fatalf("inbox %s, state %s", w.inbox(), w.state())
	}
	w.pass()
	if n := len(w.runner.made()); n != 1 || w.inbox() != "evt-1 TRIGGERED" {
		t.Errorf("%d evaluations, inbox %s", n, w.inbox())
	}
}

// REQ-RCV-004, INV-07, INV-20: a notice that comes when nothing waits is evidence on the conversation and moves nothing, whatever the state.
func TestOUT04ANoticeForWhatDoesNotWaitIsRecordedAndMovesNothing(t *testing.T) {
	t.Parallel()
	for _, state := range []string{"AWAITING_CLARIFICATION", "AWAITING_CONFIRMATION", "PLANNED", "EXECUTING", "AWAITING_VERIFICATION", "AWAITING_EXTERNAL_OUTCOME", "RECOVERING", "BLOCKED_UNKNOWN", "ESCALATING", "EXPLAINING", "COMPLETED", "ESCALATED", "REJECTED", "DORMANT", "EXPIRED"} {
		t.Run(state, func(t *testing.T) {
			w := newWtWorld(t)
			w.waits()
			w.put(state)
			before := len(w.events())
			wtEvent(w, 1)
			w.pass()
			w.pass()
			if got := strings.Join(w.events()[before:], " "); got != "INBOUND_EVENT_RECEIVED" || w.state() != state || len(w.runner.made()) != 0 || w.inbox() != "evt-1 NOT_WAITING" {
				t.Errorf("events %s, state %s, inbox %s", got, w.state(), w.inbox())
			}
		})
	}
}

// INV-07, AGENT-08: an investigation that waits after it spent a grant is a person's. Nothing evaluates it, so nothing can send a second write.
func TestOUT04AnInvestigationThatSpentAGrantIsNotEvaluated(t *testing.T) {
	t.Parallel()
	for _, event := range []string{"GRANT_SPENT", "DISPATCH_ATTEMPTED"} {
		t.Run(event, func(t *testing.T) {
			w := newWtWorld(t)
			w.waitsUntil(w.clk.Now().Add(-time.Minute))
			w.append(event, "grt_synthetic", nil)
			wtEvent(w, 1)
			w.pass()
			if applied, err := w.lapses.ApplyLapse(clzCtx(t), clzTenant, resInv, waitDue); err != nil || applied.Applied {
				t.Errorf("the time applied %+v, %v", applied, err)
			}
			if w.state() != "WAITING" || len(w.runner.made()) != 0 || w.inbox() != "evt-1 NOT_WAITING" {
				t.Errorf("state %s, inbox %s", w.state(), w.inbox())
			}
		})
	}
}

// EC-T01: a notice that arrives while a run reads the source waits for that run, because the run may have read too early; and not for ever.
func TestOUT04ANoticeDuringARunIsKeptForItsEnd(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.again()
	w.move("RECEIVED", "INTERPRETING", 0)
	w.move("INTERPRETING", "EVALUATING", 1)
	wtEvent(w, 1)
	w.pass()
	if w.inbox() != "evt-1 open" || len(w.runner.made()) != 0 {
		t.Fatalf("inbox %s", w.inbox())
	}
	w.move("EVALUATING", "WAITING", 2)
	w.pass()
	if len(w.runner.made()) != 1 {
		t.Fatalf("%d evaluations after the run ended; want one", len(w.runner.made()))
	}
	w.pass()
	w.move("WAITING", "EVALUATING", 5)
	wtEvent(w, 2)
	w.pass()
	w.clk.Advance(w.cont.run)
	w.pass()
	if w.inbox() != "evt-1 TRIGGERED, evt-2 open" {
		t.Errorf("at the bound: inbox %s", w.inbox())
	}
	w.clk.Advance(time.Millisecond)
	w.pass()
	if w.inbox() != "evt-1 TRIGGERED, evt-2 NOT_WAITING" {
		t.Errorf("past the bound: inbox %s", w.inbox())
	}
}

// INV-30: a process that stopped between the inbox and the evaluation. The next one finds the notice from the inbox, although it pulls it again as a repeat.
func TestOUT04ANoticeKeptBeforeACrashIsActedOnAfterIt(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.waits()
	wtEvent(w, 1)
	w.puller.pull(clzCtx(t), map[string]int{})
	if w.inbox() != "evt-1 open" {
		t.Fatalf("inbox %s", w.inbox())
	}
	w.puller = w.pull(w.process())
	w.pass()
	if len(w.runner.made()) != 1 || w.count("INBOUND_EVENT_RECEIVED") != 1 || w.inbox() != "evt-1 TRIGGERED" {
		t.Errorf("%d evaluations, inbox %s", len(w.runner.made()), w.inbox())
	}
}

// No place is free: the row keeps waiting and the notice keeps its turn, so an investigation never leaves its wait with nobody to evaluate it.
func TestOUT04WithNoFreePlaceNothingMoves(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.waits()
	release, err := w.cont.place()
	if err != nil {
		t.Fatal(err)
	}
	wtEvent(w, 1)
	w.puller.pass(clzCtx(t))
	if w.state() != "WAITING" || w.inbox() != "evt-1 open" {
		t.Fatalf("state %s, inbox %s", w.state(), w.inbox())
	}
	release()
	w.pass()
	if len(w.runner.made()) != 1 {
		t.Errorf("%d evaluations once a place was free; want one", len(w.runner.made()))
	}
}

// A relay that is down, or answers with too much, loses nothing: what is open is settled, and the place does not move past what was not taken.
func TestOUT04ARelayThatFailsLosesNothing(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	log := &bytes.Buffer{}
	w.puller.log = slog.New(slog.NewTextHandler(log, nil))
	w.again()
	w.waits()
	wtEvent(w, 1)
	w.puller.pull(clzCtx(t), map[string]int{})
	w.relay.err = errors.New("synthetic-secret-address refused")
	w.pass()
	if len(w.runner.made()) != 1 || strings.Contains(log.String(), "synthetic-secret-address") || !strings.Contains(log.String(), "the relay gave no notices") {
		t.Errorf("%d evaluations, log %s", len(w.runner.made()), log)
	}
	w.relay.err, w.relay.most = nil, 2
	for n := 2; n < 12; n++ {
		wtEvent(w, n)
	}
	w.pass()
	if w.puller.after != 11 || w.count("INBOUND_EVENT_RECEIVED") != 11 {
		t.Errorf("the place is %d, %d on the Record: a page that is too large must be asked for in smaller ones (%v)", w.puller.after, w.count("INBOUND_EVENT_RECEIVED"), w.relay.asked)
	}
}

// EC-E16: when the Record cannot be written the notice is not kept, the place does not move, and the next pass takes it.
func TestOUT04ANoticeThatCannotBeRecordedIsTakenLater(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.waits()
	wtEvent(w, 1)
	st := w.in.rec.stores[clzTenant]
	real := st.Appender
	st.Appender = brokenAppender(real)
	w.puller.pass(clzCtx(t))
	if w.puller.after != 0 || w.inbox() != "" || w.state() != "WAITING" {
		t.Fatalf("the place is %d, inbox %s", w.puller.after, w.inbox())
	}
	st.Appender = real
	w.pass()
	if len(w.runner.made()) != 1 {
		t.Errorf("%d evaluations", len(w.runner.made()))
	}
}

// AGENT-16: every bound is a setting. None given is no puller, some given is a start that fails and names the setting, never its value.
func TestOUT04TheSettingsAreAllGivenOrNone(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	dir := t.TempDir()
	file := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o400); err != nil {
			t.Fatal(err)
		}
		return p
	}
	source := func(tenant string) string {
		return `{"sources":[{"source":"syn.src.one","tenant_id":"` + tenant + `","subject_member":"thing_ref","subject_kind":"syn.thing"}]}`
	}
	full := envMap{EnvNoticeRelayURL: "http://relay.invalid:8090", EnvNoticeRelayTokenFile: file("token", "synthetic-token\n"), EnvNoticeSourcesFile: file("sources", source(clzTenant)), EnvNoticeTimeoutMS: "1000", EnvNoticePollMS: "1000",
		EnvNoticePage: "10", EnvNoticeMaxBytes: "4096"}
	build := func(e envMap, c *waitContinuation) (*noticePuller, error) {
		return buildNotices(Env{Getenv: e.get, ReadFile: os.ReadFile}, w.clk, ids.New(w.clk, nil), c, nil)
	}
	if p, err := build(full, w.cont); err != nil || p == nil || p.page != 10 || p.poll != time.Second {
		t.Fatalf("%+v, %v", p, err)
	}
	if p, err := build(envMap{}, w.cont); p != nil || err != nil {
		t.Errorf("no setting: %v, %v", p, err)
	}
	if p, err := build(full, nil); p != nil || err == nil {
		t.Errorf("nothing that waits: %v, %v", p, err)
	}
	for name := range full {
		for _, bad := range []string{"", "-1 synthetic-bad-value"} {
			e := envMap{}
			for k, v := range full {
				e[k] = v
			}
			e[name] = bad
			if p, err := build(e, w.cont); p != nil || err == nil || !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), "synthetic-bad-value") && name != EnvNoticeRelayTokenFile {
				t.Errorf("%s=%q: %v, %v", name, bad, p, err)
			}
		}
	}
	full[EnvNoticeSourcesFile] = file("stranger", source("ten_stranger"))
	if p, err := build(full, w.cont); p != nil || err == nil {
		t.Errorf("a tenant this core does not serve: %v, %v", p, err)
	}
}

// The puller stops with the process, and a nil one is nothing.
func TestOUT04ThePullerStartsAndStops(t *testing.T) {
	t.Parallel()
	w := newWtWorld(t)
	w.waits()
	wtEvent(w, 1)
	s := &waitSurface{waits: w.cont, notices: w.puller}
	s.Start(context.Background())
	for range 500 {
		if len(w.runner.made()) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	s.Stop()
	s.Stop()
	if len(w.runner.made()) != 1 {
		t.Errorf("%d evaluations", len(w.runner.made()))
	}
	if _, err := w.cont.place(); !errors.Is(err, errWaitShut) {
		t.Errorf("a place after the end: %v", err)
	}
	(*waitSurface)(nil).Start(context.Background())
	(*waitSurface)(nil).Stop()
	(*noticePuller)(nil).Start(context.Background())
	(*noticePuller)(nil).Stop()
}

var _ noticeRelay = (*notices.Relay)(nil)
var _ answerRunner = (*orchestrator.WriteRunner)(nil)
