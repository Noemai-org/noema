// Package coreclient sends an approver's answer to the core's confirmation route (UI-08 slice 4; REQ-TRU-009, REQ-SEC-001; INV-12, INV-25, INV-07; AGENT-07, AGENT-13; A1901 item 4, A1905, A2022).
//
// The answer is the existing route `POST /v1/confirmations/{id}` with the approver's own sign-in as the bearer credential. The core takes the tenant, the person and the role from that credential and
// decides everything else (eligibility, the authority in force, the approval evidence, the expiry, first answer wins); the body carries only the request and the answer, and nothing in this package can name
// an identity. The call is made once: a timeout, a 5xx, an answer that is not the route's own 202 or an unreadable one is "could not confirm" (an error), never a record and never a refusal, and the
// caller never sends the same sign-in again.
//
// An ACCEPT needs approval evidence that a separate service of the enterprise supplies (A1810, TRU-15). This package sends one only when a supplier gives it; with none, the core refuses the ACCEPT and
// that refusal is told in plain words. A DECLINE needs no evidence.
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
// console-action-result.v1: NOT_ELIGIBLE, ANSWERED_BEFORE, REQUEST_EXPIRED, NOT_WAITING, NOT_PERMITTED or EVIDENCE_REQUIRED.
type Answer struct {
	Recorded bool
	Code     string
}

// EvidenceSupplier gives the approval evidence token for one ACCEPT of one packet, from the approver's own sign-in. It is the enterprise's approval service; none is built in.
type EvidenceSupplier func(ctx context.Context, idToken, requestID, packetHash string) (string, error)

// Config is every part of the client. BaseURL is https://host[:port] with no path; Roots are the core's own certificate authorities; Evidence is optional.
type Config struct {
	BaseURL  string
	Roots    *x509.CertPool
	Timeout  time.Duration
	Evidence EvidenceSupplier
}

// Client posts answers.
type Client struct {
	base    string
	http    *http.Client
	timeout time.Duration
	ev      EvidenceSupplier
}

// ErrNotConfirmed is the one error of a call whose result is not clear. It names no token, request or person.
var ErrNotConfirmed = errors.New("coreclient: the core did not give a clear answer")

var (
	requestRe = regexp.MustCompile(`\Acfr_[0-9A-Za-z]{2,32}\z`)
	hashRe    = regexp.MustCompile(`\Asha256:[0-9a-f]{64}\z`)
)

const maxBody = 16 << 10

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
	return &Client{base: u.Scheme + "://" + u.Host, timeout: c.Timeout, ev: c.Evidence,
		http: &http.Client{Transport: tr, Timeout: c.Timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// Answer sends one answer. response is ACCEPT or DECLINE. The request, the answer and the packet hash are checked before anything is sent.
func (c *Client) Answer(ctx context.Context, idToken, requestID, response, packetHash string) (Answer, error) {
	if idToken == "" || !requestRe.MatchString(requestID) || (response != "ACCEPT" && response != "DECLINE") || !hashRe.MatchString(packetHash) {
		return Answer{}, ErrNotConfirmed
	}
	evidence := ""
	if response == "ACCEPT" && c.ev != nil {
		e, err := c.ev(ctx, idToken, requestID, packetHash)
		if err != nil || e == "" {
			return Answer{Code: "EVIDENCE_REQUIRED"}, nil // nothing is sent without the evidence the supplier was asked for
		}
		evidence = e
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
	req.Header.Set("Authorization", "Bearer "+idToken)
	if evidence != "" {
		req.Header.Set("X-Noema-Approval-Token", evidence)
	}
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
