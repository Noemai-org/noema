package opslistener_test

// REC-07 (REQ-AUD-007; Founder ruling of 28 Dec 2026; SYNTHETIC): a correction is one person's action. The correcting key is pinned outside the database and there is no second approver: the route reads
// no approver, co-signer or second token, and one person's token is enough. A request that names one is refused whole, and nothing is called.

import (
	"net/http"
	"strings"
	"testing"
)

func TestACorrectionIsOnePersonsActionWithNoSecondApprover(t *testing.T) {
	good := bearer("Bearer " + token)
	for name, body := range map[string]string{
		"a second approver":     `{"second_approver":"usr_other","wrong_key":"k","wrong_version_id":"v","reason":"r"}`,
		"an approver":           `{"approver":"usr_other","wrong_key":"k","wrong_version_id":"v","reason":"r"}`,
		"a co-signer":           `{"cosigner":"usr_other","wrong_key":"k","wrong_version_id":"v","reason":"r"}`,
		"a second token":        `{"second_token":"tok","wrong_key":"k","wrong_version_id":"v","reason":"r"}`,
		"an approval in a list": `{"approvals":["usr_other"],"wrong_key":"k","wrong_version_id":"v","reason":"r"}`,
	} {
		w := newWorld(t)
		f := w.startCorrector(nil)
		code, answer, err := w.doModes(correctionPath, body, good, http.MethodPost, true)
		if err != nil || code != http.StatusBadRequest || !strings.Contains(answer, "bad_request") || len(f.calls) != 0 {
			t.Errorf("%s: %d %q %v, %d calls; want 400 bad_request and none", name, code, answer, err, len(f.calls))
		}
	}
	w := newWorld(t)
	f := w.startCorrector(nil)
	if code, answer, err := w.doModes(correctionPath, correctionBody, good, http.MethodPost, true); err != nil || code != http.StatusOK || len(f.calls) != 1 {
		t.Fatalf("one person's own token must be enough: %d %q %v, %d calls", code, answer, err, len(f.calls))
	}
}
