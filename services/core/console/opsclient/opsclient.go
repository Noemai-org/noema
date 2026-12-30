// Package opsclient is the console's one way to write: a client of the ops process over mutual TLS (UI-08 slice 2; REQ-SEC-004, REQ-SEC-006, REQ-TRU-017; INV-12, INV-16; A2021, A2023, A2025;
// design note 3 and 6.4).
//
// The console holds no Noema signing key, writes nothing to the database and reaches no connector. When a person's action is to be made it sends the PERSON'S OWN token (the ID token of the
// enterprise's identity provider, bound to that exact action) and the action's one-time ID to the process that owns the action, and takes the answer from a closed set. Its TLS client certificate
// says only which backend is calling; the ops process takes the person from the token. The client never retries a write (a second call would be a second action: the one-time ID is spent by the
// first), never follows a redirect, bounds every answer, and names a tenant only in the path, which is the console's own.
//
// May import: the standard library, internal/contracts, platform/opsview and platform/operatoraction.
//
// Must never: sign; keep a token after the call; retry; put a tenant, a person or a token in a body; read a reason of the ops process into anything a person sees (it reads the code only).
package opsclient

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/operatoraction"
	"github.com/Noemai-org/noema/services/core/platform/opsview"
)

// Config is every part of the client. All are required; none has a default.
type Config struct {
	BaseURL  string // https://host:port of the ops listener
	TenantID string // the console's own tenant (one console serves one tenant, A2028)
	Roots    *x509.CertPool
	Cert     tls.Certificate // the console's client certificate: the backend's transport identity, not a person's
	Timeout  time.Duration
	Clock    clock.Clock // the time certificates are checked at (INV-21); never the wall clock
}

// Client calls the ops process.
type Client struct {
	base   *url.URL
	tenant string
	hc     *http.Client
}

var (
	tenantRe   = regexp.MustCompile(`\Aten_[0-9A-Za-z]{2,32}\z`)
	scopeKeyRe = regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9_.-]{0,127}\z`)
	tokenRe    = regexp.MustCompile(`\A[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\z`)
)

const maxAnswer = 64 << 10

// ErrUnavailable is every answer that is not one of the closed set: no connection, a timeout, a status or a body nobody defined. It says nothing of what the ops process did: a write that gets
// this may have been made, and the caller says so and never resends it.
var ErrUnavailable = errors.New("opsclient: the ops process gave no usable answer")

// New refuses a configuration with a part missing.
func New(c Config) (*Client, error) {
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("opsclient: the address is https://host:port")
	}
	if !tenantRe.MatchString(c.TenantID) || c.Roots == nil || len(c.Cert.Certificate) == 0 || c.Timeout <= 0 || c.Clock == nil {
		return nil, errors.New("opsclient: a tenant, the ops CA, the console's certificate, a timeout and a clock are all required")
	}
	tr := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: c.Roots, Certificates: []tls.Certificate{c.Cert}, Time: c.Clock.Now}, DisableKeepAlives: true}
	hc := &http.Client{Transport: tr, Timeout: c.Timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &Client{base: &url.URL{Scheme: u.Scheme, Host: u.Host}, tenant: c.TenantID, hc: hc}, nil
}

func (c *Client) post(ctx context.Context, path string, body []byte, token string) (int, []byte, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base.String()+"/v1/ops/tenants/"+c.tenant+path, rd)
	if err != nil {
		return 0, nil, ErrUnavailable
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := c.hc.Do(req)
	if err != nil {
		return 0, nil, ErrUnavailable
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err != nil || len(b) > maxAnswer {
		return 0, nil, ErrUnavailable
	}
	return res.StatusCode, b, nil
}

func decodeStrict(b []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return ErrUnavailable
	}
	if _, err := dec.Token(); err != io.EOF {
		return ErrUnavailable
	}
	return nil
}

// refusalCodes is the closed set of codes a write route may refuse with.
var refusalCodes = map[string]bool{"NOT_PERMITTED": true, "CROSS_TENANT": true, "STEP_UP_REQUIRED": true, "STALE_VERSION": true, "KILL_SWITCH_ON": true, "GOVERNED_EVIDENCE_REQUIRED": true,
	"TOKEN_REPLAYED": true, "TOKEN_NOT_FOR_REQUEST": true, "UNCHANGED": true, "INVALID_CONFIG": true, "SEGMENT_UNSUPPORTED": true}

// refusalOf reads the refusal of a write route: a status the route uses and a code of the closed set. ok is false for anything else.
func refusalOf(status int, b []byte) (code string, ok bool) {
	switch status {
	case http.StatusUnauthorized:
		return "NOT_PERMITTED", true // the person's token was not accepted: the page says so in plain words and the ops process says no more
	case http.StatusForbidden, http.StatusConflict, http.StatusUnprocessableEntity:
	default:
		return "", false
	}
	var a opsview.Answer
	if decodeStrict(b, &a) != nil {
		return "", false
	}
	if a.Error == "forbidden" {
		return "NOT_PERMITTED", true
	}
	if a.Error != "refused" || !refusalCodes[a.Code] {
		return "", false
	}
	return a.Code, true
}

// ModeAnswer is the ops process's answer to one mode change.
type ModeAnswer struct {
	Applied       bool
	Version       int64
	Change        string
	EffectiveMode string
	CappedBy      []string
	RefusedCode   string // a code of the closed set when not applied
}

type modeApplied struct {
	ModeChange    string   `json:"mode_change"`
	Version       int64    `json:"version"`
	Change        string   `json:"change"`
	EffectiveMode string   `json:"effective_mode"`
	CappedBy      []string `json:"capped_by"`
}

// ModeChange sends one mode change with the operator token the identity provider signed for this exact change (the ops process's verifier checks it, EXE-12). It never retries.
func (c *Client) ModeChange(ctx context.Context, operatorToken string, req contracts.ModeChangeRequestV1) (ModeAnswer, error) {
	if !tokenRe.MatchString(operatorToken) {
		return ModeAnswer{}, ErrUnavailable
	}
	body, err := json.Marshal(req)
	if err != nil {
		return ModeAnswer{}, ErrUnavailable
	}
	status, b, err := c.post(ctx, "/modes", body, operatorToken)
	if err != nil {
		return ModeAnswer{}, err
	}
	if status == http.StatusOK {
		var a modeApplied
		if decodeStrict(b, &a) != nil || a.ModeChange != "applied" || a.Version < 1 || a.Change == "" || a.EffectiveMode == "" || a.CappedBy == nil {
			return ModeAnswer{}, ErrUnavailable
		}
		return ModeAnswer{Applied: true, Version: a.Version, Change: a.Change, EffectiveMode: a.EffectiveMode, CappedBy: a.CappedBy}, nil
	}
	code, ok := refusalOf(status, b)
	if !ok {
		return ModeAnswer{}, ErrUnavailable
	}
	return ModeAnswer{RefusedCode: code}, nil
}

// BrakeAnswer is the ops process's answer to one stop or release.
type BrakeAnswer struct {
	Applied     bool
	RefusedCode string
}

// Brake sends one stop (brake.engage) or one release (brake.clear) of the tenant's own switch (scope "tenant", no key) or of one scope. A stop is the certificate's and carries no token (a certificate
// alone may stop, A2165); a release carries the operator token the provider signed for this scope (EXE-12). It never retries.
func (c *Client) Brake(ctx context.Context, operatorToken string, kind operatoraction.Kind, scopeKind, scopeKey string) (BrakeAnswer, error) {
	if kind != operatoraction.BrakeEngage && kind != operatoraction.BrakeClear {
		return BrakeAnswer{}, ErrUnavailable
	}
	if kind == operatoraction.BrakeClear && !tokenRe.MatchString(operatorToken) {
		return BrakeAnswer{}, ErrUnavailable
	}
	if kind == operatoraction.BrakeEngage {
		operatorToken = "" // a stop is the certificate's: the person's token is never sent with it
	}
	suffix := map[operatoraction.Kind]string{operatoraction.BrakeEngage: "engage", operatoraction.BrakeClear: "clear"}[kind]
	var path string
	switch scopeKind {
	case "tenant":
		if scopeKey != "" {
			return BrakeAnswer{}, ErrUnavailable
		}
		path = "/kill-switch:" + map[string]string{"engage": "set", "clear": "clear"}[suffix]
	case "capability", "principal":
		if !scopeKeyRe.MatchString(scopeKey) {
			return BrakeAnswer{}, ErrUnavailable
		}
		path = "/brakes/" + scopeKind + "/" + url.PathEscape(scopeKey) + ":" + suffix
	default:
		return BrakeAnswer{}, ErrUnavailable
	}
	status, b, err := c.post(ctx, path, nil, operatorToken)
	if err != nil {
		return BrakeAnswer{}, err
	}
	if status == http.StatusOK {
		var a struct {
			KillSwitch *bool   `json:"kill_switch"`
			Scope      *string `json:"scope"`
		}
		if decodeStrict(b, &a) != nil || a.KillSwitch == nil || *a.KillSwitch != (kind == operatoraction.BrakeEngage) {
			return BrakeAnswer{}, ErrUnavailable
		}
		return BrakeAnswer{Applied: true}, nil
	}
	code, ok := refusalOf(status, b)
	if !ok {
		return BrakeAnswer{}, ErrUnavailable
	}
	return BrakeAnswer{RefusedCode: code}, nil
}

// Preview asks what a mode change would do. It is a read: the certificate alone, no token, and it writes nothing.
func (c *Client) Preview(ctx context.Context, req contracts.ModeChangeRequestV1) (opsview.ModePreview, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return opsview.ModePreview{}, ErrUnavailable
	}
	status, b, err := c.post(ctx, "/modes:preview", body, "")
	if err != nil || status != http.StatusOK {
		return opsview.ModePreview{}, ErrUnavailable
	}
	var p opsview.ModePreview
	if decodeStrict(b, &p) != nil || p.CappedBy == nil {
		return opsview.ModePreview{}, ErrUnavailable
	}
	if p.Refusal != nil && !refusalCodes[p.Refusal.Code] {
		return opsview.ModePreview{}, ErrUnavailable
	}
	return p, nil
}

// Facts reads the facts of every capability of the pack. It is a read.
func (c *Client) Facts(ctx context.Context) (opsview.FactsAnswer, error) {
	status, b, err := c.post(ctx, "/capabilities:facts", nil, "")
	if err != nil || status != http.StatusOK {
		return opsview.FactsAnswer{}, ErrUnavailable
	}
	var f opsview.FactsAnswer
	if decodeStrict(b, &f) != nil || f.Capabilities == nil {
		return opsview.FactsAnswer{}, ErrUnavailable
	}
	return f, nil
}

var handoffRefRe = regexp.MustCompile(`\Ahof_[0-9A-Za-z]{2,32}\z`)

var operatorRe = regexp.MustCompile(`\Aoperator:[A-Za-z0-9][A-Za-z0-9_.-]{0,63}\z`)

// HandoffAnswer is the ops process's answer to the opening of one handoff (EXE-18, UI-08 slice 3). When it is opened, Ref is the handoff as the Record knows it (one handoff is made of the decisions of one
// matter for one reason, so any of their references opens it), By is who opened it first ("operator:<sub>", never shown unmasked) and First is false when an earlier request had already opened it: nothing
// was written then and the opening is the first one's.
type HandoffAnswer struct {
	Opened      bool
	Ref         string
	By          string
	At          time.Time
	First       bool
	RefusedCode string // a code of the closed set when not opened
}

// handoffRefusalCodes are the codes the open route may refuse with, beside the common ones of the closed set above.
var handoffRefusalCodes = map[string]bool{"HANDOFF_IN_SHADOW": true, "HANDOFF_NOT_OPENABLE": true}

// OpenHandoff sends the opening of one handoff with the operator token the identity provider signed for this tenant and this handoff (trust/operator.OpenActionHash). The ops process verifies it, spends
// its once-only ID in the transaction that opens the handoff, and opens it once. It never retries.
func (c *Client) OpenHandoff(ctx context.Context, operatorToken, handoffRef string) (HandoffAnswer, error) {
	if !tokenRe.MatchString(operatorToken) || !handoffRefRe.MatchString(handoffRef) {
		return HandoffAnswer{}, ErrUnavailable
	}
	status, b, err := c.post(ctx, "/handoffs/"+handoffRef+"/open", nil, operatorToken)
	if err != nil {
		return HandoffAnswer{}, err
	}
	if status == http.StatusOK {
		var a struct {
			Handoff    string `json:"handoff"`
			HandoffRef string `json:"handoff_ref"`
			OpenedBy   string `json:"opened_by"`
			OpenedAt   string `json:"opened_at"`
			First      *bool  `json:"first"`
		}
		if decodeStrict(b, &a) != nil || a.Handoff != "opened" || !handoffRefRe.MatchString(a.HandoffRef) || !operatorRe.MatchString(a.OpenedBy) || a.First == nil {
			return HandoffAnswer{}, ErrUnavailable
		}
		at, err := time.Parse(time.RFC3339Nano, a.OpenedAt)
		if err != nil {
			return HandoffAnswer{}, ErrUnavailable
		}
		return HandoffAnswer{Opened: true, Ref: a.HandoffRef, By: a.OpenedBy, At: at.UTC(), First: *a.First}, nil
	}
	if status == http.StatusNotFound {
		var a opsview.Answer
		if decodeStrict(b, &a) != nil || a.Error != "not_found" {
			return HandoffAnswer{}, ErrUnavailable
		}
		return HandoffAnswer{RefusedCode: "NOT_FOUND"}, nil
	}
	if status == http.StatusConflict {
		var a opsview.Answer
		if decodeStrict(b, &a) == nil && a.Error == "refused" && handoffRefusalCodes[a.Code] {
			return HandoffAnswer{RefusedCode: a.Code}, nil
		}
	}
	code, ok := refusalOf(status, b)
	if !ok {
		return HandoffAnswer{}, ErrUnavailable
	}
	return HandoffAnswer{RefusedCode: code}, nil
}

// HeldRequest is one decision on a held action: the action, the version of the hold the person was shown, the decision (OVERRIDE, REFUSE, RECHECK or RECORD_OUTCOME), the person's own words (none for a re-check)
// and, for a recorded outcome only, what they say they saw (HAPPENED or DID_NOT_HAPPEN).
type HeldRequest struct {
	Ref, Version, Decision, Reason, Observed string
}

// HeldAnswer is the ops process's answer to one decision. FreshDecision is true for an override: the hold was released to Trust, which decides afresh, and nothing was sent.
type HeldAnswer struct {
	Decided       bool
	Decision      string
	DecidedAt     time.Time
	FreshDecision bool
	RefusedCode   string // a code of the closed set when not decided
}

var (
	heldRefRe     = regexp.MustCompile(`\Ainv_[0-9A-Za-z]{2,32}\z`)
	heldVersionRe = regexp.MustCompile(`\Ah[a-z]{64}\z`)
	holdRefRe     = regexp.MustCompile(`\Ahld_[0-9A-Za-z]{2,32}\z`) // the answer names the hold the decision was recorded on, not the action
	eventRe       = regexp.MustCompile(`\A[a-z]{2,8}_[0-9A-Za-z]{2,40}\z`)
)

// heldRefusalCodes are the codes the hold route may refuse with, beside the common ones of the closed set above.
var heldRefusalCodes = map[string]bool{"STATE_CHANGED": true, "HOLD_EXPIRED": true, "ALREADY_DECIDED": true, "NOT_ALLOWED": true, "REASON_REFUSED": true}

func (r HeldRequest) valid() bool {
	if !heldRefRe.MatchString(r.Ref) || !heldVersionRe.MatchString(r.Version) {
		return false
	}
	switch r.Decision {
	case "OVERRIDE", "REFUSE", "RECHECK", "RECORD_OUTCOME":
	default:
		return false
	}
	return (r.Decision == "RECHECK") == (r.Reason == "") && (r.Decision == "RECORD_OUTCOME") == (r.Observed != "") && (r.Observed == "" || r.Observed == "HAPPENED" || r.Observed == "DID_NOT_HAPPEN")
}

// HeldDecide sends one decision on a held action with the operator token the identity provider signed for this tenant and this exact decision (trust/operator.HeldActionHash). The ops process verifies it,
// spends its once-only ID in the transaction that records the decision, and records it once. The body names no tenant, person or flag: the tenant is the path's and the person is the token's. It never retries.
func (c *Client) HeldDecide(ctx context.Context, operatorToken string, r HeldRequest) (HeldAnswer, error) {
	if !tokenRe.MatchString(operatorToken) || !r.valid() {
		return HeldAnswer{}, ErrUnavailable
	}
	body := struct {
		Version  string  `json:"hold_version"`
		Decision string  `json:"decision"`
		Reason   *string `json:"reason"`
		Observed *string `json:"observed"`
	}{Version: r.Version, Decision: r.Decision}
	if r.Reason != "" {
		body.Reason = &r.Reason
	}
	if r.Observed != "" {
		body.Observed = &r.Observed
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return HeldAnswer{}, ErrUnavailable
	}
	status, b, err := c.post(ctx, "/actions/"+r.Ref+"/hold-decision", raw, operatorToken)
	if err != nil {
		return HeldAnswer{}, err
	}
	switch status {
	case http.StatusOK:
		var a struct {
			Held          string `json:"held"`
			HoldRef       string `json:"hold_ref"`
			Decision      string `json:"decision"`
			EventID       string `json:"event_id"`
			DecidedAt     string `json:"decided_at"`
			FreshDecision *bool  `json:"fresh_decision"`
		}
		if decodeStrict(b, &a) != nil || a.Held != "decided" || !holdRefRe.MatchString(a.HoldRef) || a.Decision != r.Decision || !eventRe.MatchString(a.EventID) || a.FreshDecision == nil {
			return HeldAnswer{}, ErrUnavailable
		}
		at, err := time.Parse(time.RFC3339Nano, a.DecidedAt)
		if err != nil {
			return HeldAnswer{}, ErrUnavailable
		}
		return HeldAnswer{Decided: true, Decision: a.Decision, DecidedAt: at.UTC(), FreshDecision: *a.FreshDecision}, nil
	case http.StatusNotFound:
		var a opsview.Answer
		if decodeStrict(b, &a) != nil || a.Error != "not_found" {
			return HeldAnswer{}, ErrUnavailable
		}
		return HeldAnswer{RefusedCode: "NOT_HELD"}, nil
	case http.StatusForbidden, http.StatusConflict, http.StatusUnprocessableEntity:
		var a opsview.Answer
		if decodeStrict(b, &a) == nil && a.Error == "refused" && heldRefusalCodes[a.Code] && status != http.StatusForbidden {
			return HeldAnswer{RefusedCode: a.Code}, nil
		}
	}
	code, ok := refusalOf(status, b)
	if !ok {
		return HeldAnswer{}, ErrUnavailable
	}
	return HeldAnswer{RefusedCode: code}, nil
}
