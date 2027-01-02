package sandbox

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"time"
)

// attestReadiness runs the readiness test for a deployment and issues an attestation only when Decurrent's own run passed all four parts (design v3.2 section 10). The request names the deployment and nothing else: no status, no "run by" (a body that carries one is refused),
// so a developer cannot attest themselves. The run is made here, through the real door, by the runner of the Ports.
func (s *server) attestReadiness(w http.ResponseWriter, r *http.Request, sess Session) {
	b, ok := s.body(w, r)
	if !ok {
		return
	}
	var req struct {
		DeploymentID string `json:"deployment_id"`
	}
	if !closed(b, &req) || req.DeploymentID == "" {
		badBody(w)
		return
	}
	dep, ok := s.open(w, r, sess, req.DeploymentID)
	if !ok {
		return
	}
	if s.d.Readiness == nil || s.d.Ports.Runs == nil {
		unavailable(w, "The readiness test is not set up.")
		return
	}
	now := s.d.Clock.Now()
	at, run, err := RunDecurrentReadiness(r.Context(), s.d.Ports.Runs, dep, *s.d.Readiness, now, s.cfg.ReadinessTTL)
	parts := map[string]Status{"read": run.Read, "ask": run.Ask, "act": run.Act, "unknown": run.Unknown}
	switch {
	case errors.Is(err, ErrNotAllPassed):
		var ref [6]byte
		_, _ = rand.Read(ref[:])
		write(w, 409, map[string]any{"error": apiError{Code: "NOT_ALL_PASSED", What: "Read, Ask, Act and unknown-result handling did not all pass.", Known: nothingDone, Next: "Fix the part that did not pass and run the test again.", Reference: "sbx_" + hex.EncodeToString(ref[:])}, "parts": parts})
		return
	case err != nil:
		unavailable(w, "The readiness test could not run.")
		return
	}
	out := map[string]any{"deployment_id": dep.ID, "config_hash": dep.ConfigHash, "rehearsal": false, "parts": parts, "issued_at": at.IssuedAt.UTC().Format(time.RFC3339), "expires_at": at.ExpiresAt.UTC().Format(time.RFC3339), "sufficient_to_act_alone": at.SufficientToActAlone(), "signed": false}
	if s.d.Attestations.ready() {
		signed, serr := s.storeAttestation(r.Context(), dep, at, run)
		if serr != nil {
			unavailable(w, "The attestation could not be stored and signed, so none was issued.")
			return
		}
		out["signed"], out["attestation_id"], out["kid"] = true, signed.Body.ID, signed.KID
	}
	write(w, 200, out)
}
