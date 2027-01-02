package edge

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/Noemai-org/noema/services/core/edge/session"
)

// LoadWith builds the protected /v1 handler over an Authenticator the composition already built (the enterprise identity provider's adapter, TRU-RELEASE-2b, A2029), instead of the synthetic IdP's
// verifier that Load builds from NOEMA_SESSION_*. The only setting it reads is NOEMA_MAX_BODY_BYTES; it has no default. An absent Authenticator (a typed nil included) builds no handler.
func LoadWith(getenv func(string) string, ids session.IDs, routes []Route, auth session.Authenticator, opts ...LoadOption) (http.Handler, error) {
	if session.NilAuthenticator(auth) {
		return nil, errors.New("an Authenticator is required")
	}
	maxBody, err := strconv.ParseInt(getenv(EnvMaxBody), 10, 64)
	if err != nil {
		return nil, fmt.Errorf("%s: not a whole number of bytes", EnvMaxBody)
	}
	o := Options{Verifier: auth, IDs: ids, MaxBody: maxBody, Routes: routes}
	for _, opt := range opts {
		opt(&o)
	}
	h, err := Protected(o)
	if errors.Is(err, session.ErrBodyLimit) {
		return nil, fmt.Errorf("%s: %w", EnvMaxBody, err)
	}
	if err != nil {
		return nil, err
	}
	return h, nil
}
