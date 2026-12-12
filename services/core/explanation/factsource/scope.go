package factsource

// The caller's scope on a context (REQ-CTX-006; INV-11, INV-12): a principal-scoped read needs the tenant, the principal and the correlation id of the decision being explained, and the
// consumer-side port (CandidateReader) is asked for a tenant and a resource only. The source that holds all three puts them on the context it passes to the port; an adapter that reads
// as a principal takes them from there and refuses to read without them. They come from the authenticated session and the decision's rows, never from a model (INV-02).

import "context"

// Scope is who the read is for and which request it belongs to.
type Scope struct{ TenantID, PrincipalID, CorrelationID string }

type scopeKey struct{}

// WithScope returns a context that carries the scope.
func WithScope(ctx context.Context, s Scope) context.Context {
	return context.WithValue(ctx, scopeKey{}, s)
}

// ScopeFrom is the scope on the context; ok is false when none was set, or when a part of it is empty.
func ScopeFrom(ctx context.Context) (Scope, bool) {
	s, ok := ctx.Value(scopeKey{}).(Scope)
	return s, ok && s.TenantID != "" && s.PrincipalID != "" && s.CorrelationID != ""
}
