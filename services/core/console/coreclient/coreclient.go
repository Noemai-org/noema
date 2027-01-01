// Package coreclient sends an approver's answer to the core's confirmation route (UI-08 slice 4; REQ-TRU-009, REQ-SEC-001; INV-12, INV-25, INV-07; AGENT-07, AGENT-13; A1901 item 4, A1905, A2022, A2305).
//
// The answer is the existing route `POST /v1/confirmations/{id}` with TWO credentials the identity provider signed at the approver's fresh step-up sign-in (A2305; the Founder's wave of 27 Dec 2026, IO item 3):
// the SESSION token, in `Authorization: Bearer`, which the core's edge takes the approver's identity from (INV-12), and the approval token, bound to the packet the approver was shown, in the header
// `X-Noema-Approval-Token`, which Trust alone verifies. In the SYNTHETIC bench the bench's identity provider signs both; a production deployment's keys and provider stay separate and the core is unchanged.
// Noema is not an identity provider: this package signs nothing and issues nothing. The provider's ID token is never sent, and nothing else is sent as an identity: no cookie, no tenant, no role. The body
// carries only the request and the answer. The call is made once: a timeout, a 5xx, an answer that is not the route's own 202 or an unreadable one is "could not confirm" (an error), never a record and never
// a refusal, and the caller never sends the same tokens again. Neither token is logged or returned.
//
// May import: the standard library only.
//
// Must never: sign; follow a redirect; trust a certificate that is not the core's own; log or return a token, a request ID or a person in an error; send a cookie or an identity of its own.
package coreclient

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
)

// Answer is what the core said to the answer, when it said something clear. Recorded is true only for the route's own 202. Code is empty when recorded and otherwise one word of
// console-action-result.v1: NOT_ELIGIBLE, ANSWERED_BEFORE, REQUEST_EXPIRED, NOT_WAITING or NOT_PERMITTED (EVIDENCE_REQUIRED stays in the contract and is no longer given by this client).
type Answer struct {
	Recorded bool
	Code     string
}

// Config is every part of the client. BaseURL is https://host[:port] with no path; Roots are the core's own certificate authorities.
type Config struct {
	BaseURL string
	Roots   *x509.CertPool
	Timeout time.Duration
}

// Client posts answers.
type Client struct {
	base    string
	http    *http.Client
	timeout time.Duration
}

// ErrNotConfirmed is the one error of a call whose result is not clear. It names no token, request or person.
var ErrNotConfirmed = errors.New("coreclient: the core did not give a clear answer")

var (
	requestRe = regexp.MustCompile(`\Acfr_[0-9A-Za-z]{2,32}\z`)
	// tokenRe is one compact token: three parts of base64url characters. It keeps a line break, a space or another header's text out of a header the client did not make.
	tokenRe = regexp.MustCompile(`\A[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\z`)
)

const (
	maxBody  = 16 << 10
	maxToken = 16 << 10
)

// New refuses a configuration with a part missing or a base that is not a bare https origin.
func New(c Config) (*Client, error) {
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Scheme != "https" || u.Host == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.User != nil || u.Fragment != "" {
		return nil, errors.New("coreclient: the core's address is https://host[:port] and nothing more")
	}
	if c.Roots == nil || c.Timeout <= 0 {
		return nil, errors.New("coreclient: the core's roots and a timeout are required")
	}
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: c.Roots, MinVersion: tls.VersionTLS12}, DisableKeepAlives: true, Proxy: nil}
	return &Client{base: u.Scheme + "://" + u.Host, timeout: c.Timeout,
		http: &http.Client{Transport: tr, Timeout: c.Timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// Answer sends one answer. response is ACCEPT or DECLINE; sessionToken is the session token the identity provider signed at the same step-up for the core's edge; approvalToken is the token the identity provider signed for this request's packet. The request, the answer and the token's form are checked
// before anything is sent.
func (c *Client) Answer(ctx context.Context, sessionToken, approvalToken, requestID, response string) (Answer, error) {
	if len(sessionToken) > maxToken || !tokenRe.MatchString(sessionToken) || len(approvalToken) > maxToken || !tokenRe.MatchString(approvalToken) || !requestRe.MatchString(requestID) || (response != "ACCEPT" && response != "DECLINE") {
		return Answer{}, ErrNotConfirmed
	}
	body, err := json.Marshal(map[string]string{"request_id": requestID, "response": response})
	if err != nil {
		return Answer{}, ErrNotConfirmed
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1/confirmations/"+requestID, bytes.NewReader(body))
	if err != nil {
		return Answer{}, ErrNotConfirmed
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+sessionToken)
	req.Header.Set("X-Noema-Approval-Token", approvalToken)
	res, err := c.http.Do(req)
	if err != nil {
		return Answer{}, ErrNotConfirmed
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return Answer{}, ErrNotConfirmed
	}
	switch res.StatusCode {
	case http.StatusAccepted:
		return Answer{Recorded: true}, nil
	case http.StatusForbidden:
		return Answer{Code: "NOT_ELIGIBLE"}, nil
	case http.StatusNotFound:
		return Answer{Code: "NOT_WAITING"}, nil
	case http.StatusUnauthorized, http.StatusBadRequest:
		return Answer{Code: "NOT_PERMITTED"}, nil
	case http.StatusConflict:
		var env struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &env) != nil {
			return Answer{}, ErrNotConfirmed
		}
		switch env.Error.Code {
		case "CONFIRMATION_EXPIRED":
			return Answer{Code: "REQUEST_EXPIRED"}, nil
		case "IDEMPOTENCY_CONFLICT":
			return Answer{Code: "ANSWERED_BEFORE"}, nil
		}
		return Answer{Code: "NOT_WAITING"}, nil
	}
	return Answer{}, ErrNotConfirmed
}
