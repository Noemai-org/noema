package main

// EXE-16, EVD-07 (INV-17, INV-19; REQ-EXE-003, REQ-EXE-011; SYNTHETIC): at E7, through the seams the core composes from the served pack, a case list that says it is whole and names a next page proves no absence.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/casesource"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

func TestTheComposedRevalidationTakesNoAbsenceFromAListThatNamesANextPage(t *testing.T) {
	for next, passes := range map[string]bool{"": true, "p2": false} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				t.Errorf("a %s was sent", r.Method)
			}
			page := map[string]any{"items": []any{}, "complete": true}
			if next != "" {
				page["next_cursor"] = next
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(page)
		}))
		t.Cleanup(srv.Close)
		env := caseEnv(t, map[string]string{casesource.EnvURL: srv.URL, casesource.EnvExecutionTokenFile: caseToken(t), EnvEvidenceSourceCase: packCaseSource(t)})
		s, _, err := completeCaseSeams(env, packOf(t, wpPackBytes(t)), nil, clock.System{}, writePathSeams{})
		if err != nil {
			t.Fatal(err)
		}
		_, step, g := stepOf(tstCreate)
		if got, err := s.Revalidator.Revalidate(endCtx(t), g, step); got.Passed != passes || (err == nil) != passes {
			t.Errorf("next page %q: %+v, %v; want passed %v", next, got, err, passes)
		}
	}
}
