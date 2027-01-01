package oidcidp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// Directory is the provider-specific part of the standing question (A1812): whether a person is active at the provider, in the tenant, now. It answers true or false, or an error when it could not tell; an
// error is never "active". It honours the context's deadline.
type Directory interface {
	Active(ctx context.Context, tenantID, subject string) (bool, error)
}

// maxAnswerBytes bounds what is read of one answer: an answer is three small members.
const maxAnswerBytes = 4096

// HTTPDirectory is the generic Directory: GET <base>/<subject>?tenant_id=<tenant> with the service credential as a bearer token, answered by 200 and application/json with exactly the members
// "sub" (the subject asked about), "tenant_id" (the tenant asked about) and "active" (a boolean). Anything else is an error: another status (a redirect is never followed), another content type, a body that is
// not that, an answer about someone else, an "active" that is missing or not a boolean, a body over four kilobytes.
type HTTPDirectory struct {
	base   string
	client *http.Client
	cred   func(context.Context) (string, error)
}

var _ Directory = (*HTTPDirectory)(nil)

// NewHTTPDirectory builds the directory. The base is https, or http for a loopback host only (the bench); it holds no user, query or fragment. client may be nil (a plain one); a copy of it is used with
// redirects turned off. cred supplies the service credential for each question: the credential is never kept here and never put in an error.
func NewHTTPDirectory(base string, client *http.Client, cred func(context.Context) (string, error)) (*HTTPDirectory, error) {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" || cred == nil {
		return nil, config("the directory address is not a plain address and a credential source")
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !loopback(u.Hostname()) {
			return nil, config("the directory address would send a credential in the clear")
		}
	default:
		return nil, config("the directory address is neither https nor loopback http")
	}
	c := &http.Client{}
	if client != nil {
		cp := *client
		c = &cp
	}
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &HTTPDirectory{base: strings.TrimRight(u.String(), "/"), client: c, cred: cred}, nil
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Active implements Directory.
func (d *HTTPDirectory) Active(ctx context.Context, tenantID, subject string) (bool, error) {
	if d == nil || ctx == nil {
		return false, ErrUnavailable
	}
	token, err := d.cred(ctx)
	if err != nil || token == "" {
		return false, fmt.Errorf("%w: the service credential could not be read", ErrUnavailable)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.base+"/"+url.PathEscape(subject)+"?tenant_id="+url.QueryEscape(tenantID), nil)
	if err != nil {
		return false, fmt.Errorf("%w: the question could not be built", ErrUnavailable)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	resp, err := d.client.Do(req)
	if err != nil {
		return false, fmt.Errorf("%w: the question failed (%s)", ErrUnavailable, errKind(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("%w: the provider answered with status %d", ErrUnavailable, resp.StatusCode)
	}
	if mt, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		return false, fmt.Errorf("%w: the answer is not JSON", ErrUnavailable)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes+1))
	if err != nil || len(body) > maxAnswerBytes {
		return false, fmt.Errorf("%w: the answer could not be read or is too large", ErrUnavailable)
	}
	var a struct {
		Sub    *string `json:"sub"`
		Tenant *string `json:"tenant_id"`
		Active *bool   `json:"active"`
	}
	if json.Unmarshal(body, &a) != nil || a.Sub == nil || a.Tenant == nil || a.Active == nil {
		return false, fmt.Errorf("%w: the answer is not an answer", ErrUnavailable)
	}
	if *a.Sub != subject || *a.Tenant != tenantID {
		return false, fmt.Errorf("%w: the answer is about someone else", ErrUnavailable)
	}
	return *a.Active, nil
}

// errKind names what kind of failure it was, never its text: a transport error's text can hold the address and, in a misconfigured client, more.
func errKind(err error) string {
	var ne net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "too slow"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.As(err, &ne) && ne.Timeout():
		return "timeout"
	}
	return "transport"
}
