// Package server is mock_destination's HTTP surface. The runtime listener is read-only: a read of a transfer in the read_state shape of
// contracts/schemas/action-connector.v1.json and the event feed, behind one read credential (REQ-ENV-012). The bench listener holds the
// control that FaultPlan v3 will drive (events, the SYNTHETIC clock) and the truth view, behind a bench credential the runtime never
// has (REQ-ENV-011, INV-22). Every response carries X-Mock-Destination-Synthetic: true.
package server

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"

	"github.com/Noemai-org/noema/synthetic/mock_destination/internal/store"
)

var tenantRe = regexp.MustCompile(`^ten_[0-9A-Za-z]{2,32}$`)

const (
	schemaVersion = "1.0"
	label         = "X-Mock-Destination-Synthetic"
	maxBody       = 16 * 1024
)

func reply(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set(label, "true")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}

func fail(w http.ResponseWriter, code int, msg string) {
	reply(w, code, map[string]string{"error": msg})
}

func authorized(r *http.Request, want []byte) bool {
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return ok && tok != "" && subtle.ConstantTimeCompare([]byte(tok), want) == 1
}

type runtime struct {
	st     *store.Store
	read   []byte
	tenant string
}

// ValidTenant reports whether id has the contract's tenant form.
func ValidTenant(id string) bool { return tenantRe.MatchString(id) }

// New returns the runtime handler. The rail has no write route at all.
func New(st *store.Store, readCredential, tenantID string) http.Handler {
	if !tenantRe.MatchString(tenantID) {
		panic("mock_destination: a tenant id of the contract's form must be set")
	}
	if readCredential == "" {
		panic("mock_destination: the read credential must be set")
	}
	return &runtime{st: st, read: []byte(readCredential), tenant: tenantID}
}

func (h *runtime) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// An answer that leaves the request body unread can reset the connection before the client reads it (seen on Windows).
	defer func() { _, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 64<<10)) }()
	p := r.URL.Path
	switch {
	case r.Method == http.MethodGet && p == "/healthz":
		reply(w, 200, map[string]string{"status": "ok"})
	case r.Method == http.MethodGet && strings.HasPrefix(p, "/v1/records/"):
		if !authorized(r, h.read) {
			fail(w, 401, "credential")
			return
		}
		_, id, ok := strings.Cut(strings.TrimPrefix(p, "/v1/records/"), ":")
		if !ok || id == "" {
			fail(w, 400, "subject_ref is <vertical>.<kind>:<id>")
			return
		}
		switch t := r.URL.Query().Get("tenant_id"); { // read_state names its tenant; this service serves one (A930, REQ-SEC-004)
		case !tenantRe.MatchString(t):
			fail(w, 400, "tenant_id is required")
			return
		case t != h.tenant:
			fail(w, 403, "tenant")
			return
		}
		s, found, err := h.st.ReadState(r.Context(), id)
		if err != nil {
			fail(w, 500, "store")
			return
		}
		if !found {
			fail(w, 404, "no such subject")
			return
		}
		reply(w, 200, map[string]any{"schema_version": schemaVersion, "operation": "read_state", "kind": "response",
			"state": s.Facts, "version_token": s.VersionToken, "corrections": []any{}, "as_of": s.AsOf})
	case r.Method == http.MethodGet && strings.HasPrefix(p, "/v1/events/"):
		if !authorized(r, h.read) {
			fail(w, 401, "credential")
			return
		}
		switch t := r.URL.Query().Get("tenant_id"); { // the feed names its tenant too; another tenant's looks missing (A1043, REQ-SEC-004)
		case !tenantRe.MatchString(t):
			fail(w, 400, "tenant_id is required")
			return
		case t != h.tenant:
			fail(w, 404, "no such subject")
			return
		}
		evs, err := h.st.Events(r.Context(), strings.TrimPrefix(p, "/v1/events/"))
		if err != nil {
			fail(w, 500, "store")
			return
		}
		reply(w, 200, map[string]any{"events": evs})
	default:
		fail(w, 404, "no such route")
	}
}

type eventIn struct {
	Ref             *string `json:"ref"`
	EventID         *string `json:"event_id"`
	Kind            *string `json:"kind"`
	Status          *string `json:"status"`
	EffectiveAt     *string `json:"effective_at"`
	VisibleAt       *string `json:"visible_at"`
	SettlementState *string `json:"settlement_state"`
}

type clockIn struct {
	AdvanceSeconds *int64 `json:"advance_seconds"`
}

func strict(r *http.Request, into any) bool {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	return dec.Decode(into) == nil && !dec.More()
}

// NewBench is the bench listener: the control and the truth view, on bench_net only, with the bench credential.
func NewBench(st *store.Store, benchCredential string) http.Handler {
	if benchCredential == "" {
		panic("mock_destination: the bench credential must be set")
	}
	want := []byte(benchCredential)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		known := (r.Method == http.MethodGet && r.URL.Path == "/truth/v1/state") ||
			(r.Method == http.MethodPost && (r.URL.Path == "/control/v1/events" || r.URL.Path == "/control/v1/clock" || r.URL.Path == "/control/v1/load"))
		if !known {
			fail(w, 404, "no such route")
			return
		}
		if !authorized(r, want) {
			fail(w, 401, "credential")
			return
		}
		switch r.URL.Path {
		case "/truth/v1/state":
			t, err := st.Truth(r.Context())
			if err != nil {
				fail(w, 500, "store")
				return
			}
			reply(w, 200, t)
		case "/control/v1/load":
			postLoad(w, r, st)
		case "/control/v1/events":
			var in eventIn
			if !strict(r, &in) || in.Ref == nil || in.EventID == nil || in.Kind == nil || in.Status == nil || in.EffectiveAt == nil || in.VisibleAt == nil {
				fail(w, 400, "not an event request")
				return
			}
			if err := st.AddEvent(r.Context(), store.EventIn{Ref: *in.Ref, EventID: *in.EventID, Kind: *in.Kind, Status: *in.Status, EffectiveAt: *in.EffectiveAt, VisibleAt: *in.VisibleAt, SettlementState: deref(in.SettlementState)}); err != nil {
				fail(w, 400, err.Error())
				return
			}
			reply(w, 200, map[string]string{"result": "ADDED"})
		case "/control/v1/clock":
			var in clockIn
			if !strict(r, &in) || in.AdvanceSeconds == nil || *in.AdvanceSeconds < 0 {
				fail(w, 400, "not a clock request")
				return
			}
			now, err := st.Advance(r.Context(), *in.AdvanceSeconds)
			if err != nil {
				fail(w, 500, "store")
				return
			}
			reply(w, 200, map[string]string{"now": now})
		}
	})
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
