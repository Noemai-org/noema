package rowreader

import "context"

// The principal of the explanation in progress travels on the context to the payment facts' source, which reads the candidates for that principal and no other (INV-11, INV-12). It is
// the authenticated session's, copied from the Subject by Facts; nothing a model or a request body says reaches it.

type principalKey struct{}

// WithPrincipal returns a context that carries the principal.
func WithPrincipal(ctx context.Context, principalID string) context.Context {
	return context.WithValue(ctx, principalKey{}, principalID)
}

// PrincipalFrom gives the principal the context carries; ok is false when it carries none.
func PrincipalFrom(ctx context.Context) (string, bool) {
	p, ok := ctx.Value(principalKey{}).(string)
	return p, ok && p != ""
}
