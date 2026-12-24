package reconstruct

// REC-19 (A1110, SR condition 2; REQ-AUD-003; AGENT-13): the access log, as a sink that can say it failed. A read that is served writes its RECORD_ACCESSED line first, and when the write
// fails nothing is served: a read that the log cannot show is not served. A *slog.Logger cannot report a failure on its own (Logger.LogAttrs returns nothing), so LogSink asks the logger's
// handler directly and returns what the handler returned.

import (
	"context"
	"errors"
	"log/slog"
)

// ErrAccessNotLogged is what LogSink returns when the logger dropped the line (its level is above the line's).
var ErrAccessNotLogged = errors.New("reconstruct: the RECORD_ACCESSED line was not written")

// accessMessage is the message of the access line, which the G1 gate counts (tools/ci/g1_record_access.py).
const accessMessage = "RECORD_ACCESSED"

// AccessEntry is what one read writes: the tenant, the principal, the role, the correlation read and the outcome code, and never Record content.
type AccessEntry struct {
	TenantID      string
	Principal     string
	Role          string
	CorrelationID string
	Outcome       string
}

// AccessSink writes the access line of one read. A non-nil error means the line was not written.
type AccessSink interface {
	LogAccess(ctx context.Context, e AccessEntry) error
}

// LogSink writes the access line to a logger: the one process logger of the composition root, which goes through the redactor.
type LogSink struct{ Log *slog.Logger }

// LogAccess writes the line with the keys the G1 gate reads and returns the error of the logger's handler, or ErrAccessNotLogged when the handler was not asked (the level is above Info).
func (s LogSink) LogAccess(ctx context.Context, e AccessEntry) error {
	if s.Log == nil {
		return ErrAccessNotLogged
	}
	st := &handled{}
	slog.New(&capture{inner: s.Log.Handler(), st: st}).LogAttrs(ctx, slog.LevelInfo, accessMessage, slog.String("tenant_id", e.TenantID), slog.String("principal", e.Principal),
		slog.String("role", e.Role), slog.String("correlation_id", e.CorrelationID), slog.String("outcome", e.Outcome))
	if !st.called {
		return ErrAccessNotLogged
	}
	return st.err
}

// handled is what the handler did with the line.
type handled struct {
	called bool
	err    error
}

// capture hands every record to the real handler and keeps its answer.
type capture struct {
	inner slog.Handler
	st    *handled
}

func (c *capture) Enabled(ctx context.Context, l slog.Level) bool { return c.inner.Enabled(ctx, l) }

func (c *capture) Handle(ctx context.Context, r slog.Record) error {
	c.st.called = true
	c.st.err = c.inner.Handle(ctx, r)
	return c.st.err
}

func (c *capture) WithAttrs(a []slog.Attr) slog.Handler {
	return &capture{inner: c.inner.WithAttrs(a), st: c.st}
}

func (c *capture) WithGroup(name string) slog.Handler {
	return &capture{inner: c.inner.WithGroup(name), st: c.st}
}
