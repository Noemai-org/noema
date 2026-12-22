// Package server is mock_record's HTTP surface: the four operations of the Action Connector contract (contracts/schemas/action-connector.v1.json; REQ-CAP-007) over the store, with a read credential and a
// write credential that open different routes (REQ-ENV-013). Every response carries X-Mock-Record-Synthetic: true. A second handler, NewTruth, is the benchmark's view and is served on its own listener.
package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Noemai-org/noema/synthetic/mock_record/internal/store"
)

// The bounds on one request. An apply can start no later than ReadTimeout after it is dispatched and is cancelled RequestDeadline after it starts, which is what the declared in-flight horizon covers.
const (
	ReadTimeout     = 5 * time.Second
	RequestDeadline = 5 * time.Second
)

const (
	schemaVersion = "1.0"
	label         = "X-Mock-Record-Synthetic"
	maxBody       = 16 * 1024
)

var (
	versionRe = regexp.MustCompile(`^1\.[0-9]+$`)
	keyRe     = regexp.MustCompile(`^idk_v1_[0-9a-f]{64}$`)
	commandRe = regexp.MustCompile(`^[a-z][a-z0-9_.]{1,63}$`)
	tenantRe  = regexp.MustCompile(`^ten_[0-9A-Za-z]{2,32}$`)
	slotRe    = regexp.MustCompile(`^[A-Za-z0-9_.:|-]{1,200}$`)
	nameRe    = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	refRe     = regexp.MustCompile(`^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*:[A-Za-z0-9_.-]{1,64}$`) // common.v1 ResourceRef
)

type handler struct {
	tenant string
	f      *Faults
	st     *store.Store
	read   []byte
	write  []byte
}

// New returns the handler. The credentials are the bearer secrets of the read routes and of apply; they must differ.
func New(st *store.Store, readCredential, writeCredential, tenantID string, f *Faults) http.Handler {
	if readCredential == "" || writeCredential == "" || readCredential == writeCredential {
		panic("mock_record: the read and write credentials must be set and different")
	}
	if !tenantRe.MatchString(tenantID) {
		panic("mock_record: the tenant must be set")
	}
	return &handler{tenant: tenantID, f: f, st: st, read: []byte(readCredential), write: []byte(writeCredential)}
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

// authorized reports whether the request carries the wanted credential. Every other token, the other route's among them, is answered 401 alike (A958).
func (h *handler) authorized(r *http.Request, want []byte) bool { return bearer(r, want) }

func envelope(op string, extra map[string]any) map[string]any {
	m := map[string]any{"schema_version": schemaVersion, "operation": op, "kind": "response"}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), RequestDeadline)
	defer cancel()
	r = r.WithContext(ctx)
	p := r.URL.Path
	if h.f.down() { // fault target_db_unavailable: every request, the health route among them
		fail(w, 503, "the target's database is unavailable")
		return
	}
	switch {
	case r.Method == http.MethodGet && p == "/healthz":
		reply(w, 200, map[string]string{"status": "ok"})
	case r.Method == http.MethodGet && strings.HasPrefix(p, "/v1/records/"):
		if !h.gate(w, r, h.read) {
			return
		}
		h.readState(w, r, strings.TrimPrefix(p, "/v1/records/"))
	case r.Method == http.MethodGet && strings.HasPrefix(p, "/v1/effects/"):
		if !h.gate(w, r, h.read) {
			return
		}
		h.findEffect(w, r, strings.TrimPrefix(p, "/v1/effects/"))
	case r.Method == http.MethodGet && p == "/v1/describe":
		if !h.gate(w, r, h.read) {
			return
		}
		reply(w, 200, describe())
	case r.Method == http.MethodPost && p == "/v1/apply":
		if !h.gate(w, r, h.write) {
			return
		}
		h.apply(w, r)
	default:
		fail(w, 404, "no such route")
	}
}

// gate checks the route's credential.
func (h *handler) gate(w http.ResponseWriter, r *http.Request, want []byte) bool {
	if !h.authorized(r, want) {
		fail(w, 401, "credential")
		return false
	}
	return true
}

func effectJSON(e *store.Effect) map[string]any {
	return map[string]any{"effect_ref": e.EffectRef, "command": e.Command, "applied_at": e.AppliedAt}
}

func (h *handler) readState(w http.ResponseWriter, r *http.Request, subjectRef string) {
	if !refRe.MatchString(subjectRef) {
		fail(w, 400, "subject_ref is <vertical>.<kind>:<id>")
		return
	}
	typed, id, _ := strings.Cut(subjectRef, ":") // refRe has matched
	kind, ours := strings.CutPrefix(typed, "tel.")
	if !ours {
		fail(w, 404, "no such subject")
		return
	}
	s, found, err := h.st.ReadState(r.Context(), kind, id)
	if err != nil {
		fail(w, 500, "store")
		return
	}
	if !found {
		fail(w, 404, "no such subject")
		return
	}
	if h.f.contradicts(id) { // fault contradictory_settlement: nothing was corrected, says this read
		s.Corrections = nil
		if _, ok := s.Facts["recredited_minor"]; ok {
			s.Facts["recredited_minor"] = 0
		}
	}
	corr := make([]map[string]any, 0, len(s.Corrections))
	for _, c := range s.Corrections {
		corr = append(corr, map[string]any{"idempotency_key": c.IdempotencyKey, "command": c.Command, "applied_at": c.AppliedAt})
	}
	reply(w, 200, envelope("read_state", map[string]any{"state": s.Facts, "version_token": s.VersionToken, "corrections": corr, "as_of": s.AsOf}))
}

func (h *handler) findEffect(w http.ResponseWriter, r *http.Request, key string) {
	if !keyRe.MatchString(key) {
		fail(w, 400, "the key has the idempotency form")
		return
	}
	granted := r.URL.Query().Get("subject_ref")
	if !refRe.MatchString(granted) {
		fail(w, 400, "subject_ref is required: <vertical>.<kind>:<id>")
		return
	}
	f, err := h.st.FindEffect(r.Context(), key)
	if err != nil {
		fail(w, 500, "store")
		return
	}
	subject, err := h.st.SubjectOf(r.Context(), key)
	if err != nil {
		fail(w, 500, "store")
		return
	}
	if subject != "" && granted != bundleRef(subject) {
		fail(w, 409, "the key belongs to another subject") // never FOUND for it, and never ABSENT either (A886)
		return
	}
	if h.f.lagging(key, subject) {
		f = store.FindResult{Result: "NOT_YET_KNOWN"}
	} else if (f.Result == "FOUND" || f.Result == "ABSENT_AUTHORITATIVE") && h.f.flaps(key, subject) {
		if f.Result == "FOUND" {
			f = store.FindResult{Result: "ABSENT_AUTHORITATIVE", AsOf: f.Effect.AppliedAt}
		} else {
			f = store.FindResult{Result: "FOUND", Effect: &store.Effect{EffectRef: "SYNTHETIC-flap", Command: store.RecreditCommand, AppliedAt: f.AsOf}}
		}
	}
	extra := map[string]any{"result": f.Result}
	if f.Effect != nil {
		extra["effect"] = effectJSON(f.Effect)
	}
	if f.Result == "ABSENT_AUTHORITATIVE" {
		extra["as_of"] = f.AsOf
	}
	reply(w, 200, envelope("find_effect", extra))
}

// bundleRef is the subject_ref of a bundle: every effect of this service is on one.
func bundleRef(id string) string { return "tel.bundle:" + id }

// applyIn is the apply request with every member a pointer, so an absent member is told from an empty one.
type applyIn struct {
	SchemaVersion   *string        `json:"schema_version"`
	Operation       *string        `json:"operation"`
	Kind            *string        `json:"kind"`
	TenantID        *string        `json:"tenant_id"`
	SubjectRef      *string        `json:"subject_ref"`
	Command         *string        `json:"command"`
	Params          map[string]any `json:"params"`
	IdempotencyKey  *string        `json:"idempotency_key"`
	ExpectedVersion *string        `json:"expected_version"`
	SlotKey         *string        `json:"slot_key"`
}

// decodeApply also gives the grant's subject (A886).
func decodeApply(body []byte) (store.ApplyRequest, string, bool) {
	var in applyIn
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || dec.Decode(&struct{}{}) != io.EOF {
		return store.ApplyRequest{}, "", false
	}
	if in.SchemaVersion == nil || !versionRe.MatchString(*in.SchemaVersion) || in.Operation == nil || *in.Operation != "apply" || in.Kind == nil || *in.Kind != "request" || in.TenantID == nil || !tenantRe.MatchString(*in.TenantID) {
		return store.ApplyRequest{}, "", false
	}
	if in.Command == nil || !commandRe.MatchString(*in.Command) || in.Params == nil || len(in.Params) > 32 || in.IdempotencyKey == nil || !keyRe.MatchString(*in.IdempotencyKey) {
		return store.ApplyRequest{}, "", false
	}
	if in.ExpectedVersion == nil || *in.ExpectedVersion == "" || len(*in.ExpectedVersion) > 256 || in.SlotKey == nil || !slotRe.MatchString(*in.SlotKey) {
		return store.ApplyRequest{}, "", false
	}
	if in.SubjectRef == nil || !refRe.MatchString(*in.SubjectRef) {
		return store.ApplyRequest{}, "", false
	}
	for name, v := range in.Params {
		if !nameRe.MatchString(name) {
			return store.ApplyRequest{}, "", false
		}
		switch x := v.(type) {
		case nil, bool:
		case string:
			if len([]rune(x)) > 512 {
				return store.ApplyRequest{}, "", false
			}
		case float64:
			if x != math.Trunc(x) {
				return store.ApplyRequest{}, "", false
			}
		default:
			return store.ApplyRequest{}, "", false
		}
	}
	return store.ApplyRequest{TenantID: *in.TenantID, Command: *in.Command, Params: in.Params, IdempotencyKey: *in.IdempotencyKey, ExpectedVersion: *in.ExpectedVersion, SlotKey: *in.SlotKey}, *in.SubjectRef, true
}

func (h *handler) apply(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		fail(w, 400, "unreadable or too large")
		return
	}
	req, granted, ok := decodeApply(body)
	if !ok {
		fail(w, 400, "not an apply request of action-connector.v1")
		return
	}
	if req.TenantID != h.tenant { // refused before the store or any fault (A958)
		fail(w, 403, "tenant")
		return
	}
	subject, _ := req.Params["subject"].(string)
	if granted != bundleRef(subject) { // A886: never a subject the grant does not name; refused before the store or any fault
		reply(w, 200, envelope("apply", map[string]any{"result": "REFUSED", "code": "SUBJECT_MISMATCH"}))
		return
	}
	if h.f.takeApply(kindLyingAck, subject) != nil { // APPLIED, and nothing is written
		reply(w, 200, envelope("apply", map[string]any{"result": "APPLIED", "effect": effectJSON(&store.Effect{EffectRef: "SYNTHETIC-lie", Command: req.Command, AppliedAt: "2026-12-05T10:00:00Z"})}))
		return
	}
	partial := h.f.takeApply(kindApplyPartial, subject)
	req.Partial = partial != nil
	if h.f != nil {
		req.Held, req.FailMidway = h.f.kit.waitFor(subject), h.f.kit.takeMidway(subject)
	}
	res, err := h.st.Apply(r.Context(), req)
	if partial != nil && (err != nil || res.Result != "PARTIAL") {
		h.f.giveBack(partial)
	}
	if err != nil {
		fail(w, 500, "store")
		return
	}
	if res.Result == "PARTIAL" { // the first part is committed; the call fails (A960)
		fail(w, 500, "the apply failed part way")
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
	case "VERSION_CONFLICT":
		extra["current_version"] = res.CurrentVersion
	}
	reply(w, 200, envelope("apply", extra))
}

// describe is the target's own declaration, SYNTHETIC. The window and horizon are this target's, not Noema's (AGENT-16): keys are never dropped, and the horizon (store.InFlightHorizonSeconds) is the sum of the two bounds above, kept on the clock too (A1031).
// One re-credit per original is a unique constraint (UNIQUE_KEY); no command undoes an effect (IRREVOCABLE); the service is the only writer of its database.
func describe() map[string]any {
	return envelope("describe", map[string]any{
		"commands":                  []map[string]any{{"command": store.RecreditCommand, "atomic": true, "dedup_scope": "GLOBAL", "dedup_window_seconds": 172800, "per_original_rule": "UNIQUE_KEY"}},
		"in_flight_horizon_seconds": store.InFlightHorizonSeconds,
		"status_read":               map[string]any{"consistency": "READ_YOUR_WRITES"},
		"other_writers":             []any{},
		"finality":                  []map[string]any{{"state": "APPLIED", "finality": "IRREVOCABLE"}},
		"time_semantics":            map[string]any{"zone": "UTC", "clock": "SYNTHETIC"},
	})
}

// NewTruth is the benchmark's view of the service: every record and effect. It is served on its own listener on bench_net only,
// with its own credential, and the runtime's credentials never open it (INV-22).
func NewTruth(st *store.Store, benchCredential string, f *Faults) http.Handler {
	if benchCredential == "" {
		panic("mock_record: the bench credential must be set")
	}
	want := []byte(benchCredential)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		control := isControl(r.URL.Path) && f != nil
		if !control && (r.URL.Path != "/truth/v1/state" || r.Method != http.MethodGet) {
			fail(w, 404, "no such route")
			return
		}
		if !bearer(r, want) {
			fail(w, 401, "credential")
			return
		}
		if control {
			f.serve(w, r)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), RequestDeadline)
		defer cancel()
		t, err := st.Truth(ctx)
		if err != nil {
			fail(w, 500, "store")
			return
		}
		reply(w, 200, t)
	})
}
