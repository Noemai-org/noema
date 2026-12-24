package listen

import (
	"net"
	"net/http"
)

// ReadsOnlyOn serves next, except that a request which arrived on the agent network's address passes only if it is a GET (BEN-39, A1032): the
// agent gets the human arm's read routes and no write route, whatever the mounted table says. A request whose local address is not IPv4, or is
// unknown, is held to the same rule, so an IPv6 address on that network is no way round it.
func ReadsOnlyOn(agent net.IP, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		local, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
		if r.Method != http.MethodGet && (!ok || local.IP.To4() == nil || local.IP.Equal(agent)) {
			w.Header().Set("Allow", http.MethodGet)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		next.ServeHTTP(w, r)
	})
}
