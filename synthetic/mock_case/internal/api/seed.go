package api

import (
	"errors"
	"net/http"
	"regexp"

	"github.com/Noemai-org/noema/synthetic/mock_case/internal/store"
)

const maxSeed = 50

var queueCodeRE = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)

// seedCases puts the cases a benchmark scenario starts with into the case system (A1001). Bench listener only.
// A seeded queue is the fixture's own code and need not be one a caller may route to. SYNTHETIC.
func (s *Server) seedCases(w http.ResponseWriter, r *http.Request) {
	var b struct {
		TenantID string           `json:"tenant_id"`
		Cases    []store.SeedCase `json:"cases"`
	}
	if e := decodeBody(w, r, &b); e != nil {
		writeErr(w, "", e)
		return
	}
	if e := check(idRE, "tenant_id", b.TenantID); e != nil {
		writeErr(w, "", e)
		return
	}
	if len(b.Cases) == 0 || len(b.Cases) > maxSeed {
		writeErr(w, "", badRequest("cases", "from 1 to 50 cases"))
		return
	}
	for _, c := range b.Cases {
		for _, f := range []struct {
			re           *regexp.Regexp
			field, value string
		}{{idRE, "reference", c.Reference}, {idRE, "principal_id", c.PrincipalID}, {idRE, "transaction_ref", c.TransactionRef}, {queueCodeRE, "owner_queue", c.OwnerQueue}} {
			if e := check(f.re, f.field, f.value); e != nil {
				writeErr(w, "", e)
				return
			}
		}
		if c.Status != "OPEN" && c.Status != "ROUTED" {
			writeErr(w, "", badRequest("status", "OPEN or ROUTED: this case system holds no other"))
			return
		}
	}
	now, _ := s.now()
	_, _, seed := s.engine.Identity()
	ctx, cancel := withDeadline(r.Context())
	defer cancel()
	made, err := s.st.SeedCases(ctx, b.TenantID, s.cfg.DefaultPriority, seed, now, b.Cases)
	if errors.Is(err, store.ErrSeedConflict) {
		writeErr(w, "", newErr(409, "SEED_CONFLICT", err.Error(), false))
		return
	}
	if !s.benchDB(w, err) {
		return
	}
	writeJSON(w, 200, map[string]any{"clock_source": clockSource, "case_ids": made})
}
