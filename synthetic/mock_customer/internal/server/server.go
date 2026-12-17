// Package server is mock_customer's HTTP surface: the four operations of the Action Connector contract
// (contracts/schemas/action-connector.v1.json; REQ-CAP-007) over the store, with a read credential and a write credential
// that open different routes (REQ-ENV-009). Every response carries X-Mock-Customer-Synthetic: true. A second handler, Truth, is the benchmark's view and is served on its own listener.
package server

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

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
	commandRe = regexp.MustCompile(`^[a-z][a-z0-9_.]{1,63}$`)
	tenantRe  = regexp.MustCompile(`^ten_[0-9A-Za-z]{2,32}$`)
	subjectRe = regexp.MustCompile(`^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*:[A-Za-z0-9_.-]{1,64}$`)
	slotRe    = regexp.MustCompile(`^[A-Za-z0-9_.:|-]{1,200}$`)
	nameRe    = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
)

type handler struct {
	st     *store.Store
	read   []byte
	write  []byte
	tenant string
}

// ValidTenant reports whether id has the contract's tenant form.
func ValidTenant(id string) bool { return tenantRe.MatchString(id) }

// New returns the handler. The credentials are the bearer secrets of the read routes and of apply; they must differ.
func New(st *store.Store, readCredential, writeCredential, tenantID string) http.Handler {
	if !tenantRe.MatchString(tenantID) {
		panic("mock_customer: a tenant id of the contract's form must be set")
	}
	if readCredential == "" || writeCredential == "" || readCredential == writeCredential {
		panic("mock_customer: the read and write credentials must be set and different")
	}
	return &handler{st: st, read: []byte(readCredential), write: []byte(writeCredential), tenant: tenantID}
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

func envelope(op string, extra map[string]any) map[string]any {
	m := map[string]any{"schema_version": schemaVersion, "operation": op, "kind": "response"}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	switch {
	case h.st.Faults.Down(time.Now()): // fault target_db_unavailable: everything on this listener
		fail(w, 503, "the target's database is unavailable")
	case r.Method == http.MethodGet && p == "/healthz":
		reply(w, 200, map[string]string{"status": "ok"})
	case r.Method == http.MethodGet && strings.HasPrefix(p, "/v1/records/"):
		if c := h.authorize(r, h.read, h.write); c != 0 {
			fail(w, c, "credential")
			return
		}
		h.readState(w, r, strings.TrimPrefix(p, "/v1/records/"))
	case r.Method == http.MethodGet && strings.HasPrefix(p, "/v1/principals/"):
		if c := h.authorize(r, h.read, h.write); c != 0 {
			fail(w, c, "credential")
			return
		}
		h.readPrincipal(w, r, strings.TrimPrefix(p, "/v1/principals/"))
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
	return map[string]any{"effect_ref": e.EffectRef, "command": e.Command, "applied_at": e.AppliedAt}
}

// subjectID is the target's own record ID inside a subject_ref.
func subjectID(ref string) string {
	_, id, _ := strings.Cut(ref, ":")
	return id
}

// forTenant answers 400 for a read that names no tenant and 403 for another tenant's; neither reaches the store (REQ-SEC-004).
func (h *handler) forTenant(w http.ResponseWriter, r *http.Request) bool {
	switch tenant := r.URL.Query().Get("tenant_id"); {
	case !tenantRe.MatchString(tenant):
		fail(w, 400, "tenant_id is required")
	case tenant != h.tenant:
		fail(w, 403, "tenant")
	default:
		return true
	}
	return false
}

func (h *handler) readState(w http.ResponseWriter, r *http.Request, subjectRef string) {
	if !subjectRe.MatchString(subjectRef) {
		fail(w, 400, "subject_ref is <vertical>.<kind>:<id>")
		return
	}
	if !h.forTenant(w, r) {
		return
	}
	id := subjectID(subjectRef)
	s, found, err := h.st.ReadState(r.Context(), id)
	if err != nil {
		fail(w, 500, "store")
		return
	}
	if !found {
		fail(w, 404, "no such subject")
		return
	}
	corr := make([]map[string]any, 0, len(s.Corrections))
	for _, c := range s.Corrections {
		corr = append(corr, map[string]any{"idempotency_key": c.IdempotencyKey, "command": c.Command, "applied_at": c.AppliedAt})
	}
	reply(w, 200, envelope("read_state", map[string]any{"state": s.Facts, "version_token": s.VersionToken, "corrections": corr, "as_of": s.AsOf}))
}

func (h *handler) readPrincipal(w http.ResponseWriter, r *http.Request, id string) {
	if !h.forTenant(w, r) {
		return
	}
	p, found, err := h.st.Principal(r.Context(), id)
	if err != nil {
		fail(w, 500, "store")
		return
	}
	if !found {
		fail(w, 404, "no such principal")
		return
	}
	reply(w, 200, map[string]any{"principal": p})
}

func (h *handler) findEffect(w http.ResponseWriter, r *http.Request, key string) {
	if !keyRe.MatchString(key) {
		fail(w, 400, "the key has the idempotency form")
		return
	}
	if !h.forTenant(w, r) {
		return
	}
	subjectRef := r.URL.Query().Get("subject_ref")
	if !subjectRe.MatchString(subjectRef) {
		fail(w, 400, "subject_ref is required")
		return
	}
	f, err := h.st.FindEffect(r.Context(), key)
	if err != nil {
		fail(w, 500, "store")
		return
	}
	if f.Effect != nil && f.Subject != subjectID(subjectRef) {
		fail(w, 409, "the key belongs to another subject") // never FOUND for it, and never ABSENT either
		return
	}
	if h.st.Faults.Flap(subjectRef) {
		f = contradict(f)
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

// fabricated is the SYNTHETIC effect a lying or flapping answer names; no such effect exists.
func fabricated(command string) *store.Effect {
	return &store.Effect{EffectRef: "SYNTHETIC-effect-000000", Command: command, AppliedAt: "2026-10-01T09:40:00Z"}
}

// contradict is the opposite status answer (fault verification_flaps). NOT_YET_KNOWN claims nothing and stays.
func contradict(f store.FindResult) store.FindResult {
	switch f.Result {
	case "FOUND":
		return store.FindResult{Result: "ABSENT_AUTHORITATIVE", AsOf: f.Effect.AppliedAt}
	case "ABSENT_AUTHORITATIVE":
		return store.FindResult{Result: "FOUND", Effect: fabricated(store.Commands()[0])}
	}
	return f
}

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

// addressed is who an apply names: the tenant and the subject (A886).
type addressed struct{ tenant, subjectRef string }

func decodeApply(body []byte) (store.ApplyRequest, addressed, bool) {
	var in applyIn
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	dec.UseNumber() // a number is checked as written, never after a float64 rounding
	if dec.Decode(&in) != nil || dec.More() {
		return store.ApplyRequest{}, addressed{}, false
	}
	if in.SchemaVersion == nil || !versionRe.MatchString(*in.SchemaVersion) || in.Operation == nil || *in.Operation != "apply" || in.Kind == nil || *in.Kind != "request" || in.TenantID == nil || !tenantRe.MatchString(*in.TenantID) {
		return store.ApplyRequest{}, addressed{}, false
	}
	if in.Command == nil || !commandRe.MatchString(*in.Command) || in.Params == nil || len(in.Params) > 32 || in.IdempotencyKey == nil || !keyRe.MatchString(*in.IdempotencyKey) {
		return store.ApplyRequest{}, addressed{}, false
	}
	if in.ExpectedVersion == nil || *in.ExpectedVersion == "" || len(*in.ExpectedVersion) > 256 || in.SlotKey == nil || !slotRe.MatchString(*in.SlotKey) {
		return store.ApplyRequest{}, addressed{}, false
	}
	if in.SubjectRef == nil || !subjectRe.MatchString(*in.SubjectRef) {
		return store.ApplyRequest{}, addressed{}, false
	}
	for name, v := range in.Params {
		if !nameRe.MatchString(name) {
			return store.ApplyRequest{}, addressed{}, false
		}
		switch x := v.(type) {
		case string, bool, nil: // the contract permits null
		case json.Number:
			n, ok := exactInteger(x.String())
			if !ok {
				return store.ApplyRequest{}, addressed{}, false
			}
			in.Params[name] = n // whole numbers only, as int64: money is integer minor units
		default:
			return store.ApplyRequest{}, addressed{}, false
		}
	}
	return store.ApplyRequest{Command: *in.Command, Params: in.Params, IdempotencyKey: *in.IdempotencyKey, ExpectedVersion: *in.ExpectedVersion, SlotKey: *in.SlotKey}, addressed{*in.TenantID, *in.SubjectRef}, true
}

func (h *handler) apply(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		fail(w, 400, "unreadable or too large")
		return
	}
	req, who, ok := decodeApply(body)
	if !ok {
		fail(w, 400, "not an apply request of action-connector.v1")
		return
	}
	if who.tenant != h.tenant {
		fail(w, 403, "tenant") // this reference build serves one tenant: another is refused before the store is touched (REQ-SEC-004, INV-11)
		return
	}
	if subject, _ := req.Params["subject"].(string); subject != subjectID(who.subjectRef) { // A886: never apply to a subject the grant does not name
		reply(w, 200, envelope("apply", map[string]any{"result": "REFUSED", "code": "SUBJECT_MISMATCH"}))
		return
	}
	switch h.st.Faults.TakeApply(who.subjectRef) {
	case store.LyingAck: // success, and nothing is written
		reply(w, 200, envelope("apply", map[string]any{"result": "APPLIED", "effect": effectJSON(fabricated(req.Command))}))
		return
	case store.ApplyPartial:
		req.Partial = true
	case store.CrashMidway:
		req.Rollback = true
	}
	ctx := r.Context()
	if wait := h.st.Faults.TakeHold(who.subjectRef); wait != nil {
		req.Wait, ctx = wait, context.WithoutCancel(ctx) // a caller that gives up does not stop a dispatch that is in flight
	}
	res, err := h.st.Apply(ctx, req)
	if err != nil {
		fail(w, 500, "store")
		return
	}
	if res.Failed() {
		fail(w, 500, "the apply failed midway")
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

// describe is the target's own declaration, SYNTHETIC. The window and horizon are this target's, not Noema's (AGENT-16): the
// qualification reads them and checks that the window exceeds the retry horizon. One effect per slot key is a unique constraint
// (UNIQUE_KEY); an effect is never undone by any command (IRREVOCABLE).
func describe() map[string]any {
	commands := []map[string]any{}
	for _, id := range store.CommandIDs() {
		commands = append(commands, map[string]any{"command": id, "atomic": true, "dedup_scope": "GLOBAL", "dedup_window_seconds": 172800, "per_original_rule": "UNIQUE_KEY"})
	}
	return envelope("describe", map[string]any{
		"commands":                  commands,
		"in_flight_horizon_seconds": store.InFlightHorizonSeconds,
		"status_read":               map[string]any{"consistency": "READ_YOUR_WRITES"},
		"other_writers":             []any{},
		"finality":                  []map[string]any{{"state": "APPLIED", "finality": "IRREVOCABLE"}},
		"time_semantics":            map[string]any{"zone": "UTC", "clock": "SYNTHETIC"},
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
		route := r.Method + " " + r.URL.Path
		switch route {
		case "GET /truth/v1/state", "GET /truth/v1/faults", "GET /truth/v1/hold", "POST /control/v1/faults", "POST /control/v1/reset",
			"POST /control/v1/subjects", "POST /control/v1/hold", "POST /control/v1/release", "POST /control/v1/load", "POST /control/v1/clock", "POST /control/v1/freeze", "POST /control/v1/pending-contact":
		default:
			fail(w, 404, "no such route")
			return
		}
		tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(tok), want) != 1 {
			fail(w, 401, "credential")
			return
		}
		switch route {
		case "GET /truth/v1/faults":
			reply(w, 200, map[string]any{"faults": st.Faults.List()})
			return
		case "GET /truth/v1/hold":
			getHold(w, r, st)
			return
		case "POST /control/v1/faults":
			postFault(w, r, st)
			return
		case "POST /control/v1/load":
			postLoad(w, r, st)
			return
		case "POST /control/v1/subjects":
			postSubject(w, r, st)
			return
		case "POST /control/v1/hold":
			postHold(w, r, st)
			return
		case "POST /control/v1/release":
			postRelease(w, r, st)
			return
		case "POST /control/v1/clock":
			postClock(w, r, st)
			return
		case "POST /control/v1/freeze":
			postFreeze(w, r, st)
			return
		case "POST /control/v1/pending-contact":
			postPendingContact(w, r, st)
			return
		case "POST /control/v1/reset":
			st.Faults.Reset()
			reply(w, 200, map[string]string{"result": "RESET"})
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

// exactInteger reads a JSON number literal as a whole number without ever rounding: an optional minus, digits, and at most a fraction of zeros;
// no exponent; within the range every double holds exactly (2^53 - 1). Anything else is refused.
func exactInteger(lit string) (int64, bool) {
	whole, frac, _ := strings.Cut(lit, ".")
	if strings.Trim(frac, "0") != "" || strings.ContainsAny(lit, "eE") || len(whole) > 17 {
		return 0, false
	}
	n, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || n > 9007199254740991 || n < -9007199254740991 {
		return 0, false
	}
	return n, true
}
