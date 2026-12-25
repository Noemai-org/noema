package oidc

import "errors"

// ErrRefused is the one error of every sign-in that is not accepted. Its text names no cause (INV-16): a caller that shows or logs it reveals nothing of which check failed. The operator's
// log carries Reason, a closed word.
var ErrRefused = errors.New("oidc: sign-in refused")

// The closed set of reasons, for the operator's log and nothing else.
const (
	ReasonFormat   = "format"
	ReasonSize     = "size"
	ReasonAlg      = "alg"
	ReasonKey      = "key"
	ReasonSig      = "signature"
	ReasonClaims   = "claims"
	ReasonNonce    = "nonce"
	ReasonTime     = "time"
	ReasonTenant   = "tenant"
	ReasonLogin    = "login"
	ReasonState    = "state"
	ReasonExpired  = "expired"
	ReasonExchange = "exchange"
	ReasonInput    = "input"
)

type refusal struct{ reason string }

func (r *refusal) Error() string        { return ErrRefused.Error() }
func (r *refusal) Is(target error) bool { return target == ErrRefused }

func refuse(reason string) error { return &refusal{reason: reason} }

// Reason is the closed word for an error returned by this package, or "other".
func Reason(err error) string {
	var r *refusal
	if errors.As(err, &r) {
		return r.reason
	}
	return "other"
}
