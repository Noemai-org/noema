// Package forward is the console's one way to the control plane (cmd/ops): the person's own token, over mutual TLS (UI-08 slice 3; REQ-SEC-001, REQ-TRU-010; INV-12, INV-16, AGENT-13; A1905, A2021).
// The console writes nothing itself: it forwards the request to the process that owns the write, which verifies the token and takes the person from it, never from the console's certificate or from
// a header. This package has one call in this release, the opening of a handoff.
//
// What it sends is a POST to a path built from a tenant ID and a handoff reference that were each checked against their pattern, with the token in Authorization and no body. What it reads is a closed
// set: a success of exactly the members the control plane gives, or one of the refusals below. An answer that is anything else, a status or a code it does not know, a body that is too large, a
// timeout and a connection that fails are all Unavailable: never a success, and the cause is not shown (INV-16). Nothing of the control plane's own wording reaches the page.
//
// May import: the standard library.
//
// Must never: sign; build a token; send a body; send what is not a tenant, a handoff and a token of the shapes below; put a token, a path or the control plane's text in an error or a log.
package forward

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Reason is why the control plane did not open the handoff, from a closed set.
type Reason string

// The reasons. Each is the page's to put in plain words.
const (
	NotPermitted    Reason = "not_permitted"      // the token lacks the permission to open a handoff
	TokenUsed       Reason = "token_used"         // the token was spent by an earlier request
	TokenNotForThis Reason = "token_not_for_this" // an authentic token for another tenant or another action
	TokenInvalid    Reason = "token_invalid"      // not a token the control plane trusts, or one that has ended
	InShadow        Reason = "in_shadow"          // the handoff was decided in SHADOW: nothing was handed off
	NotOpenable     Reason = "not_openable"       // the decision names no mode in which a matter is handed off
	NotFound        Reason = "not_found"          // no such handoff for the tenant (another tenant's is the same)
	Unavailable     Reason = "unavailable"        // anything else, including a fault
)

// Refused is every failure of a call. It carries the closed reason and nothing of the answer.
type Refused struct{ Reason Reason }

func (e *Refused) Error() string {
	return "forward: the control plane did not open the handoff (" + string(e.Reason) + ")"
}

// Opening is the one opening of a handoff: who opened it first and when. First is false when an earlier request had opened it, and the facts are then the earlier one's.
type Opening struct {
	HandoffRef string
	OpenedBy   string // operator:<sub>, as the Record has it; the page never shows it unmasked
	OpenedAt   time.Time
	First      bool
}

// Config is what the client needs. All are required. HTTP carries the console's client certificate and the CA of the control plane.
type Config struct {
	BaseURL string // https://host[:port], no path
	HTTP    *http.Client
	Timeout time.Duration
}

// Ops is the control plane as the console reaches it.
type Ops struct {
	base string
	hc   *http.Client
}

// NewOps refuses a configuration with a value missing, an address that is not https or has a path.
func NewOps(c Config) (*Ops, error) {
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Scheme != "https" || u.Host == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.User != nil || c.HTTP == nil || c.Timeout <= 0 {
		return nil, errors.New("forward: an https address with no path, an HTTP client and a timeout are required")
	}
	hc := *c.HTTP
	hc.Timeout = c.Timeout
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Ops{base: u.Scheme + "://" + u.Host, hc: &hc}, nil
}

var (
	tenantRe = regexp.MustCompile(`\Aten_[0-9A-Za-z]{2,32}\z`)
	refRe    = regexp.MustCompile(`\Ahof_[0-9A-Za-z]{2,32}\z`)
	// tokenRe is the compact form of a signed token: three base64url parts. Nothing else can reach a header.
	tokenRe    = regexp.MustCompile(`\A[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\z`)
	operatorRe = regexp.MustCompile(`\Aoperator:[A-Za-z0-9][A-Za-z0-9_.-]{0,63}\z`)
)

const (
	maxAnswer = 4096
	maxToken  = 4096 // an operator token is a few hundred bytes; this bounds what may reach a header
)

type refusalAnswer struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

type openedAnswer struct {
	Handoff    string `json:"handoff"`
	HandoffRef string `json:"handoff_ref"`
	OpenedBy   string `json:"opened_by"`
	OpenedAt   string `json:"opened_at"`
	First      *bool  `json:"first"`
}

// OpenHandoff asks the control plane to open the handoff of the tenant with the person's token. The control plane verifies the token against this tenant and this handoff, spends its once-only
// id in the transaction that opens the handoff, and opens it once; a second request opens nothing and returns the first opening.
func (o *Ops) OpenHandoff(ctx context.Context, tenantID, handoffRef, bearer string) (Opening, error) {
	if !tenantRe.MatchString(tenantID) || !refRe.MatchString(handoffRef) || len(bearer) > maxToken || !tokenRe.MatchString(bearer) {
		return Opening{}, &Refused{Reason: Unavailable}
	}
	ctx, cancel := context.WithTimeout(ctx, o.hc.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.base+"/v1/ops/tenants/"+tenantID+"/handoffs/"+handoffRef+"/open", http.NoBody)
	if err != nil {
		return Opening{}, &Refused{Reason: Unavailable}
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set("Accept", "application/json")
	res, err := o.hc.Do(req)
	if err != nil {
		return Opening{}, &Refused{Reason: Unavailable}
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err != nil || len(body) > maxAnswer {
		return Opening{}, &Refused{Reason: Unavailable}
	}
	if res.StatusCode == http.StatusOK {
		return opened(body, handoffRef)
	}
	return Opening{}, &Refused{Reason: refusal(res.StatusCode, body)}
}

func strict(body []byte, into any) bool {
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.DisallowUnknownFields()
	if dec.Decode(into) != nil {
		return false
	}
	_, err := dec.Token()
	return errors.Is(err, io.EOF)
}

func opened(body []byte, _ string) (Opening, error) {
	var a openedAnswer
	if !strict(body, &a) || a.Handoff != "opened" || !refRe.MatchString(a.HandoffRef) || !operatorRe.MatchString(a.OpenedBy) || a.First == nil {
		return Opening{}, &Refused{Reason: Unavailable}
	}
	at, err := time.Parse(time.RFC3339Nano, a.OpenedAt)
	if err != nil {
		return Opening{}, &Refused{Reason: Unavailable}
	}
	return Opening{HandoffRef: a.HandoffRef, OpenedBy: a.OpenedBy, OpenedAt: at.UTC(), First: *a.First}, nil
}

// refusal reads the control plane's refusal against the closed set. The status and the code must agree; anything else is unavailable.
func refusal(status int, body []byte) Reason {
	var a struct {
		Error  string `json:"error"`
		Code   string `json:"code"`
		Reason string `json:"reason"`
	}
	if json.Unmarshal(body, &a) != nil {
		return Unavailable
	}
	switch {
	case status == http.StatusUnauthorized && a.Error == "not_authenticated":
		return TokenInvalid
	case status == http.StatusNotFound && a.Error == "not_found":
		return NotFound
	case a.Error != "refused":
		return Unavailable
	case status == http.StatusForbidden && a.Code == "NOT_PERMITTED":
		return NotPermitted
	case status == http.StatusForbidden && a.Code == "TOKEN_NOT_FOR_REQUEST":
		return TokenNotForThis
	case status == http.StatusConflict && a.Code == "TOKEN_REPLAYED":
		return TokenUsed
	case status == http.StatusConflict && a.Code == "HANDOFF_IN_SHADOW":
		return InShadow
	case status == http.StatusConflict && a.Code == "HANDOFF_NOT_OPENABLE":
		return NotOpenable
	}
	return Unavailable
}
