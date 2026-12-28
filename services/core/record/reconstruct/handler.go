package reconstruct

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// Route is the path of REQ-AUD-003 (PERD 39.4), in net/http pattern form.
const Route = "GET /v1/reconstructions/{correlation_id}"

// RoleAudit is the one role this endpoint serves: PERD 39.4 says audit, and A110 (DEC-2026-11-08) keeps it so ("ops has no path to them"), which supersedes the
// Architect decision of 1 Nov 2026 that had served ops too. The handler refuses ops by default, with or without the edge's role gate in front.
const RoleAudit = "audit"

// staffKinds are the principal kinds (PERD 32.1) that may hold that role. Customers and approvers never read a
// reconstruction, whatever roles a session carries; a kind not listed here is refused too.
var staffKinds = map[string]bool{"operator": true, "auditor": true, "regulator": true, "admin": true}

// kindAuditor is the principal kind of an audit session (SessionAuthorizer maps the audit role to it).
const kindAuditor = "auditor"

var principalRe = regexp.MustCompile(`^([a-z]+):[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

// Caller is the authenticated party, as the edge's session check establishes it (EDG-01). The tenant comes from the
// session and only from the session (INV-12): the request path never names it.
type Caller struct {
	TenantID  string
	Principal string // "<kind>:<id>", for the access log
	Roles     []string
}

// Authorizer authenticates a request. SessionAuthorizer is the one the running core uses; DenyAll is the default.
type Authorizer interface {
	Authenticate(r *http.Request) (Caller, error)
}

// ErrUnauthenticated is what DenyAll returns for every request.
var ErrUnauthenticated = errors.New("reconstruct: no authenticated session")

// DenyAll is the default Authorizer: it refuses every request. Nothing reaches the Record until the composition root gives the handler a
// SessionAuthorizer.
type DenyAll struct{}

// Authenticate refuses.
func (DenyAll) Authenticate(*http.Request) (Caller, error) { return Caller{}, ErrUnauthenticated }

// IDSource makes the correlation ID of an error answer when the request named no valid one.
type IDSource interface {
	ID(prefix string) (string, error)
}

// TenantDBs gives the database handle for one tenant: a pool whose connections authenticate as that tenant's record_read
// login, so the database, not this code, decides which tenant's chain they can read (DEBT-04, migration 0004). A tenant with
// no handle is an error and never falls back to another tenant's.
type TenantDBs interface {
	For(tenantID string) (TxBeginner, error)
}

// Handler serves REQ-AUD-003. It is wired into cmd/core by the composition root (EL, EDG-01 slice 3c), behind the session check and the audit-only
// role gate, with SessionAuthorizer.
type Handler struct {
	DBs    TenantDBs  // one pool per tenant; every connection logs in as that tenant's record_read login (DEBT-04)
	Auth   Authorizer // nil means DenyAll
	IDs    IDSource
	Log    *slog.Logger // the access log: RECORD_ACCESSED lines, never the chain
	Access AccessSink   // where the RECORD_ACCESSED line of a read is written and a failure of the write is known; nil means LogSink over Log
	// Policies are the policy documents the core holds, for the control references of the applied rules (Options.Policies); none means none is shown.
	Policies []PolicyDocument
	Timeout  time.Duration // the deadline for one reconstruction; zero means DefaultTimeout
}

// DefaultTimeout bounds one reconstruction. REQ-AUD-003 asks P95 < 1 s for 200 events [REC]; the deadline is wider
// so that a slow read fails as DEPENDENCY_UNAVAILABLE instead of hanging.
const DefaultTimeout = 5 * time.Second

var correlationRe = regexp.MustCompile(`^corr_[0-9A-Za-z]{2,32}$`)

// Error codes of contracts/schemas/errors.v2.json this handler answers with, and whether each is retryable there.
const (
	codeUnauthenticated = "UNAUTHENTICATED"
	codeNotFound        = "NOT_FOUND_OR_NOT_AUTHORIZED"
	codeInputInvalid    = "INPUT_INVALID"
	codeIntegrity       = "RECORD_INTEGRITY_FAILURE"
	codeSafetyBlock     = "INTERNAL_SAFETY_BLOCK"
	codeDependency      = "DEPENDENCY_UNAVAILABLE"
)

// messageUnavailable is the one text of every failure of the Record's dependency: a database that cannot be reached and a tenant with no login answer alike (AGENT-13).
const messageUnavailable = "The Record is not available."

var retryable = map[string]bool{codeDependency: true}

const headerCorrelation = "Noema-Correlation-Id"

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	auth := h.Auth
	if auth == nil {
		auth = DenyAll{}
	}
	corr := r.PathValue("correlation_id")
	if !correlationRe.MatchString(corr) {
		corr = ""
	}
	caller, err := auth.Authenticate(r)
	if err != nil {
		h.access(r.Context(), Caller{}, corr, codeUnauthenticated)
		h.fail(w, r, http.StatusUnauthorized, codeUnauthenticated, "Authentication is required.")
		return
	}
	if !mayRead(caller) {
		// The same code as not found, so a caller cannot learn that a correlation exists (errors.v2.json).
		h.access(r.Context(), caller, corr, codeNotFound)
		h.fail(w, r, http.StatusNotFound, codeNotFound, "Not found.")
		return
	}
	if corr == "" {
		h.access(r.Context(), caller, "", codeInputInvalid)
		h.fail(w, r, http.StatusBadRequest, codeInputInvalid, "The correlation ID is not valid.")
		return
	}
	timeout := h.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	db, err := h.DBs.For(caller.TenantID)
	if err != nil || db == nil {
		// A served tenant with no Record login is a deployment defect (A434, DEC-2026-11-20-architect-rulings-a358-a453), which /readyz reports. A request for it is the
		// Record being unavailable: the one fixed text of that failure, never a 401 (the caller is authenticated) and never a raw 500. The error of For is not served.
		h.access(ctx, caller, corr, codeDependency)
		h.fail(w, r, http.StatusServiceUnavailable, codeDependency, messageUnavailable)
		return
	}
	sink := h.sink()
	res, err := BuildWith(ctx, db, caller.TenantID, corr, Options{Payloads: sink != nil && mayReadPayloads(caller), Policies: h.Policies})
	switch {
	case err == nil:
		// The line is written before anything is served, and nothing is served when it cannot be written (A1110, SR condition 2): a read the log cannot show is not served.
		if err := h.accessServed(ctx, sink, caller, corr); err != nil {
			h.fail(w, r, http.StatusServiceUnavailable, codeDependency, messageUnavailable)
			return
		}
		h.countDropped(ctx, caller.TenantID, corr, res)
		body := res.Body
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set(headerCorrelation, corr)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	case errors.Is(err, ErrIntegrity):
		h.access(ctx, caller, corr, codeIntegrity)
		h.fail(w, r, http.StatusConflict, codeIntegrity, "The Record did not verify, so it is not served.")
	case errors.Is(err, ErrNotFound):
		h.access(ctx, caller, corr, codeNotFound)
		h.fail(w, r, http.StatusNotFound, codeNotFound, "Not found.")
	case errors.Is(err, ErrUnprojectable):
		if h.Log != nil {
			h.Log.WarnContext(ctx, "reconstruction refused", "why", Why(err)) // the fixed text of the rule, never a value (gw1-run-10)
		}
		h.access(ctx, caller, corr, codeSafetyBlock)
		h.fail(w, r, http.StatusInternalServerError, codeSafetyBlock, "The Record holds an object that cannot be served.")
	default:
		h.access(ctx, caller, corr, codeDependency)
		h.fail(w, r, http.StatusServiceUnavailable, codeDependency, messageUnavailable)
	}
}

// mayReadPayloads: the payloads of the events are for the audit principal only (A1110): the auditor kind with the audit role. The other staff kinds that may read the view keep it without them.
func mayReadPayloads(c Caller) bool {
	m := principalRe.FindStringSubmatch(c.Principal)
	return m != nil && m[1] == kindAuditor && mayRead(c)
}

// mayRead: the caller holds the audit role and is a staff principal. The ops role is never enough (A110).
func mayRead(c Caller) bool {
	m := principalRe.FindStringSubmatch(c.Principal)
	if m == nil || !staffKinds[m[1]] {
		return false
	}
	for _, r := range c.Roles {
		if r == RoleAudit {
			return true
		}
	}
	return false
}

// sink is where the access line of a read goes: the configured sink, else the access logger, else none (the view is then served without payloads, and nothing is logged).
func (h *Handler) sink() AccessSink {
	switch {
	case h.Access != nil:
		return h.Access
	case h.Log != nil:
		return LogSink{Log: h.Log}
	}
	return nil
}

// accessEntry is the line of one read: the tenant, the principal, the role, the correlation read and the outcome code, never Record content.
func accessEntry(c Caller, corr, outcome string) AccessEntry {
	role := ""
	if len(c.Roles) > 0 {
		role = c.Roles[0] // a session carries exactly one role
	}
	return AccessEntry{TenantID: c.TenantID, Principal: c.Principal, Role: role, CorrelationID: corr, Outcome: outcome}
}

// access writes the RECORD_ACCESSED line (REQ-AUD-003: reads are logged in the access log, not the chain): one per request that reaches the handler, written once on each
// path out of ServeHTTP. The composition root gives the handler a logger that goes through the redactor. A refusal serves nothing whether or not its line was written, so a failure of
// that write changes no answer and is not acted on; the one path that serves something is accessServed.
func (h *Handler) access(ctx context.Context, c Caller, corr, outcome string) {
	if s := h.sink(); s != nil {
		_ = s.LogAccess(ctx, accessEntry(c, corr, outcome))
	}
}

// accessServed writes the line of a read that is about to be served and returns the failure of the write, in which case the caller serves nothing. With no sink there is no line to
// write and nothing to fail.
func (h *Handler) accessServed(ctx context.Context, s AccessSink, c Caller, corr string) error {
	if s == nil {
		return nil
	}
	return s.LogAccess(ctx, accessEntry(c, corr, "SERVED"))
}

// messageDropped is the log line that counts what the view did not serve of the payloads (A1110): the number of stored members dropped for a value outside the contract's shape and of
// payloads left out whole, with the tenant and the correlation and never a value. Its message is not the access line's, so the G1 count of RECORD_ACCESSED is not changed.
const messageDropped = "RECONSTRUCTION_PAYLOAD_DROPPED"

func (h *Handler) countDropped(ctx context.Context, tenantID, corr string, res Result) {
	if h.Log == nil || (res.Dropped == 0 && res.Omitted == 0) {
		return
	}
	h.Log.LogAttrs(ctx, slog.LevelWarn, messageDropped, slog.String("tenant_id", tenantID), slog.String("correlation_id", corr),
		slog.Int("dropped_members", res.Dropped), slog.Int("omitted_payloads", res.Omitted))
}

// fail writes the error envelope of errors.v2.json, byte for byte as the edge's role gate writes its not-found (the generated envelope, one encoder), so that a wrong role, an
// absent correlation and another tenant's correlation cannot be told apart by their bytes. Its correlation ID is the request's own, the one the edge minted for it (REQ-SEC-003):
// the correlation the caller asked for is never echoed, because a caller could write a digit run in it. Without the edge in front, a fresh one is made.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	corr := session.CorrelationFromContext(r.Context())
	if !correlationRe.MatchString(corr) {
		corr = ""
		if h.IDs != nil {
			if id, err := h.IDs.ID("corr"); err == nil && correlationRe.MatchString(id) {
				corr = id
			}
		}
	}
	env := contracts.ErrorsV2ErrorEnvelope{Error: contracts.ErrorsV2ErrorBody{Code: contracts.ErrorsV2ErrorCode(code), Message: message, Retryable: retryable[code], CorrelationId: contracts.CommonV1CorrelationId(corr)}}
	body, err := json.Marshal(env)
	if err != nil {
		http.Error(w, "", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if corr != "" {
		w.Header().Set(headerCorrelation, corr)
	}
	w.WriteHeader(status)
	_, _ = w.Write(append(body, '\n'))
}
