package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// NewFetcher is the fetch Mode 2 reads the enterprise's documents through (R48): https only, a host that is the tenant's domain or a subdomain of it, no credentials in the address, no redirect, a
// time limit and a size cap, and a refusal for any status but 200. client supplies the transport; its own redirect policy and timeout are replaced. Every limit is configured; zero refuses.
func NewFetcher(client *http.Client, domain string, maxBytes int64, timeout time.Duration) (func(context.Context, string) ([]byte, error), error) {
	if client == nil || strings.TrimSpace(domain) == "" || maxBytes <= 0 || timeout <= 0 {
		return nil, errors.New("server: the fetch needs a client, a domain, a size cap and a timeout")
	}
	c := *client
	c.Timeout = timeout
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return func(ctx context.Context, raw string) ([]byte, error) {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.User != nil || !onDomain(u.Hostname(), domain) {
			return nil, errors.New("server: the address is not one this tenant's enterprise may be asked")
		}
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}
		resp, err := c.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, errors.New("server: the enterprise did not answer with a document")
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
		if err != nil || int64(len(b)) > maxBytes {
			return nil, errors.New("server: the document is unreadable or too large")
		}
		return b, nil
	}, nil
}
