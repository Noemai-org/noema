package main

import (
	"errors"
	"strings"
	"testing"
)

// REC-07, SEC-16, INV-11 (the Founder's ruling 5 of 1 Jan 2027): the first anchor is published before verify only when a listing of the store shows zero anchors.
// `store-count` is that listing: it reads with the verifier's identity, prints one count, and never says "zero" for a store it could not read. SYNTHETIC doubles.

func TestStoreCountOfAnEmptyStoreIsZeroAndExitsZero(t *testing.T) {
	h := newHarness()
	code, stdout, stderr := h.exec(t, h.env(), "store-count")
	if code != 0 || !strings.Contains(stdout, `"msg":"RECORD_ANCHOR_STORE_LISTING"`) || !strings.Contains(stdout, `"anchors":0`) || !strings.Contains(stdout, `"tenants":2`) {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if len(h.writerFor) != 0 || len(h.readerFor) != 1 || h.readerFor[0].KeyID != "V"+keyMarker {
		t.Fatalf("the listing used the writer %d times and the reader %+v: it reads with the verifier identity only", len(h.writerFor), h.readerFor)
	}
}

func TestStoreCountOfAPopulatedStoreIsTheNumberOfAnchorsAndNeverZero(t *testing.T) {
	h := newHarness()
	if code, _, stderr := h.exec(t, h.env(), "publish-once"); code != 0 {
		t.Fatalf("publish-once exit %d, stderr %q", code, stderr)
	}
	code, stdout, stderr := h.exec(t, h.env(), "store-count")
	if code != 0 || !strings.Contains(stdout, `"anchors":2`) || strings.Contains(stdout, `"anchors":0`) {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestStoreCountOfAStoreThatCannotBeReadIsUnknownAndPrintsNoCount(t *testing.T) {
	h := newHarness()
	h.readerSt.listErr = errors.New(storeErrText)
	code, stdout, stderr := h.exec(t, h.env(), "store-count")
	if code != exitNotKnown || strings.Contains(stdout, `"anchors"`) {
		t.Fatalf("exit %d, stdout %q, stderr %q: a store that cannot be read must never read as empty", code, stdout, stderr)
	}
}

func TestStoreCountWithNoTenantsIsUnknownNotEmpty(t *testing.T) {
	h := newHarness()
	h.db.heads = nil
	code, stdout, _ := h.exec(t, h.env(), "store-count")
	if code != exitNotKnown || strings.Contains(stdout, `"anchors"`) {
		t.Fatalf("exit %d, stdout %q: no tenant listed is not an empty store", code, stdout)
	}
}

func TestStoreCountRefusesAMissingSettingAndReadsNothing(t *testing.T) {
	h := newHarness()
	code, stdout, _ := h.exec(t, h.env(envVerifierFile, ""), "store-count")
	if code != exitNotKnown || strings.Contains(stdout, `"anchors"`) || len(h.readerFor) != 0 {
		t.Fatalf("exit %d, stdout %q, reader built %d times", code, stdout, len(h.readerFor))
	}
}
