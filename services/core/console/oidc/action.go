package oidc

// UI-08 slice 3 (REQ-SEC-001, INV-12, INV-16; A1905, A2021, A2022; design note 6.3): an action's token. The console does not make a token and does not sign one (it could not: it holds no key). It asks
// the enterprise's identity provider, silently (prompt=none) for the person who is signed in, for a token that names ONE exact action (RFC 9396 authorization_details carries the action and its
// hash), and forwards what the provider issues to the process that owns the write. That process verifies it and takes the person from it.
//
// Each request is its own pending item with its own state, nonce and verifier, kept in the same bounded store as the sign-ins and spent by the first call to CompleteAction, right or wrong. The ID token
// that comes back is verified exactly as a sign-in's is, so the caller can compare its subject with the session's. The token the provider issues is returned once and kept nowhere.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"
)

const (
	maxDetails       = 2048
	maxOperatorToken = 4096
	detailsType      = "operator_action"
)

var detailsHashRe = regexp.MustCompile(`\Asha256:[0-9a-f]{64}\z`)

// BeginAction starts a silent request for a token that names one action. details is the RFC 9396 authorization_details value: a JSON array of one object of type operator_action that carries the
// action's hash. It returns the state the provider will give back and the address to send the browser to.
func (c *Client) BeginAction(details string) (state, redirect string, err error) {
	var arr []map[string]any
	if len(details) == 0 || len(details) > maxDetails || json.Unmarshal([]byte(details), &arr) != nil || len(arr) != 1 {
		return "", "", errors.New("oidc: the action's details are not valid")
	}
	if t, _ := arr[0]["type"].(string); t != detailsType {
		return "", "", errors.New("oidc: the action's details are not valid")
	}
	if h, _ := arr[0]["action_hash"].(string); !detailsHashRe.MatchString(h) {
		return "", "", errors.New("oidc: the action's details are not valid")
	}
	var nonce, verifier string
	for _, dst := range []*string{&state, &nonce, &verifier} {
		if *dst, err = random(); err != nil {
			return "", "", errors.New("oidc: no randomness")
		}
	}
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"response_type": {"code"}, "client_id": {c.cfg.ClientID}, "redirect_uri": {c.cfg.ActionRedirectURI}, "scope": {"openid"}, "state": {state}, "nonce": {nonce}, "prompt": {"none"},
		"authorization_details": {details}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sweepLocked()
	c.p[state] = &pending{state: state, nonce: nonce, verifier: verifier, created: c.cfg.Clock.Now(), action: true}
	sep := "?"
	if strings.Contains(c.cfg.AuthorizeURL, "?") {
		sep = "&"
	}
	return state, c.cfg.AuthorizeURL + sep + q.Encode(), nil
}

// CompleteAction finishes an action's request: the state and the code from the provider's redirect. The pending request is spent first, whatever follows. It returns the person the provider
// verified, as a sign-in does, and the token the provider issued for the action, to be forwarded once and dropped.
func (c *Client) CompleteAction(ctx context.Context, state, code string) (Identity, string, error) {
	if state == "" || len(state) > maxState || len(code) > maxCode {
		return Identity{}, "", refuse(ReasonInput)
	}
	c.mu.Lock()
	p, ok := c.p[state]
	delete(c.p, state)
	c.mu.Unlock()
	if !ok || !p.action {
		return Identity{}, "", refuse(ReasonLogin)
	}
	now := c.cfg.Clock.Now()
	if now.Before(p.created) || now.Sub(p.created) > c.cfg.PendingTTL {
		return Identity{}, "", refuse(ReasonExpired)
	}
	if code == "" {
		return Identity{}, "", refuse(ReasonState) // the provider answered with an error, or with nothing
	}
	if ctx == nil || ctx.Err() != nil {
		return Identity{}, "", refuse(ReasonExchange)
	}
	idToken, access, err := c.exchange(ctx, code, p.verifier, c.cfg.ActionRedirectURI)
	if err != nil {
		return Identity{}, "", err
	}
	if access == "" || len(access) > maxOperatorToken {
		return Identity{}, "", refuse(ReasonExchange)
	}
	id, err := c.VerifyIDToken(idToken, p.nonce)
	if err != nil {
		return Identity{}, "", err
	}
	return id, access, nil
}

// PendingActions is the number of action requests begun and not completed.
func (c *Client) PendingActions() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, p := range c.p {
		if p.action {
			n++
		}
	}
	return n
}
