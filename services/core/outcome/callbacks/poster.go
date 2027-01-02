package callbacks

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// Endpoints gives the callback address a tenant registered. The address is read by tenant id and by nothing else.
type Endpoints interface {
	CallbackURL(ctx context.Context, tenantID string) (string, error)
}

// Guard is the egress check made before every delivery; *egress.Guard's Resolve is wrapped by GuardFunc.
type Guard interface {
	Resolve(ctx context.Context, rawURL string) error
}

// Doer sends one request; production hands it platform/egress's Guard.Client, which opens connections only to registered public hosts over TLS and never follows a redirect.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// EgressPoster is the production Poster (INV-29): tenant-scoped, through the egress guard, no redirect, and a cap on how much of a reply it reads. The cap is a config field with no default.
type EgressPoster struct {
	guard     Guard
	endpoints Endpoints
	client    Doer
	maxReply  int64
}

// NewEgressPoster builds the poster. Every port is required and maxReplyBytes must be positive.
func NewEgressPoster(g Guard, e Endpoints, c Doer, maxReplyBytes int64) (*EgressPoster, error) {
	if g == nil || e == nil || c == nil {
		return nil, errors.New("callbacks: the poster needs a guard, the tenants' endpoints and a client")
	}
	if maxReplyBytes <= 0 {
		return nil, errors.New("callbacks: the response-size cap is a config field with no default; it must be positive")
	}
	return &EgressPoster{guard: g, endpoints: e, client: c, maxReply: maxReplyBytes}, nil
}

// Post sends body to the address of tenantID and returns the status. It reads at most the cap of the reply and discards it: no reply body is ever kept or logged.
func (p *EgressPoster) Post(ctx context.Context, tenantID string, body []byte) (int, error) {
	raw, err := p.endpoints.CallbackURL(ctx, tenantID)
	if err != nil {
		return 0, fmt.Errorf("callbacks: the tenant's callback address: %w", err)
	}
	if err := p.guard.Resolve(ctx, raw); err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, raw, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, p.maxReply))
	return resp.StatusCode, nil
}

// GuardFunc adapts a function such as a wrapper over (*egress.Guard).Resolve to Guard.
type GuardFunc func(ctx context.Context, rawURL string) error

// Resolve calls f.
func (f GuardFunc) Resolve(ctx context.Context, rawURL string) error { return f(ctx, rawURL) }
