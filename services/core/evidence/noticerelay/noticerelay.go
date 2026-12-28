// Package noticerelay is the client that pulls verified deliveries from the relay an enterprise's signed notices arrive at (OUT-04; REQ-API-008; DEC-2026-10-16 E6; INV-19, INV-20). The core dials the relay
// and the relay never reaches the core, so no inbound route exists. The relay checked each delivery's signature and age before it stored it; this client checks the form and the size of the answer and the
// hash of each body, and reads nothing out of a body.
//
// May import: the standard library. Must never: follow a redirect, use a proxy of the environment, retry, or put a body, a token or an address in an error.
package noticerelay

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var (
	// ErrConfig: a setting is missing or cannot be used. There is no default for a bound.
	ErrConfig = errors.New("noticerelay: an address with a host, a token, a timeout, a page size and a size bound are required")
	// ErrUnavailable: the relay gave no usable answer. Nothing was taken.
	ErrUnavailable = errors.New("noticerelay: the relay gave no answer")
	// ErrRefused: the relay refused the credential.
	ErrRefused = errors.New("noticerelay: the relay refused the credential")
	// ErrTooLarge: the answer is over the configured bound; it was not read to its end.
	ErrTooLarge = errors.New("noticerelay: the relay's answer is over the size bound")
	// ErrAnswer: the answer is not in the relay's form. Nothing of it was taken.
	ErrAnswer = errors.New("noticerelay: the relay's answer is not in its form")
)

// Config is the client's settings; every one comes from the deployment (AGENT-16).
type Config struct {
	URL      string
	Token    string
	Timeout  time.Duration
	Page     int   // deliveries asked for at once
	MaxBytes int64 // of one answer
}

// Delivery is one stored delivery: its place in the relay's order, the id it was sent under and the exact bytes that were signed.
type Delivery struct {
	Seq  int64
	ID   string
	Body []byte
	Hash string // "sha256:" and 64 hexadecimal digits, of Body
}

// Client pulls pages of deliveries.
type Client struct {
	cfg  Config
	base *url.URL
	http *http.Client
}

// New checks the settings. Nothing is dialled.
func New(cfg Config) (*Client, error) {
	u, err := url.Parse(cfg.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, ErrConfig
	}
	if cfg.Token == "" || strings.ContainsAny(cfg.Token, " \t\r\n") || cfg.Timeout <= 0 || cfg.Page < 1 || cfg.MaxBytes < 1 {
		return nil, ErrConfig
	}
	t := &http.Transport{DisableKeepAlives: true, ResponseHeaderTimeout: cfg.Timeout}
	return &Client{cfg: cfg, base: u, http: &http.Client{Transport: t, Timeout: cfg.Timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// Page is how many deliveries Pull may be asked for.
func (c *Client) Page() int { return c.cfg.Page }

type wireDelivery struct {
	Seq  int64  `json:"seq"`
	ID   string `json:"id"`
	Hash string `json:"body_sha256"`
	Body string `json:"body"`
}

// Pull returns the deliveries after the place given, in order, at most limit. It is a read: the relay keeps what it gave, so a caller that stops half way asks again.
func (c *Client) Pull(ctx context.Context, after int64, limit int) ([]Delivery, error) {
	if after < 0 || limit < 1 || limit > c.cfg.Page {
		return nil, ErrConfig
	}
	q := url.Values{"after": {strconv.FormatInt(after, 10)}, "limit": {strconv.Itoa(limit)}}
	target := *c.base
	target.Path, target.RawQuery = strings.TrimRight(target.Path, "/")+"/v1/deliveries", q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, ErrUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.Token)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer func() { _ = resp.Body.Close() }() // a read: a failed close changes nothing
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, ErrRefused
	default:
		return nil, ErrUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, c.cfg.MaxBytes+1))
	if err != nil {
		return nil, ErrUnavailable
	}
	if int64(len(raw)) > c.cfg.MaxBytes {
		return nil, ErrTooLarge
	}
	return deliveries(raw, after, limit)
}

// deliveries reads the answer: in order, each after the one before, each body with the hash the relay stored for it. One that is not makes the whole answer unusable.
func deliveries(raw []byte, after int64, limit int) ([]Delivery, error) {
	var doc struct {
		Deliveries []wireDelivery `json:"deliveries"`
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if err := d.Decode(&doc); err != nil || doc.Deliveries == nil || len(doc.Deliveries) > limit {
		return nil, ErrAnswer
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return nil, ErrAnswer
	}
	out := make([]Delivery, 0, len(doc.Deliveries))
	for _, w := range doc.Deliveries {
		body, err := base64.StdEncoding.DecodeString(w.Body)
		sum := sha256.Sum256(body)
		hash := hex.EncodeToString(sum[:])
		if err != nil || w.Seq <= after || w.ID == "" || strings.TrimPrefix(w.Hash, "sha256:") != hash {
			return nil, ErrAnswer
		}
		after = w.Seq
		out = append(out, Delivery{Seq: w.Seq, ID: w.ID, Body: body, Hash: "sha256:" + hash})
	}
	return out, nil
}
