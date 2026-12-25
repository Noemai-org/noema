package portread

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// The version port of the transaction read (A1425): the target's own version token of one subject, asked with the read credential. The token is opaque to the core: it is taken as given, kept
// when it is non-empty text without a control character, and compared for equality only, later, by the revalidation.

// TenantVersions is the connector's version of one subject for a tenant (effectsource.Connector implements it).
type TenantVersions interface {
	VersionToken(ctx context.Context, tenant, subjectRef string) (string, error)
}

// ScopedVersions is sourceread.Versions over a connector, asked as the session's tenant (INV-12).
type ScopedVersions struct{ Connector TenantVersions }

// VersionToken implements sourceread.Versions. The connector is the one that holds the subject, so the target's source name adds nothing to the ask.
func (v ScopedVersions) VersionToken(ctx context.Context, scope sourceread.Scope, _ sourceread.Target, subjectRef string) (string, error) {
	if v.Connector == nil {
		return "", errors.New(prefix + "there is no connector to ask for a version")
	}
	return v.Connector.VersionToken(ctx, scope.TenantID, subjectRef)
}

// observedVersions tells an observer what each version read returned, and passes the answer on unchanged (so it changes no answer and issues nothing; INV-19).
type observedVersions struct {
	inner   sourceread.Versions
	observe func(tenantID, token string, err error)
}

// Observed wraps inner so that observe sees the tenant, the token and the error of every read. A nil observe returns inner.
func Observed(inner sourceread.Versions, observe func(tenantID, token string, err error)) sourceread.Versions {
	if observe == nil {
		return inner
	}
	return observedVersions{inner: inner, observe: observe}
}

func (o observedVersions) VersionToken(ctx context.Context, scope sourceread.Scope, target sourceread.Target, subjectRef string) (string, error) {
	tok, err := o.inner.VersionToken(ctx, scope, target, subjectRef)
	o.observe(scope.TenantID, tok, err)
	return tok, err
}
