package web_test

// UI-08 console health, the Record's two sections (REQ-UI-003, REQ-AUD-003; INV-12, AGENT-13, AGENT-21; A1903): the page says what the newest stored verification result says, in words, with an age, and never
// says the Record is current, healthy or verified now; with no stored result it says No data and holds no number. All data is SYNTHETIC.

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/read"
)

func verified(chain, anchor string, anchors, findings int64, newest *time.Time) *read.HealthVerification {
	return &read.HealthVerification{VerifiedAt: *ts("2026-12-24T08:00:00Z"), Chain: chain, EventsChecked: 123456, Anchor: anchor, AnchorsRead: anchors, Findings: findings, NewestMatchedAt: newest}
}

func TestTheRecordSectionsShowTheStoredResultWithItsAgeAndNothingMore(t *testing.T) { // health.record_verification, health.anchoring
	r, fh := healthRig(t)
	hl := fullHealth()
	hl.Verification = verified("OK", "OK", 3, 0, ts("2026-12-23T00:00:00Z"))
	fh.set(hl, nil)
	h, body := getHealth(t, signedIn(t, r, "ops-person"))
	v := h.RecordVerification
	if v.Status != "SHOWN" || v.Source != "STORED_RECORDS" || v.Chain == nil || string(*v.Chain) != "OK" || v.EventsChecked == nil || *v.EventsChecked != 123456 || v.VerifiedAt == nil || string(*v.VerifiedAt) != "2026-12-24T08:00:00Z" || v.Age == nil || v.Age.Seconds != 3600 {
		t.Errorf("record verification %+v", v)
	}
	a := h.Anchoring
	if a.Status != "SHOWN" || a.Anchor == nil || string(*a.Anchor) != "OK" || a.AnchorsRead == nil || *a.AnchorsRead != 3 || a.Findings == nil || *a.Findings != 0 || a.NewestMatchedAt == nil || string(*a.NewestMatchedAt) != "2026-12-23T00:00:00Z" {
		t.Errorf("anchoring %+v", a)
	}
	for _, text := range []string{string(v.Text), string(a.Text)} {
		if regexp.MustCompile(`[0-9]{5}`).MatchString(text) || regexp.MustCompile(`(?i)\b(current|healthy|up to date|verified now)\b`).MatchString(text) {
			t.Errorf("the words claim a run of digits or that the Record is current: %q", text)
		}
	}
	if strings.Contains(body, "newest_anchor_seq") {
		t.Errorf("the anchor's sequence left the console: %s", body)
	}
}

func TestABreakAndAFindingAreSaidInWords(t *testing.T) { // AGENT-21: a failure is never softened to a status the page maps
	r, fh := healthRig(t)
	hl := fullHealth()
	hl.Verification = verified("BREAK", "FINDINGS", 2, 1, nil)
	fh.set(hl, nil)
	h, _ := getHealth(t, signedIn(t, r, "ops-person"))
	if !strings.Contains(strings.ToLower(string(h.RecordVerification.Text)), "break") || !strings.Contains(strings.ToLower(string(h.Anchoring.Text)), "not match") {
		t.Errorf("a break and a finding must be said: %q / %q", h.RecordVerification.Text, h.Anchoring.Text)
	}
	if h.Anchoring.NewestMatchedAt != nil {
		t.Errorf("no anchor matched, and the page shows %v", *h.Anchoring.NewestMatchedAt)
	}
}

func TestNoStoredResultIsNoDataAndHoldsNoNumber(t *testing.T) { // A1903
	r, fh := healthRig(t)
	fh.set(fullHealth(), nil)
	h, _ := getHealth(t, signedIn(t, r, "ops-person"))
	v, a := h.RecordVerification, h.Anchoring
	if v.Status != "NO_DATA" || v.Chain != nil || v.EventsChecked != nil || v.VerifiedAt != nil || v.Age != nil || a.Status != "NO_DATA" || a.Anchor != nil || a.AnchorsRead != nil || a.Findings != nil || a.NewestMatchedAt != nil {
		t.Errorf("no stored result must be NO_DATA with nothing in it: %+v / %+v", v, a)
	}
}

func TestAResultTheClockHasNotReachedOrOfAnUnknownWordIsUnavailableNeverShown(t *testing.T) { // the page never shows what it cannot say
	for name, vr := range map[string]*read.HealthVerification{
		"a chain word the console does not know":   verified("CURRENT", "OK", 1, 0, nil),
		"an anchor word the console does not know": verified("OK", "FRESH", 1, 0, nil),
		"a negative count":                         verified("OK", "OK", -1, 0, nil),
		"findings with an OK anchor":               verified("OK", "OK", 2, 1, nil),
		"no anchors read with an OK anchor":        verified("OK", "OK", 0, 0, nil),
	} {
		r, fh := healthRig(t)
		hl := fullHealth()
		hl.Verification = vr
		fh.set(hl, nil)
		res := signedIn(t, r, "ops-person").get("/console/v1/health")
		if res.StatusCode == 200 {
			t.Errorf("%s: the page showed it", name)
		}
	}
}

func TestAResultStampedAfterTheClockHasAgeZero(t *testing.T) { // clock skew: the verifier's clock ran ahead; an age is never negative
	r, fh := healthRig(t)
	hl := fullHealth()
	hl.Verification = verified("OK", "OK", 3, 0, nil)
	hl.Verification.VerifiedAt = *ts("2026-12-24T10:00:00Z") // an hour after the rig's clock
	fh.set(hl, nil)
	h, _ := getHealth(t, signedIn(t, r, "ops-person"))
	if h.RecordVerification.Age == nil || h.RecordVerification.Age.Seconds != 0 {
		t.Errorf("age %+v, want zero seconds", h.RecordVerification.Age)
	}
}

func TestTheAnchoringSectionSaysHowManyWrongAnchorsACorrectionVoidedAsANumberOrNoData(t *testing.T) { // REQ-AUD-005, AGENT-21
	r, fh := healthRig(t)
	hl := fullHealth()
	hl.Verification = verified("OK", "OK", 3, 0, nil)
	hl.Verification.Voided = 2
	fh.set(hl, nil)
	h, _ := getHealth(t, signedIn(t, r, "ops-person"))
	a := h.Anchoring
	if a.Voided == nil || *a.Voided != 2 || !strings.Contains(strings.ToLower(string(a.Text)), "corrected") || a.Findings == nil || *a.Findings != 0 {
		t.Errorf("anchoring %+v / %q: want 2 voided by a correction, said in words, and no finding", a, a.Text)
	}
	hl.Verification.Voided = 0
	fh.set(hl, nil)
	h, _ = getHealth(t, signedIn(t, r, "ops-person"))
	if h.Anchoring.Voided == nil || *h.Anchoring.Voided != 0 || strings.Contains(strings.ToLower(string(h.Anchoring.Text)), "corrected") {
		t.Errorf("a stored zero is a zero and says nothing of a correction: %+v / %q", h.Anchoring, h.Anchoring.Text)
	}
	fh.set(fullHealth(), nil) // no stored result: no data, no number
	h, _ = getHealth(t, signedIn(t, r, "ops-person"))
	if h.Anchoring.Status != "NO_DATA" || h.Anchoring.Voided != nil {
		t.Errorf("no stored result must hold no voided count: %+v", h.Anchoring)
	}
}

func TestAVoidedCountThePageCannotSayIsUnavailableNeverShown(t *testing.T) { // the rules of migration 0239: a voided anchor was read and is no finding; a run that checked none voided none
	for name, vr := range map[string]*read.HealthVerification{
		"a negative count":                    withVoided(verified("OK", "OK", 3, 0, nil), -1),
		"more voided than read":               withVoided(verified("OK", "OK", 3, 0, nil), 4),
		"voided and findings beyond the read": withVoided(verified("BREAK", "FINDINGS", 3, 2, nil), 2),
		"voided on a run that checked none":   withVoided(verified("OK", "NOT_CHECKED", 0, 0, nil), 1),
	} {
		r, fh := healthRig(t)
		hl := fullHealth()
		hl.Verification = vr
		fh.set(hl, nil)
		if res := signedIn(t, r, "ops-person").get("/console/v1/health"); res.StatusCode == 200 {
			t.Errorf("%s: the page showed it", name)
		}
	}
}

func withVoided(v *read.HealthVerification, n int64) *read.HealthVerification {
	v.Voided = n
	return v
}
