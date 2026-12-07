// Package modelroute is the one route that carries a third-party agent's model calls to one provider host (BEN-39, A965).
package modelroute

import (
	"errors"
	"log/slog"
	"net/http"
)

// Route is the configured model route.
type Route struct {
	BindVia, Port string
}

// Load is not built yet.
func Load(func(string) string, func(string) ([]byte, error)) (*Route, error) {
	return nil, errors.New("modelroute: not built")
}

// Handler is not built yet.
const maxBody = 8 << 20

func (*Route) Handler(http.RoundTripper, *slog.Logger) http.Handler { return http.NotFoundHandler() }
