package disclosure_test

// REC-15 (REQ-AUD-004; INV-21, INV-12, AGENT-13; SYNTHETIC): the range selection and the redaction of an incident disclosure bundle.

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/bundle"
	"github.com/Noemai-org/noema/services/core/record/disclosure"
)

func str(s string) *string { return &s }

// chainOf builds n synthetic events that chain: each prev_hash is the hash before it.
func chainOf(n int, payload func(i int) *string) bundle.Bundle {
	b := bundle.Bundle{Format: "record-bundle/v1", TenantID: "ten_aa"}
	prev := strings.Repeat("0", 64)
	for i := 1; i <= n; i++ {
		h := fmt.Sprintf("%064x", i)
		b.Events = append(b.Events, bundle.Event{Seq: int64(i), EventID: fmt.Sprintf("ev_%02d", i), PrevHash: prev, Hash: h, Payload: payload(i), PayloadHash: "sha256:" + h})
		prev = h
	}
	b.Head = bundle.Head{Seq: int64(n), Hash: prev}
	return b
}

func plain(int) *string { return str(`{"note":"ok"}`) }

func TestARangeKeepsExactlyItsEventsAndSetsTheHeadToTheLast(t *testing.T) { // REQ-AUD-004
	got, err := disclosure.SelectRange(chainOf(6, plain), 2, 4)
	if err != nil || len(got.Events) != 3 || got.Events[0].Seq != 2 || got.Events[2].Seq != 4 {
		t.Fatalf("%+v %v", got.Events, err)
	}
	if got.Head.Seq != 4 || got.Head.Hash != got.Events[2].Hash || got.TenantID != "ten_aa" {
		t.Fatalf("head %+v tenant %q", got.Head, got.TenantID)
	}
}

func TestARangeOutsideTheBundleOrEmptyOrInvertedIsRefused(t *testing.T) { // REQ-AUD-004
	b := chainOf(5, plain)
	for name, r := range map[string][2]int64{"inverted": {4, 2}, "zero start": {0, 3}, "past the head": {3, 9}, "one past the head": {3, 6}, "wholly past": {7, 9}} {
		if _, err := disclosure.SelectRange(b, r[0], r[1]); !errors.Is(err, disclosure.ErrRange) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestARangeThatCrossesAChainBreakIsRefused(t *testing.T) { // INV-21: a range is one stretch of the Record
	b := chainOf(6, plain)
	b.Events[3].PrevHash = strings.Repeat("f", 64)
	if _, err := disclosure.SelectRange(b, 2, 5); !errors.Is(err, disclosure.ErrBreak) {
		t.Fatalf("%v", err)
	}
	if _, err := disclosure.SelectRange(b, 5, 6); err != nil {
		t.Fatalf("a range after the break was refused: %v", err)
	}
}
