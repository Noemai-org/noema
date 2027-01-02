package main

// OUT-04: every tenant has its own place among the notices of the relay (REQ-API-008, REQ-SEC-004; INV-12, EC-S21): what one tenant cannot keep holds no other tenant up, and is not lost. All data is SYNTHETIC.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
)

// deadLogin is a tenant's login that is refused.
type deadLogin struct{}

func (deadLogin) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return nil, errors.New("synthetic: this tenant's login is refused")
}

// breaks puts a changed copy of the tenant's store in its place and gives back what mends it.
func (w *wtWorld) breaks(tenant string, how func(*investigations.Store)) (mend func()) {
	real, _ := w.in.rec.For(tenant)
	broken := *real
	how(&broken)
	w.in.rec.swapStore(tenant, &broken)
	return func() { w.in.rec.swapStore(tenant, real) }
}

func noLogin(s *investigations.Store)  { s.Pool = deadLogin{} }
func noRecord(s *investigations.Store) { s.Appender = brokenAppender(s.Appender) }

func TestOUT04OneTenantsFaultStopsNoOtherTenantsNotices(t *testing.T) {
	for name, how := range map[string]func(*investigations.Store){"the login is refused": noLogin, "the tenant has no login": func(s *investigations.Store) { s.Pool = nil }} {
		t.Run(name, func(t *testing.T) {
			w := newWtWorld(t)
			w.puller.page, w.puller.limit = 2, 2 // this tenant's notice stands on a later page than the first one that fails
			w.again()
			w.waits()
			mend := w.breaks("ten_bb", how)
			for n := range 3 {
				w.relay.send(wtNotice(wtOther, fmt.Sprintf("other-%d", n+1), "thing_a"))
			}
			wtEvent(w, 1)
			w.pass()
			w.pass()
			if len(w.runner.made()) != 1 || w.inbox() != "evt-1 TRIGGERED" {
				t.Fatalf("%d evaluations, inbox %q", len(w.runner.made()), w.inbox())
			}
			if w.puller.after != 0 {
				t.Fatalf("the place is %d: it went past what the other tenant did not keep", w.puller.after)
			}
			mend()
			wtEvent(w, 2)
			w.pass()
			if got := w.inbox(); got != "evt-1 TRIGGERED, other-1 NO_SUBJECT, other-2 NO_SUBJECT, other-3 NO_SUBJECT, evt-2 TRIGGERED" {
				t.Errorf("inbox %q: what was not kept is taken in its order, once", got)
			}
			if w.puller.after != 5 {
				t.Errorf("the place is %d", w.puller.after)
			}
		})
	}
}

// A process that stops while one tenant is away loses nothing of either tenant, and keeps nothing twice.
func TestOUT04ARestartLosesNoNoticeOfATenantThatWasAway(t *testing.T) {
	w := newWtWorld(t)
	w.again()
	w.waits()
	mend := w.breaks("ten_bb", noLogin)
	w.relay.send(wtNotice(wtOther, "other-1", "thing_a"))
	wtEvent(w, 1)
	w.pass()
	w.puller = w.pull(w.process())
	w.pass()
	mend()
	w.puller = w.pull(w.process())
	w.pass()
	if got := w.inbox(); got != "evt-1 TRIGGERED, other-1 NO_SUBJECT" {
		t.Errorf("inbox %q", got)
	}
	if n := w.count("INBOUND_EVENT_RECEIVED"); n != 1 || len(w.runner.made()) != 1 {
		t.Errorf("%d on this tenant's Record, %d evaluations", n, len(w.runner.made()))
	}
}

// Two tenants that are away at different places each come back to their own.
func TestOUT04TwoTenantsThatWereAwayEachGoOnFromTheirOwnPlace(t *testing.T) {
	w := newWtWorld(t)
	w.again()
	w.waits()
	wtEvent(w, 1)
	w.relay.send(wtNotice(wtOther, "other-1", "thing_a"))
	wtEvent(w, 2)
	w.relay.send(wtNotice(wtOther, "other-2", "thing_a"))
	mendOther, mendThis := w.breaks("ten_bb", noLogin), w.breaks(clzTenant, noRecord)
	w.puller.pull(clzCtx(t), map[string]int{})
	if w.puller.after != 0 || w.inbox() != "" {
		t.Fatalf("the place is %d, inbox %q", w.puller.after, w.inbox())
	}
	mendThis()
	w.pass()
	if w.puller.after != 1 || w.inbox() != "evt-1 TRIGGERED, evt-2 TRIGGERED" {
		t.Fatalf("the place is %d, inbox %q", w.puller.after, w.inbox())
	}
	mendOther()
	w.pass()
	if got := w.inbox(); w.puller.after != 4 || got != "evt-1 TRIGGERED, evt-2 TRIGGERED, other-1 NO_SUBJECT, other-2 NO_SUBJECT" {
		t.Errorf("the place is %d, inbox %q", w.puller.after, got)
	}
}

// While a tenant is away its deliveries are asked for again at every pass. What was counted before is not counted again, and the fault is said once a pass, not once a notice.
func TestOUT04WhatIsAskedForAgainIsCountedOnce(t *testing.T) {
	w := newWtWorld(t)
	log := &bytes.Buffer{}
	w.puller.log = slog.New(slog.NewTextHandler(log, nil))
	w.breaks("ten_bb", noLogin)
	w.relay.send(wtNotice(wtOther, "other-1", "thing_a"))
	w.relay.send(wtNotice(wtOther, "other-2", "thing_a"))
	w.relay.send(`not a notice`)
	wtEvent(w, 1)
	first, second := map[string]int{}, map[string]int{}
	w.puller.pull(clzCtx(t), first)
	w.puller.pull(clzCtx(t), second)
	if len(first) != 2 || len(second) != 0 {
		t.Errorf("counted %v and then %v", first, second)
	}
	if n := strings.Count(log.String(), "a notice was not kept"); n != 2 {
		t.Errorf("the fault was said %d times in two pulls", n)
	}
}
