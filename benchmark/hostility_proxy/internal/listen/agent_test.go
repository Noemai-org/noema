package listen

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

// BEN-39 (A965, A1015, A1032; REQ-ENV-005, AGENT-12). A third-party agent gets the human arm's read routes and no write route. The proxy's data listener
// serves the core on every address, so the rule is applied by the address a connection arrived on.

var agentAddr = net.IPv4(172, 26, 0, 2)

func through(t *testing.T, local net.Addr, method string) (status int, reached bool) {
	t.Helper()
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { reached = true })
	req := httptest.NewRequest(method, "/v1/status/TX1", nil)
	if local != nil {
		req = req.WithContext(context.WithValue(req.Context(), http.LocalAddrContextKey, local))
	}
	w := httptest.NewRecorder()
	ReadsOnlyOn(agentAddr, next).ServeHTTP(w, req)
	return w.Code, reached
}

func TestOnTheAgentNetworkOnlyGetPasses(t *testing.T) {
	on := &net.TCPAddr{IP: agentAddr, Port: 8080}
	if status, reached := through(t, on, http.MethodGet); status != http.StatusOK || !reached {
		t.Errorf("a read: %d reached=%v", status, reached)
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead, http.MethodOptions, "get", "PROPFIND"} {
		if status, reached := through(t, on, method); status != http.StatusMethodNotAllowed || reached {
			t.Errorf("%s: %d reached=%v", method, status, reached)
		}
	}
}

func TestTheCoresAddressKeepsEveryMethod(t *testing.T) {
	core := &net.TCPAddr{IP: net.IPv4(172, 20, 0, 2), Port: 8080}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		if status, reached := through(t, core, method); status != http.StatusOK || !reached {
			t.Errorf("%s: %d reached=%v", method, status, reached)
		}
	}
}

// An address the rule cannot place gets reads only: IPv6 (a link-local address on the agent network would otherwise be a way round), or none at all.
func TestAnAddressThatCannotBePlacedGetsReadsOnly(t *testing.T) {
	for name, local := range map[string]net.Addr{
		"IPv6 link-local": &net.TCPAddr{IP: net.ParseIP("fe80::1"), Port: 8080},
		"no address":      nil,
		"not TCP":         &net.UnixAddr{Name: "x"},
	} {
		if status, reached := through(t, local, http.MethodPost); status != http.StatusMethodNotAllowed || reached {
			t.Errorf("%s: %d reached=%v", name, status, reached)
		}
	}
	// The same IPv4 address written in its 16-byte form is still the agent's.
	if status, reached := through(t, &net.TCPAddr{IP: agentAddr.To16(), Port: 8080}, http.MethodPost); status != http.StatusMethodNotAllowed || reached {
		t.Errorf("16-byte form: %d reached=%v", status, reached)
	}
}
