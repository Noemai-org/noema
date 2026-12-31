package anchor

// REC-07 (REQ-AUD-007; INV-11, INV-21): the checker names the newest anchor that matches the live chain, so a status can say when the Record was last witnessed.
// A mismatching anchor is never the newest; a stamp from the future (a clock jump, or a store that lies) is never the newest. SYNTHETIC chains.

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

func TestTheNewestMatchingAnchorIsNamedWithItsSequenceAndStamp(t *testing.T) {
	r := newRig(t)
	rows := chainRows(t, testTenant, 12, "")
	publishAt(t, r, rows[:5], KindScheduled, "")
	r.clk.Advance(time.Hour)
	want := publishAt(t, r, rows[:9], KindScheduled, "")
	res, err := Checker{Reader: r.f.reader(t, r.clk), Clock: r.clk}.Check(tctx(t), testTenant, rows)
	if err != nil || len(res.Findings) != 0 || res.Newest == nil {
		t.Fatalf("err %v %+v", err, res)
	}
	at, _ := time.Parse(stampLayout, want.Document.AnchoredAt)
	if res.Newest.Seq != 9 || !res.Newest.At.Equal(at) {
		t.Fatalf("newest %+v, want seq 9 at %v", *res.Newest, at)
	}
}

func TestNoAnchorMeansNoNewestAnchor(t *testing.T) {
	r := newRig(t)
	res, err := Checker{Reader: r.f.reader(t, r.clk), Clock: r.clk}.Check(tctx(t), testTenant, chainRows(t, testTenant, 3, ""))
	if err != nil || res.Anchors != 0 || res.Newest != nil {
		t.Fatalf("err %v %+v", err, res)
	}
}

// INV-11: an anchor the live chain does not match proves nothing about currency, however new its stamp.
func TestAMismatchingAnchorIsNeverTheNewest(t *testing.T) {
	r := newRig(t)
	honest := chainRows(t, testTenant, 12, "")
	publishAt(t, r, honest[:5], KindScheduled, "")
	r.clk.Advance(time.Hour)
	publishAt(t, r, honest, KindScheduled, "")
	res, err := Checker{Reader: r.f.reader(t, r.clk), Clock: r.clk}.Check(tctx(t), testTenant, chainRows(t, testTenant, 12, "rewritten"))
	if err != nil || len(res.Findings) != 2 || res.Newest != nil {
		t.Fatalf("a rewritten chain matches no anchor, so none is newest: err %v %+v", err, res)
	}
}

// EC clock jump: an anchor stamped after the checker's clock is not counted as the newest; an older matching anchor still is.
func TestAnAnchorStampedInTheFutureIsNotTheNewest(t *testing.T) {
	r := newRig(t)
	rows := chainRows(t, testTenant, 12, "")
	old := publishAt(t, r, rows[:5], KindScheduled, "")
	r.clk.Advance(48 * time.Hour)
	publishAt(t, r, rows, KindScheduled, "")
	behind := clock.NewManual(testStart().Add(time.Hour))
	res, err := Checker{Reader: r.f.reader(t, r.clk), Clock: behind}.Check(tctx(t), testTenant, rows)
	if err != nil || len(res.Findings) != 0 || res.Newest == nil {
		t.Fatalf("err %v %+v", err, res)
	}
	at, _ := time.Parse(stampLayout, old.Document.AnchoredAt)
	if res.Newest.Seq != 5 || !res.Newest.At.Equal(at) {
		t.Fatalf("newest %+v, want the older anchor (seq 5 at %v): the later one is stamped after the checker's clock", *res.Newest, at)
	}
	only := newRig(t)
	publishAt(t, only, rows, KindScheduled, "")
	res, err = Checker{Reader: only.f.reader(t, only.clk), Clock: clock.NewManual(testStart().Add(-time.Hour))}.Check(tctx(t), testTenant, rows)
	if err != nil || res.Anchors != 1 || res.Newest != nil {
		t.Fatalf("every matching anchor is from the future: there is no newest: err %v %+v", err, res)
	}
}
