// Package oidc is the console's sign-in with the enterprise's identity provider: the OpenID Connect authorisation code flow with PKCE, and the check of the ID token that comes back
// (UI-08 slice 1; REQ-SEC-001, INV-12, INV-16; A1905, A2022; design note 5.1).
//
// The console is a confidential client. Each sign-in has its own state, nonce and PKCE verifier, kept in a bounded store and SPENT by the first call to Complete, right or wrong, so a
// replayed callback and a guessed state both fail. The code is exchanged on the back channel with the client's secret; the access token the provider returns is discarded and never kept. The ID
// token is checked with ONE fixed algorithm per provider, ES256 or RS256 (A2022), the keys the deployment mounted, the issuer, the audience, the time, this sign-in's nonce, and the tenant of
// this console. Every failure is the one error ErrRefused, which names no cause (INV-16); Reason gives the operator's log a closed word.
//
// An approver's answer (BeginApproval, A2305) is the same sign-in made fresh, with the packet, the binding and the decision told to the provider; the provider's answer then also holds a separate approver token,
// which the console keeps as an opaque string for the core's header and never reads.
//
// The login time the provider signed (auth_time) is returned and is the only source of a fresh sign-in (A1905); the console reads no other claim of the token than the ones named in verify.go.
// `edge/session.Authenticator` is the seam the core's own edge uses for a bearer credential; it is on main and not on this branch's base, and it verifies a credential rather than running a login.
// This package is the console's login and returns an Identity; the adapter to that seam is for the slice that stacks on main (status/UI-08.md).
//
// May import: the standard library and platform/clock.
//
// Must never: sign or make a key; accept an algorithm that is not the configured one; keep a token, a code or a secret after use; follow a redirect from the token endpoint; name a cause in an
// error; read the wall clock.
package oidc

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// Config is every setting of the provider. All are required; none has a default.
type Config struct {
	Issuer, ClientID, ClientSecret      string
	RedirectURI, AuthorizeURL, TokenURL string
	// ActionRedirectURI is where the provider returns the browser from a sign-in for an action (BeginAction). Optional: empty is RedirectURI. The enterprise registers both with the provider.
	ActionRedirectURI string
	Alg               string
	GroupsClaim       string
	TenantID          string
	Keys              []byte // the provider's public keys, a JWKS document
	MaxLifetime, Skew time.Duration
	PendingTTL        time.Duration
	MaxPending        int
	Timeout           time.Duration
	HTTP              *http.Client // the back channel; the console never follows a redirect on it
	Clock             clock.Clock
}

const (
	credentialCeiling = 900 * time.Second
	maxTokenResponse  = 64 << 10
	maxLoginID        = 64
	maxState          = 128
	maxCode           = 2048
)

type pending struct {
	state, nonce, verifier string
	created                time.Time
	action                 bool   // a sign-in for one exact action (BeginAction), which only CompleteAction finishes
	approval               bool   // the action is an approver's answer (BeginApproval): the provider must also give the approver token
	redirect               string // the address this sign-in was begun with: the token exchange names the same one
}

// Client runs sign-ins. It is safe for concurrent use.
type Client struct {
	cfg Config
	v   *Verifier
	hc  *http.Client

	mu sync.Mutex
	p  map[string]*pending
}

// New refuses a configuration with a value missing or out of relation, and keys that do not fit the algorithm.
func New(c Config) (*Client, error) {
	switch {
	case c.Issuer == "" || c.ClientID == "" || c.ClientSecret == "" || c.RedirectURI == "" || c.AuthorizeURL == "" || c.TokenURL == "" || c.GroupsClaim == "" || c.TenantID == "":
		return nil, errors.New("oidc: the issuer, the client, its secret, the three addresses, the groups claim and the tenant are all required")
	case c.Alg != "ES256" && c.Alg != "RS256":
		return nil, errors.New("oidc: the algorithm is ES256 or RS256")
	case c.Clock == nil || c.HTTP == nil:
		return nil, errors.New("oidc: a clock and an HTTP client are required")
	case c.MaxLifetime <= 0 || c.MaxLifetime > credentialCeiling:
		return nil, errors.New("oidc: the credential lifetime is positive and at most 15 minutes")
	case c.Skew < 0 || c.Skew >= c.MaxLifetime:
		return nil, errors.New("oidc: the skew is below the credential lifetime")
	case c.PendingTTL <= 0 || c.MaxPending <= 0 || c.Timeout <= 0:
		return nil, errors.New("oidc: the pending lifetime, its bound and the timeout are required")
	}
	for _, a := range []string{c.AuthorizeURL, c.TokenURL, c.RedirectURI, c.Issuer, c.ActionRedirectURI} {
		if a == "" && a == c.ActionRedirectURI {
			continue
		}
		u, err := url.Parse(a)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
			return nil, errors.New("oidc: an address is not absolute")
		}
	}
	v, err := NewVerifier(VerifierConfig{Issuer: c.Issuer, ClientID: c.ClientID, Alg: c.Alg, GroupsClaim: c.GroupsClaim, Keys: c.Keys, MaxLifetime: c.MaxLifetime, Skew: c.Skew, Clock: c.Clock})
	if err != nil {
		return nil, err
	}
	hc := *c.HTTP
	hc.Timeout = c.Timeout
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{cfg: c, v: v, hc: &hc, p: map[string]*pending{}}, nil
}

func random() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// Pending is the number of sign-ins begun and not completed.
func (c *Client) Pending() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.p)
}

// Begin starts a sign-in: it returns the reference the login cookie carries and the address of the provider's authorisation endpoint to send the browser to.
func (c *Client) Begin() (loginID, redirect string, err error) {
	return c.begin("", false, false)
}

var actionNonceRe = regexp.MustCompile(`\Asha256:[0-9a-f]{64}\z`)

// BeginAction starts a sign-in for ONE exact action (A2021): the nonce sent to the provider is the action's hash, which the provider echoes in the ID token it signs, so the token is for this
// action and no other. A raise or a release asks for a fresh login (`prompt=login`, `max_age=0`); any other action asks for none (`prompt=none`: the provider answers from the login it holds, or
// refuses). What the token then says of freshness is only its signed `auth_time` (VerifyIDToken); this request is a request and is trusted for nothing.
func (c *Client) BeginAction(actionHash string, fresh bool) (actionID, redirect string, err error) {
	if !actionNonceRe.MatchString(actionHash) {
		return "", "", errors.New("oidc: the action's hash is not a sha256")
	}
	return c.begin(actionHash, true, fresh)
}

// ApprovalBinding is what the approver was shown, told to the identity provider with the step-up request so that the approver token it signs is for this packet and no other (A2305): the hash
// of the stored approval packet, the confirmation request's binding hash and the decision. The console reads all three from the stored request; none is the person's input.
type ApprovalBinding struct {
	PacketHash, BindingHash, DecisionID string
}

var decisionRe = regexp.MustCompile(`\Adec_[0-9A-Za-z]{1,32}\z`)

// BeginApproval starts the sign-in of an approver's answer (A2305): always a fresh login (`prompt=login`, `max_age=0`), the nonce is the answer's action hash as for any action, and the three members
// of the binding go to the provider as `packet_hash`, `binding_hash` and `decision_id`, so that the approver token the provider signs afterwards names the packet the person saw. The provider
// is the enterprise's: Noema is not an identity provider and signs nothing. What the token says is checked only by Trust.
func (c *Client) BeginApproval(actionHash string, b ApprovalBinding) (actionID, redirect string, err error) {
	if !actionNonceRe.MatchString(actionHash) {
		return "", "", errors.New("oidc: the action's hash is not a sha256")
	}
	if !actionNonceRe.MatchString(b.PacketHash) || !actionNonceRe.MatchString(b.BindingHash) || !decisionRe.MatchString(b.DecisionID) {
		return "", "", errors.New("oidc: the packet, the binding and the decision are each required in their own form")
	}
	return c.beginWith(actionHash, true, true, &b)
}

func (c *Client) begin(fixedNonce string, action, fresh bool) (loginID, redirect string, err error) {
	return c.beginWith(fixedNonce, action, fresh, nil)
}

func (c *Client) beginWith(fixedNonce string, action, fresh bool, bound *ApprovalBinding) (loginID, redirect string, err error) {
	var id, state, nonce, verifier string
	for _, dst := range []*string{&id, &state, &nonce, &verifier} {
		if *dst, err = random(); err != nil {
			return "", "", errors.New("oidc: no randomness")
		}
	}
	redirectURI := c.cfg.RedirectURI
	if action {
		nonce = fixedNonce
		if c.cfg.ActionRedirectURI != "" {
			redirectURI = c.cfg.ActionRedirectURI
		}
	}
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"response_type": {"code"}, "client_id": {c.cfg.ClientID}, "redirect_uri": {redirectURI}, "scope": {"openid"}, "state": {state}, "nonce": {nonce},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
	}
	if bound != nil {
		q.Set("packet_hash", bound.PacketHash)
		q.Set("binding_hash", bound.BindingHash)
		q.Set("decision_id", bound.DecisionID)
	}
	if action && bound == nil {
		q.Set("action_hash", nonce) // the hash trust/operator will recompute: the provider signs an operator token for exactly this action (EXE-12, A2165)
	}
	if action && fresh {
		q.Set("prompt", "login")
		q.Set("max_age", "0")
	} else if action {
		q.Set("prompt", "none")
	}
	now := c.cfg.Clock.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, p := range c.p {
		if now.Before(p.created) || now.Sub(p.created) > c.cfg.PendingTTL {
			delete(c.p, k)
		}
	}
	// Each kind of sign-in has its own bound (MaxPending) and evicts only its own oldest: anonymous sign-ins can never push out a pending action sign-in, and an action never takes an anonymous one's place (REQ-SEC-001).
	for {
		var oldest string
		var at time.Time
		n := 0
		for k, p := range c.p {
			if p.action != action {
				continue
			}
			n++
			if oldest == "" || p.created.Before(at) {
				oldest, at = k, p.created
			}
		}
		if n < c.cfg.MaxPending {
			break
		}
		delete(c.p, oldest)
	}
	c.p[id] = &pending{state: state, nonce: nonce, verifier: verifier, created: now, action: action, approval: bound != nil, redirect: redirectURI}
	sep := "?"
	if strings.Contains(c.cfg.AuthorizeURL, "?") {
		sep = "&"
	}
	return id, c.cfg.AuthorizeURL + sep + q.Encode(), nil
}

// Complete finishes a sign-in: the login reference from the cookie, and the state and the code from the provider's redirect. The pending sign-in is spent first, whatever follows.
func (c *Client) Complete(ctx context.Context, loginID, state, code string) (Identity, error) {
	_, _, _, _, id, err := c.complete(ctx, loginID, state, code, false)
	return id, err
}

// Completed is a finished sign-in for an action: the ID token to forward to the process that owns the action (the console keeps it only until then) and what it verified.
type Completed struct {
	Token string
	// OperatorToken is the token the provider signed for this exact action (BeginAction): the console forwards it once to the ops process, which checks it (EXE-12, A2165) and never reads it. It is empty
	// for an approver's answer, which carries Approval and Session instead.
	OperatorToken string
	Identity      Identity
	// Approval is the approver token the provider signed for an approver's answer (BeginApproval): an opaque string the console never reads or checks, and sends to the core in its own header. It is empty for
	// every other action. The ID token above is never an approver token and never an identity for the core.
	Approval string
	// Session is the token the provider signed at the same step-up for the core's edge (the SYNTHETIC bench's identity provider, A2305): the approver's session, which the core's route takes the approver from
	// (INV-12). An opaque string the console never reads or checks, sent to the core once with the approval token and never kept. It is empty for every other action. The ID token above is never a session.
	Session string
}

// CompleteAction finishes the sign-in begun by BeginAction. Like Complete it spends the pending sign-in first, whatever follows; a sign-in begun for a login is never an action's and the other
// way round. The token is verified against the action's hash as its nonce.
func (c *Client) CompleteAction(ctx context.Context, actionID, state, code string) (Completed, error) {
	tok, op, approval, session, id, err := c.complete(ctx, actionID, state, code, true)
	if err != nil {
		return Completed{}, err
	}
	return Completed{Token: tok, OperatorToken: op, Identity: id, Approval: approval, Session: session}, nil
}

func (c *Client) complete(ctx context.Context, loginID, state, code string, action bool) (string, string, string, string, Identity, error) {
	if loginID == "" || len(loginID) > maxLoginID || len(state) > maxState || len(code) > maxCode {
		return "", "", "", "", Identity{}, refuse(ReasonInput)
	}
	c.mu.Lock()
	p, ok := c.p[loginID]
	delete(c.p, loginID)
	c.mu.Unlock()
	if !ok || p.action != action {
		return "", "", "", "", Identity{}, refuse(ReasonLogin)
	}
	now := c.cfg.Clock.Now()
	if now.Before(p.created) || now.Sub(p.created) > c.cfg.PendingTTL {
		return "", "", "", "", Identity{}, refuse(ReasonExpired)
	}
	if state == "" || code == "" || !constEq(state, p.state) {
		return "", "", "", "", Identity{}, refuse(ReasonState)
	}
	if ctx == nil || ctx.Err() != nil {
		return "", "", "", "", Identity{}, refuse(ReasonExchange)
	}
	token, operatorToken, approval, sess, err := c.exchange(ctx, code, p.verifier, p.redirect)
	if err != nil {
		return "", "", "", "", Identity{}, err
	}
	id, err := c.VerifyIDToken(token, p.nonce)
	if err != nil {
		return "", "", "", "", Identity{}, err
	}
	if p.approval && (approval == "" || sess == "") { // the step-up was asked for and the provider did not give the approver token and the session token: nothing is sent on
		return "", "", "", "", Identity{}, refuse(ReasonExchange)
	}
	if !p.approval {
		approval, sess = "", "" // only an approver's answer carries them
	}
	return token, operatorToken, approval, sess, id, nil
}

func constEq(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var d byte
	for i := 0; i < len(a); i++ {
		d |= a[i] ^ b[i]
	}
	return d == 0
}

// exchange trades the code for the ID token on the back channel. The access token in the answer is not read into any field, and the body is bounded.
func (c *Client) exchange(ctx context.Context, code, verifier, redirectURI string) (idToken, operatorToken, approvalToken, sessionToken string, err error) {
	ctx, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
	defer cancel()
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirectURI}, "code_verifier": {verifier}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", "", "", refuse(ReasonExchange)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.SetBasicAuth(url.QueryEscape(c.cfg.ClientID), url.QueryEscape(c.cfg.ClientSecret))
	res, err := c.hc.Do(req)
	if err != nil {
		return "", "", "", "", refuse(ReasonExchange)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return "", "", "", "", refuse(ReasonExchange)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxTokenResponse+1))
	if err != nil || len(body) > maxTokenResponse {
		return "", "", "", "", refuse(ReasonExchange)
	}
	var out struct {
		IDToken       string `json:"id_token"`
		OperatorToken string `json:"operator_token"`
		ApprovalToken string `json:"approval_token"`
		SessionToken  string `json:"session_token"`
	}
	if json.Unmarshal(body, &out) != nil || out.IDToken == "" || len(out.OperatorToken) > maxToken || len(out.ApprovalToken) > maxToken || len(out.SessionToken) > maxToken {
		return "", "", "", "", refuse(ReasonExchange)
	}
	return out.IDToken, out.OperatorToken, out.ApprovalToken, out.SessionToken, nil
}
