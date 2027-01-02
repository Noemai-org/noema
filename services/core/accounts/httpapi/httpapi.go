// Package httpapi is the accounts service's HTTP surface: sign-in, session, sign-out, fresh sign-in, recovery and invitations (ACC-01 slice 4; REQ-ACC-001, REQ-ACC-002, REQ-WEB-002;
// INV-12, E18, E39). It speaks JSON, sets the session cookie and checks the request's origin and CSRF token. It never decides anything: every answer comes from the accounts Service.
//
// Every limit is a Config field with no default (AGENT-16): a zero Config is refused.
package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/accounts"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// Accounts is what the routes need of the service.
type Accounts interface {
	SignIn(ctx context.Context, r accounts.SignInRequest) (accounts.Issued, error)
	Session(ctx context.Context, token string, origin accounts.Origin) (contracts.AccountSessionV1, error)
	SignOut(ctx context.Context, token string, origin accounts.Origin) error
	FreshSignIn(ctx context.Context, r accounts.FreshRequest) (contracts.FreshSignInProofV1, error)
	RequestRecovery(ctx context.Context, email string) (accounts.RecoveryReply, error)
	CompleteRecovery(ctx context.Context, token, newPassword string) error
	Invite(ctx context.Context, token string, origin accounts.Origin, email string, roles []accounts.Role) (accounts.RecoveryReply, error)
	AcceptInvite(ctx context.Context, token, password string) error
}

// Extra is what the later routes need of the service. They are mounted only when the service has these methods.
type Extra interface {
	SignUp(ctx context.Context, email string) error
	CompleteRecoveryByCode(ctx context.Context, email, code, newPassword string) error
	BeginSecondFactor(ctx context.Context, token string, origin accounts.Origin) (accounts.SecondFactorStart, error)
	ConfirmSecondFactor(ctx context.Context, token string, origin accounts.Origin, code string) error
	ChangeRoles(ctx context.Context, c accounts.RolesChange) error
	OperatorToken(ctx context.Context, r accounts.ExchangeRequest) (accounts.OperatorToken, error)
}

// Limiter says whether one more request under a key may go ahead now.
type Limiter interface {
	Allow(key string) bool
}

// Config is everything the handler needs. Nothing has a default.
type Config struct {
	// Origin is the one origin this handler serves: a session made here works here only (E18).
	Origin accounts.Origin
	// AllowedOrigins are the browser origins (scheme and host) whose pages may call this handler. A state-changing request from any other is refused.
	AllowedOrigins []string
	// MaxBodyBytes bounds a request body.
	MaxBodyBytes int64
	// SignInLimiter and RecoveryLimiter are asked once for each request, keyed by the caller's address and the route.
	SignInLimiter   Limiter
	RecoveryLimiter Limiter
	// EmailLimiters cap the recovery emails one address may be sent (the Founder's per-hour and per-day caps): each is asked once for each request, keyed by a digest of the address.
	// Over a cap the reply is the same and nothing is sent.
	EmailLimiters []Limiter
	// SignUpLimiter is asked once for each open sign-up request, keyed by the caller's address (the Founder's 5 an hour). It is required to mount the sign-up route.
	SignUpLimiter Limiter
	// TrustedProxyHeader names a header that carries the client address set by a proxy we control, or is empty to use the connection's address.
	TrustedProxyHeader string
	Clock              clock.Clock
}

func (c Config) validate() error {
	switch {
	case c.Origin != accounts.OriginConsole && c.Origin != accounts.OriginDeveloper && c.Origin != accounts.OriginWebsite:
		return errors.New("httpapi: Origin is required")
	case len(c.AllowedOrigins) == 0:
		return errors.New("httpapi: AllowedOrigins is a Founder value and has no default")
	case c.MaxBodyBytes <= 0:
		return errors.New("httpapi: MaxBodyBytes is a Founder value and has no default")
	case c.SignInLimiter == nil || c.RecoveryLimiter == nil:
		return errors.New("httpapi: both limiters are required; their limits are Founder values")
	case len(c.EmailLimiters) == 0:
		return errors.New("httpapi: EmailLimiters is a Founder value and has no default")
	case c.Clock == nil:
		return errors.New("httpapi: Clock is required")
	}
	return nil
}

// Cookie names. The __Host- prefix makes a browser refuse them unless Secure, with Path=/ and no Domain.
const (
	SessionCookie = "__Host-decurrent_session"
	CSRFCookie    = "__Host-decurrent_csrf"
	CSRFHeader    = "X-Decurrent-CSRF"
)

type handler struct {
	a   Accounts
	x   Extra
	cfg Config
}

// New returns the handler for one origin.
func New(a Accounts, cfg Config) (http.Handler, error) {
	if a == nil {
		return nil, errors.New("httpapi: the accounts service is required")
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	h := &handler{a: a, cfg: cfg}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /accounts/v1/sign-in", h.signIn)
	mux.HandleFunc("GET /accounts/v1/session", h.session)
	mux.HandleFunc("POST /accounts/v1/sign-out", h.signOut)
	mux.HandleFunc("POST /accounts/v1/fresh-sign-in", h.fresh)
	mux.HandleFunc("POST /accounts/v1/recovery/request", h.recoveryRequest)
	mux.HandleFunc("POST /accounts/v1/recovery/complete", h.recoveryComplete)
	mux.HandleFunc("POST /accounts/v1/invitations", h.invite)
	mux.HandleFunc("POST /accounts/v1/invitations/accept", h.acceptInvite)
	if x, ok := a.(Extra); ok {
		h.x = x
		mux.HandleFunc("POST /accounts/v1/recovery/complete-code", h.recoveryCompleteCode)
		mux.HandleFunc("POST /accounts/v1/second-factor/begin", h.secondBegin)
		mux.HandleFunc("POST /accounts/v1/second-factor/confirm", h.secondConfirm)
		mux.HandleFunc("POST /accounts/v1/roles", h.rolesChange)
		mux.HandleFunc("POST /accounts/v1/operator-token", h.operatorToken)
		if cfg.SignUpLimiter != nil {
			mux.HandleFunc("POST /accounts/v1/sign-up", h.signUp)
		}
	}
	return noStore(mux), nil
}

func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

type refusal struct {
	Error string `json:"error"`
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// refuse is the one answer for every refusal of a sign-in, a session or a link: it says nothing about why (E39).
func refuse(w http.ResponseWriter) { write(w, http.StatusUnauthorized, refusal{"refused"}) }

func (h *handler) clientKey(r *http.Request, route string) string { return route + "|" + h.source(r) }

// source is the caller's network address: the connection's, or the first of the trusted proxy header's. It is never read from a body.
func (h *handler) source(r *http.Request) string {
	addr := r.RemoteAddr
	if h.cfg.TrustedProxyHeader != "" {
		if v := strings.TrimSpace(strings.Split(r.Header.Get(h.cfg.TrustedProxyHeader), ",")[0]); v != "" {
			addr = v
		}
	}
	if host, _, err := net.SplitHostPort(addr); err == nil {
		addr = host
	}
	return addr
}

// checkOrigin refuses a state-changing request whose Origin header is missing or not allowed, and one whose body is not JSON.
func (h *handler) checkOrigin(w http.ResponseWriter, r *http.Request) bool {
	if !slices.Contains(h.cfg.AllowedOrigins, r.Header.Get("Origin")) {
		write(w, http.StatusForbidden, refusal{"origin"})
		return false
	}
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		write(w, http.StatusUnsupportedMediaType, refusal{"content_type"})
		return false
	}
	return true
}

// checkCSRF needs the CSRF cookie and the same value in the header, compared in constant time.
func (h *handler) checkCSRF(w http.ResponseWriter, r *http.Request) bool {
	c, err := r.Cookie(CSRFCookie)
	hv := r.Header.Get(CSRFHeader)
	if err != nil || c.Value == "" || subtle.ConstantTimeCompare([]byte(c.Value), []byte(hv)) != 1 {
		write(w, http.StatusForbidden, refusal{"csrf"})
		return false
	}
	return true
}

func (h *handler) decode(w http.ResponseWriter, r *http.Request, into any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, h.cfg.MaxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil || dec.More() {
		write(w, http.StatusBadRequest, refusal{"request"})
		return false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		write(w, http.StatusBadRequest, refusal{"request"})
		return false
	}
	return true
}

func randomToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

func (h *handler) setCookies(w http.ResponseWriter, token string, expires time.Time) bool {
	csrf, err := randomToken()
	if err != nil {
		write(w, http.StatusInternalServerError, refusal{"server"})
		return false
	}
	max := int(expires.Sub(h.cfg.Clock.Now()).Seconds())
	if max < 1 {
		max = 1
	}
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: token, Path: "/", MaxAge: max, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	http.SetCookie(w, &http.Cookie{Name: CSRFCookie, Value: csrf, Path: "/", MaxAge: max, HttpOnly: false, Secure: true, SameSite: http.SameSiteStrictMode})
	return true
}

func clearCookies(w http.ResponseWriter) {
	for _, n := range []string{SessionCookie, CSRFCookie} {
		http.SetCookie(w, &http.Cookie{Name: n, Value: "", Path: "/", MaxAge: -1, HttpOnly: n == SessionCookie, Secure: true, SameSite: http.SameSiteStrictMode})
	}
}

func (h *handler) token(r *http.Request) string {
	c, err := r.Cookie(SessionCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

func (h *handler) signIn(w http.ResponseWriter, r *http.Request) {
	if !h.checkOrigin(w, r) {
		return
	}
	if !h.cfg.SignInLimiter.Allow(h.clientKey(r, "sign-in")) {
		write(w, http.StatusTooManyRequests, refusal{"rate"})
		return
	}
	var in struct {
		Email, Password, Code string
		EndSessionID          string `json:"end_session_id"`
	}
	if !h.decode(w, r, &in) {
		return
	}
	got, err := h.a.SignIn(r.Context(), accounts.SignInRequest{Email: in.Email, Password: in.Password, Code: in.Code, Origin: h.cfg.Origin, Source: h.source(r), EndSessionID: in.EndSessionID})
	var limit *accounts.SessionLimitError
	if errors.As(err, &limit) {
		write(w, http.StatusConflict, sessionLimit(limit))
		return
	}
	if err != nil {
		refuse(w)
		return
	}
	exp, _ := time.Parse(time.RFC3339, string(got.Session.SessionExpiresAt))
	if !h.setCookies(w, got.Token, exp) {
		return
	}
	write(w, http.StatusOK, got.Session)
}

func (h *handler) session(w http.ResponseWriter, r *http.Request) {
	s, err := h.a.Session(r.Context(), h.token(r), h.cfg.Origin)
	if err != nil {
		refuse(w)
		return
	}
	write(w, http.StatusOK, s)
}

func (h *handler) signOut(w http.ResponseWriter, r *http.Request) {
	if !h.checkOrigin(w, r) || !h.checkCSRF(w, r) {
		return
	}
	_ = h.a.SignOut(r.Context(), h.token(r), h.cfg.Origin)
	clearCookies(w)
	write(w, http.StatusNoContent, nil)
}

func (h *handler) fresh(w http.ResponseWriter, r *http.Request) {
	if !h.checkOrigin(w, r) || !h.checkCSRF(w, r) {
		return
	}
	if !h.cfg.SignInLimiter.Allow(h.clientKey(r, "fresh")) {
		write(w, http.StatusTooManyRequests, refusal{"rate"})
		return
	}
	var in struct {
		Password   string `json:"password"`
		Code       string `json:"code"`
		ActionHash string `json:"action_hash"`
	}
	if !h.decode(w, r, &in) {
		return
	}
	p, err := h.a.FreshSignIn(r.Context(), accounts.FreshRequest{Token: h.token(r), Origin: h.cfg.Origin, Password: in.Password, Code: in.Code, ActionHash: in.ActionHash, Source: h.source(r)})
	if err != nil {
		refuse(w)
		return
	}
	write(w, http.StatusOK, p)
}

// recoveryRequest gives one reply, whatever the address is (E39).
func (h *handler) recoveryRequest(w http.ResponseWriter, r *http.Request) {
	if !h.checkOrigin(w, r) {
		return
	}
	if !h.cfg.RecoveryLimiter.Allow(h.clientKey(r, "recovery")) {
		write(w, http.StatusTooManyRequests, refusal{"rate"})
		return
	}
	var in struct {
		Email string `json:"email"`
	}
	if !h.decode(w, r, &in) {
		return
	}
	if h.emailAllowed(in.Email) {
		_, _ = h.a.RequestRecovery(r.Context(), in.Email)
	}
	write(w, http.StatusAccepted, struct{}{})
}

func (h *handler) recoveryComplete(w http.ResponseWriter, r *http.Request) {
	if !h.checkOrigin(w, r) {
		return
	}
	if !h.cfg.RecoveryLimiter.Allow(h.clientKey(r, "recovery-complete")) {
		write(w, http.StatusTooManyRequests, refusal{"rate"})
		return
	}
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !h.decode(w, r, &in) {
		return
	}
	switch err := h.a.CompleteRecovery(r.Context(), in.Token, in.Password); {
	case err == nil:
		clearCookies(w)
		write(w, http.StatusNoContent, nil)
	case errors.Is(err, accounts.ErrPasswordLength):
		write(w, http.StatusUnprocessableEntity, refusal{"password_length"})
	default:
		refuse(w)
	}
}

func (h *handler) invite(w http.ResponseWriter, r *http.Request) {
	if !h.checkOrigin(w, r) || !h.checkCSRF(w, r) {
		return
	}
	var in struct {
		Email string   `json:"email"`
		Roles []string `json:"roles"`
	}
	if !h.decode(w, r, &in) {
		return
	}
	roles := make([]accounts.Role, len(in.Roles))
	for i, v := range in.Roles {
		roles[i] = accounts.Role(v)
	}
	if _, err := h.a.Invite(r.Context(), h.token(r), h.cfg.Origin, in.Email, roles); err != nil {
		refuse(w)
		return
	}
	write(w, http.StatusAccepted, struct{}{})
}

func (h *handler) acceptInvite(w http.ResponseWriter, r *http.Request) {
	if !h.checkOrigin(w, r) {
		return
	}
	if !h.cfg.RecoveryLimiter.Allow(h.clientKey(r, "invite-accept")) {
		write(w, http.StatusTooManyRequests, refusal{"rate"})
		return
	}
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !h.decode(w, r, &in) {
		return
	}
	switch err := h.a.AcceptInvite(r.Context(), in.Token, in.Password); {
	case err == nil:
		write(w, http.StatusNoContent, nil)
	case errors.Is(err, accounts.ErrPasswordLength):
		write(w, http.StatusUnprocessableEntity, refusal{"password_length"})
	default:
		refuse(w)
	}
}

// emailAllowed counts a recovery request against every per-address cap and says whether the address is still inside all of them. The key is a digest of the address in lower case,
// so the way it is written does not give another count, and no address is kept.
func (h *handler) emailAllowed(email string) bool {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	key := "email|" + hex.EncodeToString(sum[:])
	ok := true
	for _, l := range h.cfg.EmailLimiters {
		if !l.Allow(key) {
			ok = false
		}
	}
	return ok
}

type sessionChoice struct {
	SessionID string `json:"session_id"`
	Origin    string `json:"origin"`
	SignedIn  string `json:"signed_in_at"`
	LastSeen  string `json:"last_seen_at"`
}

// sessionLimit is the answer to a sign-in that proved its credentials but is over the limit: which sessions the person may choose to end. It carries no token, token hash or roles.
func sessionLimit(e *accounts.SessionLimitError) map[string]any {
	out := make([]sessionChoice, 0, len(e.Sessions))
	for _, s := range e.Sessions {
		out = append(out, sessionChoice{SessionID: s.ID, Origin: string(s.Origin), SignedIn: s.AuthTime.UTC().Format(time.RFC3339), LastSeen: s.LastSeen.UTC().Format(time.RFC3339)})
	}
	return map[string]any{"error": "session_limit", "sessions": out}
}

func (h *handler) recoveryCompleteCode(w http.ResponseWriter, r *http.Request) {
	if !h.checkOrigin(w, r) {
		return
	}
	if !h.cfg.RecoveryLimiter.Allow(h.clientKey(r, "recovery-complete-code")) {
		write(w, http.StatusTooManyRequests, refusal{"rate"})
		return
	}
	var in struct {
		Email    string `json:"email"`
		Code     string `json:"code"`
		Password string `json:"password"`
	}
	if !h.decode(w, r, &in) {
		return
	}
	switch err := h.x.CompleteRecoveryByCode(r.Context(), in.Email, in.Code, in.Password); {
	case err == nil:
		clearCookies(w)
		write(w, http.StatusNoContent, nil)
	case errors.Is(err, accounts.ErrPasswordLength):
		write(w, http.StatusUnprocessableEntity, refusal{"password_length"})
	default:
		refuse(w)
	}
}

// signUp is open sign-up. The reply is the same for an address with an account and one without; the service refuses when the Founder's flag is off.
func (h *handler) signUp(w http.ResponseWriter, r *http.Request) {
	if !h.checkOrigin(w, r) {
		return
	}
	if !h.cfg.SignUpLimiter.Allow(h.clientKey(r, "sign-up")) {
		write(w, http.StatusTooManyRequests, refusal{"rate"})
		return
	}
	var in struct {
		Email string `json:"email"`
	}
	if !h.decode(w, r, &in) {
		return
	}
	if err := h.x.SignUp(r.Context(), in.Email); err != nil {
		refuse(w)
		return
	}
	write(w, http.StatusAccepted, struct{}{})
}

func (h *handler) secondBegin(w http.ResponseWriter, r *http.Request) {
	if !h.checkOrigin(w, r) || !h.checkCSRF(w, r) {
		return
	}
	var in struct{}
	if !h.decode(w, r, &in) {
		return
	}
	st, err := h.x.BeginSecondFactor(r.Context(), h.token(r), h.cfg.Origin)
	if err != nil {
		refuse(w)
		return
	}
	write(w, http.StatusOK, map[string]string{"secret": st.Secret, "uri": st.URI})
}

func (h *handler) secondConfirm(w http.ResponseWriter, r *http.Request) {
	if !h.checkOrigin(w, r) || !h.checkCSRF(w, r) {
		return
	}
	if !h.cfg.SignInLimiter.Allow(h.clientKey(r, "second-confirm")) {
		write(w, http.StatusTooManyRequests, refusal{"rate"})
		return
	}
	var in struct {
		Code string `json:"code"`
	}
	if !h.decode(w, r, &in) {
		return
	}
	if err := h.x.ConfirmSecondFactor(r.Context(), h.token(r), h.cfg.Origin, in.Code); err != nil {
		refuse(w)
		return
	}
	write(w, http.StatusNoContent, nil)
}

// rolesChange takes the workspace and the actor from the session, never from the body: the body names only the target, the roles and the fresh sign-in proof of this change.
func (h *handler) rolesChange(w http.ResponseWriter, r *http.Request) {
	if !h.checkOrigin(w, r) || !h.checkCSRF(w, r) {
		return
	}
	var in struct {
		TargetAccountID string                       `json:"target_account_id"`
		Roles           []string                     `json:"roles"`
		Proof           contracts.FreshSignInProofV1 `json:"proof"`
	}
	if !h.decode(w, r, &in) {
		return
	}
	roles := make([]accounts.Role, len(in.Roles))
	for i, v := range in.Roles {
		roles[i] = accounts.Role(v)
	}
	if err := h.x.ChangeRoles(r.Context(), accounts.RolesChange{Token: h.token(r), Origin: h.cfg.Origin, Proof: in.Proof, TargetAccountID: in.TargetAccountID, Roles: roles}); err != nil {
		refuse(w)
		return
	}
	write(w, http.StatusNoContent, nil)
}

// operatorToken exchanges a fresh sign-in proof for an operator token (R54). The body is the proof and nothing else: the person, the workspace and the origin come from the session.
func (h *handler) operatorToken(w http.ResponseWriter, r *http.Request) {
	if !h.checkOrigin(w, r) || !h.checkCSRF(w, r) {
		return
	}
	var in struct {
		Proof contracts.FreshSignInProofV1 `json:"proof"`
	}
	if !h.decode(w, r, &in) {
		return
	}
	t, err := h.x.OperatorToken(r.Context(), accounts.ExchangeRequest{Token: h.token(r), Origin: h.cfg.Origin, Proof: in.Proof})
	if err != nil {
		refuse(w)
		return
	}
	write(w, http.StatusOK, map[string]string{"token": t.Token, "expires_at": t.ExpiresAt.UTC().Format("2006-01-02T15:04:05Z")})
}
