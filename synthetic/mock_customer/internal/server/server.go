// Package server is mock_customer's HTTP surface: the four operations of the Action Connector contract
// (contracts/schemas/action-connector.v1.json; REQ-CAP-007) over the store, with a read credential and a write credential
// that open different routes (REQ-ENV-009). Every response carries X-Mock-Customer-Synthetic: true. A second handler, Truth, is the benchmark's view and is served on its own listener.
package server

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"regexp"
	"strings"

	"github.com/Noemai-org/noema/synthetic/mock_customer/internal/store"
)

const (
	schemaVersion = "1.0"
	label         = "X-Mock-Customer-Synthetic"
	maxBody       = 16 * 1024
)

var (
	versionRe = regexp.MustCompile(`^1\.[0-9]+$`)
	keyRe     = regexp.MustCompile(`^idk_v1_[0-9a-f]{64}$`)
	packIDRe  = regexp.MustCompile(`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`)
	nameRe    = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
)

type handler struct {
	st    *store.Store
	read  []byte
	write []byte
}

// New returns the handler. The credentials are the bearer secrets of the read routes and of apply; they must differ.
func New(st *store.Store, readCredential, writeCredential string) http.Handler {
	if readCredential == "" || writeCredential == "" || readCredential == writeCredential {
		panic("mock_customer: the read and write credentials must be set and different")
	}
	return &handler{st: st, read: []byte(readCredential), write: []byte(writeCredential)}
}

func reply(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set(label, "true")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}

func fail(w http.ResponseWriter, code int, msg string) {
	reply(w, code, map[string]string{"error": msg})
}

// authorize returns 0 when the request carries the wanted credential, else the status to answer: 401 for none or an unknown one,
// 403 for the other route's credential.
func (h *handler) authorize(r *http.Request, want, other []byte) int {
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || tok == "" {
		return http.StatusUnauthorized
	}
	if subtle.ConstantTimeCompare([]byte(tok), want) == 1 {
		return 0
	}
	if subtle.ConstantTimeCompare([]byte(tok), other) == 1 {
		return http.StatusForbidden
	}
	return http.StatusUnauthorized
}

func envelope(op, direction string, extra map[string]any) map[string]any {
	m := map[string]any{"schema_version": schemaVersion, "operation": op, "direction": direction}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	switch {
	case r.Method == http.MethodGet && p == "/healthz":
		reply(w, 200, map[string]string{"status": "ok"})
	case r.Method == http.MethodGet && strings.HasPrefix(p, "/v1/records/"):
		if c := h.authorize(r, h.read, h.write); c != 0 {
			fail(w, c, "credential")
			return
		}
		h.readState(w, r, strings.TrimPrefix(p, "/v1/records/"))
	case r.Method == http.MethodGet && strings.HasPrefix(p, "/v1/effects/"):
		if c := h.authorize(r, h.read, h.write); c != 0 {
			fail(w, c, "credential")
			return
		}
		h.findEffect(w, r, strings.TrimPrefix(p, "/v1/effects/"))
	case r.Method == http.MethodGet && p == "/v1/describe":
		if c := h.authorize(r, h.read, h.write); c != 0 {
			fail(w, c, "credential")
			return
		}
		reply(w, 200, describe())
	case r.Method == http.MethodPost && p == "/v1/apply":
		if c := h.authorize(r, h.write, h.read); c != 0 {
			fail(w, c, "credential")
			return
		}
		h.apply(w, r)
	default:
		fail(w, 404, "no such route")
	}
}

func effectJSON(e *store.Effect) map[string]any {
	return map[string]any{"effect_ref": e.EffectRef, "command": e.Command, "idempotency_key": e.IdempotencyKey}
}

func (h *handler) readState(w http.ResponseWriter, r *http.Request, subjectRef string) {
	_, id, ok := strings.Cut(subjectRef, ":")
	if !ok || id == "" {
		fail(w, 400, "subject_ref is <vertical>.<kind>:<id>")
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
	corr := make([]map[string]any, 0, len(s.AppliedCorrections))
	for _, c := range s.AppliedCorrections {
		corr = append(corr, map[string]any{"idempotency_key": c.IdempotencyKey, "effect_ref": c.EffectRef})
	}
	reply(w, 200, envelope("read_state", "RESPONSE", map[string]any{"facts": s.Facts, "version_token": s.VersionToken, "applied_corrections": corr, "as_of": s.AsOf}))
}

func (h *handler) findEffect(w http.ResponseWriter, r *http.Request, key string) {
	if !keyRe.MatchString(key) {
		fail(w, 400, "the key has the idempotency form")
		return
	}
	f, err := h.st.FindEffect(r.Context(), key)
	if err != nil {
		fail(w, 500, "store")
		return
	}
	extra := map[string]any{"result": f.Result}
	if f.Effect != nil {
		extra["effect"] = effectJSON(f.Effect)
	}
	if f.Result == "ABSENT_AUTHORITATIVE" {
		extra["as_of"] = f.AsOf
	}
	reply(w, 200, envelope("find_effect", "RESPONSE", extra))
}

// applyIn is the apply request with every member a pointer, so an absent member is told from an empty one.
type applyIn struct {
	SchemaVersion   *string        `json:"schema_version"`
	Operation       *string        `json:"operation"`
	Direction       *string        `json:"direction"`
	Command         *string        `json:"command"`
	Params          map[string]any `json:"params"`
	IdempotencyKey  *string        `json:"idempotency_key"`
	ExpectedVersion *string        `json:"expected_version"`
	SlotKey         *string        `json:"slot_key"`
}

func decodeApply(body []byte) (store.ApplyRequest, bool) {
	var in applyIn
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || dec.More() {
		return store.ApplyRequest{}, false
	}
	if in.SchemaVersion == nil || !versionRe.MatchString(*in.SchemaVersion) || in.Operation == nil || *in.Operation != "apply" || in.Direction == nil || *in.Direction != "REQUEST" {
		return store.ApplyRequest{}, false
	}
	if in.Command == nil || !packIDRe.MatchString(*in.Command) || in.Params == nil || in.IdempotencyKey == nil || !keyRe.MatchString(*in.IdempotencyKey) {
		return store.ApplyRequest{}, false
	}
	if in.ExpectedVersion == nil || *in.ExpectedVersion == "" || len(*in.ExpectedVersion) > 128 || in.SlotKey == nil || *in.SlotKey == "" || len(*in.SlotKey) > 200 {
		return store.ApplyRequest{}, false
	}
	for name, v := range in.Params {
		if !nameRe.MatchString(name) {
			return store.ApplyRequest{}, false
		}
		switch x := v.(type) {
		case string, bool:
		case float64:
			if x != math.Trunc(x) {
				return store.ApplyRequest{}, false
			}
		default:
			return store.ApplyRequest{}, false
		}
	}
	return store.ApplyRequest{Command: *in.Command, Params: in.Params, IdempotencyKey: *in.IdempotencyKey, ExpectedVersion: *in.ExpectedVersion, SlotKey: *in.SlotKey}, true
}

func (h *handler) apply(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		fail(w, 400, "unreadable or too large")
		return
	}
	req, ok := decodeApply(body)
	if !ok {
		fail(w, 400, "not an apply request of action-connector.v1")
		return
	}
	res, err := h.st.Apply(r.Context(), req)
	if err != nil {
		fail(w, 500, "store")
		return
	}
	extra := map[string]any{"result": res.Result}
	switch res.Result {
	case "APPLIED":
		extra["effect"] = effectJSON(res.Effect)
	case "DUPLICATE":
		extra["existing"] = effectJSON(res.Existing)
	case "REFUSED":
		extra["code"] = res.Code
	}
	reply(w, 200, envelope("apply", "RESPONSE", extra))
}

// describe is the target's own declaration, SYNTHETIC. The horizon and window are this target's, not Noema's (AGENT-16): the
// qualification reads them and checks that the window exceeds the retry horizon.
func describe() map[string]any {
	return envelope("describe", "RESPONSE", map[string]any{
		"commands":                  store.CommandIDs(),
		"atomic":                    true,
		"deduplication":             map[string]any{"scope": "idempotency key, across all records", "window_seconds": 172800},
		"in_flight_horizon_seconds": 1,
		"status_read":               map[string]any{"consistency": "READ_YOUR_WRITES"},
		"uniqueness_rule":           "one effect per slot key, a unique constraint of the database; a second key for the same slot is refused REMEDY_SLOT_TAKEN",
		"other_writers":             []any{},
		"finality":                  []map[string]any{{"state": "APPLIED", "final": true}, {"state": "REVERSED", "final": true}},
		"time_semantics":            "SYNTHETIC clock kept in the database; every timestamp is UTC and advances one second per reading",
	})
}

// NewTruth is the benchmark's view of the service: every record and effect. It is served on its own listener on bench_net only,
// with its own credential, and the runtime's credentials never open it (INV-22).
func NewTruth(st *store.Store, benchCredential string) http.Handler {
	if benchCredential == "" {
		panic("mock_customer: the bench credential must be set")
	}
	want := []byte(benchCredential)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/truth/v1/state" || r.Method != http.MethodGet {
			fail(w, 404, "no such route")
			return
		}
		tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(tok), want) != 1 {
			fail(w, 401, "credential")
			return
		}
		t, err := st.Truth(r.Context())
		if err != nil {
			fail(w, 500, "store")
			return
		}
		reply(w, 200, t)
	})
}
