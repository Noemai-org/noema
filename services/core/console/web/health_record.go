package web

// UI-08 console health, the Record's two sections (REQ-UI-003, REQ-AUD-003, REQ-AUD-005; INV-12, AGENT-13, AGENT-21; A1903; metrics health.record_verification and health.anchoring): the newest stored
// verification result of the tenant, said in words with its age. The result says what the verifier saw at a time. This file never says the Record is current, healthy or verified now: whether a result is
// recent enough is a platform setting with no default, and the console decides nothing from it. A result the page cannot say (an unknown word, a count that contradicts its outcome) makes the whole
// screen unavailable and is never dropped or softened (the rule of the other sections). No stored result is NO_DATA with nothing in it, never a zero result.

import (
	"time"

	"github.com/Noemai-org/noema/services/core/console/read"
)

const (
	verifyNone       = "No verification result is stored for this tenant yet."
	verifyChainOK    = "The chain was checked and no break was found."
	verifyChainBreak = "The chain was checked and a break was found."
	verifyChainError = "The check of the chain could not finish."
	anchorNone       = "No anchor check is stored for this tenant yet."
	anchorOK         = "Every stored anchor matches the chain."
	anchorNoAnchors  = "No anchor was stored, so none could be checked."
	anchorFindings   = "At least one stored anchor does not match the chain."
	anchorNotChecked = "That run did not check the anchors."
	anchorError      = "The check of the anchors could not finish."
	anchorCorrected  = " A wrong anchor was found earlier and corrected."
	anchorsCorrected = " Wrong anchors were found earlier and corrected."
)

// recordSections is the two sections for one stored result; false when the result cannot be said.
func recordSections(v *read.HealthVerification, asOf time.Time) (verification, anchoring map[string]any, ok bool) {
	if v == nil {
		return map[string]any{"metric_id": "health.record_verification", "title": healthTitleVerify, "definition": defVerification, "status": "NO_DATA", "source": sourceStored, "text": verifyNone,
				"verified_at": nil, "age": nil, "chain": nil, "events_checked": nil},
			map[string]any{"metric_id": "health.anchoring", "title": healthTitleAnchoring, "definition": defAnchoring, "status": "NO_DATA", "source": sourceStored, "text": anchorNone,
				"anchor": nil, "anchors_read": nil, "findings": nil, "voided": nil, "newest_matched_at": nil}, true
	}
	var chainText, anchorText string
	switch v.Chain {
	case "OK":
		chainText = verifyChainOK
	case "BREAK":
		chainText = verifyChainBreak
	case "ERROR":
		chainText = verifyChainError
	default:
		return nil, nil, false
	}
	// the stored result's own rules (migration 0199): an outcome says what the counts must be
	switch v.Anchor {
	case "OK":
		anchorText, ok = anchorOK, v.AnchorsRead >= 1 && v.Findings == 0
	case "FINDINGS":
		anchorText, ok = anchorFindings, v.AnchorsRead >= 1 && v.Findings >= 1
	case "NO_ANCHORS":
		anchorText, ok = anchorNoAnchors, v.AnchorsRead == 0 && v.Findings == 0 && v.NewestMatchedAt == nil
	case "NOT_CHECKED":
		anchorText, ok = anchorNotChecked, v.AnchorsRead == 0 && v.Findings == 0 && v.NewestMatchedAt == nil
	case "ERROR":
		anchorText, ok = anchorError, v.AnchorsRead == 0 && v.Findings == 0 && v.NewestMatchedAt == nil
	}
	// a voided anchor was read and is no finding (migration 0239); a run that checked none voided none
	ok = ok && v.Voided >= 0 && v.Voided+v.Findings <= v.AnchorsRead
	if !ok || v.EventsChecked < 0 || v.VerifiedAt.IsZero() {
		return nil, nil, false
	}
	switch {
	case v.Voided == 1:
		anchorText += anchorCorrected
	case v.Voided > 1:
		anchorText += anchorsCorrected
	}
	age := max(asOf.Sub(v.VerifiedAt), 0) // a verifier whose clock ran ahead gives age zero, never a negative age
	matched := any(nil)
	if v.NewestMatchedAt != nil {
		matched = string(stamp(*v.NewestMatchedAt))
	}
	return map[string]any{"metric_id": "health.record_verification", "title": healthTitleVerify, "definition": defVerification, "status": "SHOWN", "source": sourceStored, "text": chainText,
			"verified_at": string(stamp(v.VerifiedAt)), "age": map[string]any{"seconds": int64(age / time.Second), "text": ageText(age)}, "chain": v.Chain, "events_checked": v.EventsChecked},
		map[string]any{"metric_id": "health.anchoring", "title": healthTitleAnchoring, "definition": defAnchoring, "status": "SHOWN", "source": sourceStored, "text": anchorText,
			"anchor": v.Anchor, "anchors_read": v.AnchorsRead, "findings": v.Findings, "voided": v.Voided, "newest_matched_at": matched}, true
}
