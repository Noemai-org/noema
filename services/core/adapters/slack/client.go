package slack

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

// client sends one request to the configured host and reads one bounded answer. It follows no redirect, uses no proxy of the environment and retries nothing.
type client struct {
	base *url.URL
	http *http.Client
	max  int64
}

func newClient(base *url.URL, timeout time.Duration, limit int64) *client {
	return &client{base: base, max: limit, http: &http.Client{Timeout: timeout, Transport: &http.Transport{Proxy: nil, TLSHandshakeTimeout: timeout, ResponseHeaderTimeout: timeout},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// Errors of the client. They hold no address, no answer text and no credential.
var (
	errLost   = errors.New("slack: the connection was lost")
	errAnswer = errors.New("slack: the answer cannot be used")
)

// credential reads a mounted credential file. A file that cannot be read, or whose content is not one printable word, sends nothing.
func credential(file string) (string, error) {
	raw, err := os.ReadFile(file)
	token := strings.TrimSpace(string(raw))
	if err != nil || token == "" || strings.ContainsFunc(token, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return "", fmt.Errorf("%w: a credential file cannot be used", connectorsdk.ErrNotSent)
	}
	return token, nil
}

// call sends a GET with query, or a POST with body, and returns the status and the answer.
func (c *client) call(ctx context.Context, tokenFile, method string, query url.Values, body []byte) (int, []byte, error) {
	token, err := credential(tokenFile)
	if err != nil {
		return 0, nil, err
	}
	u := *c.base
	u.Path += "/" + method
	u.RawQuery = query.Encode()
	verb := http.MethodGet
	if body != nil {
		verb = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, verb, u.String(), bytes.NewReader(body))
	if err != nil {
		return 0, nil, fmt.Errorf("%w: the request cannot be built", connectorsdk.ErrNotSent)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		connectorsdk.NoReplay(req) // one apply is one post on the wire (AGENT-08)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return 0, nil, transport(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, c.max+1))
	if err != nil {
		return 0, nil, transport(err)
	}
	if int64(len(raw)) > c.max {
		return res.StatusCode, nil, errAnswer
	}
	return res.StatusCode, raw, nil
}

// transport keeps what a lost request was and drops the library's text, which names the address.
func transport(err error) error {
	var ne net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
		return context.DeadlineExceeded
	}
	return errLost
}

// verdict is the part every answer of the API has. OK is a pointer: an answer without it is not an answer of the API.
type verdict struct {
	OK    *bool  `json:"ok"`
	Error string `json:"error"`
}

// get reads one method with a credential and decodes an answer that says ok. A refused credential is ErrNotAuthenticated.
func (c *client) get(ctx context.Context, tokenFile, method string, query url.Values, into any) error {
	status, raw, err := c.call(ctx, tokenFile, method, query, nil)
	if err != nil {
		return err
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return connectorsdk.ErrNotAuthenticated
	}
	var v verdict
	if status != http.StatusOK || json.Unmarshal(raw, &v) != nil || v.OK == nil {
		return errAnswer
	}
	if !*v.OK {
		if isCredential(v.Error) {
			return connectorsdk.ErrNotAuthenticated
		}
		return errAnswer
	}
	if json.Unmarshal(raw, into) != nil {
		return errAnswer
	}
	return nil
}
