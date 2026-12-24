package webhook

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

// client sends one request to the configured host and reads one bounded answer. It follows no redirect, uses no proxy of the environment and retries nothing. Outside the simulator it connects
// only to a public address, checked on the address the connection is really made to, so a name that resolves to a private address is refused whatever it resolved to before.
type client struct {
	base *url.URL
	http *http.Client
	max  int64
}

func newClient(base *url.URL, timeout time.Duration, limit int64, synthetic bool) *client {
	dialer := &net.Dialer{Timeout: timeout}
	if !synthetic {
		dialer.Control = publicOnly
	}
	return &client{base: base, max: limit, http: &http.Client{Timeout: timeout,
		Transport:     &http.Transport{Proxy: nil, DialContext: dialer.DialContext, TLSHandshakeTimeout: timeout, ResponseHeaderTimeout: timeout},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// notPublic are the ranges the methods of netip.Addr do not name: this network, shared address space, protocol assignments, documentation, benchmarking, reserved, and the IPv6 ranges that
// carry an IPv4 address inside.
var notPublic = func() []netip.Prefix {
	var out []netip.Prefix
	for _, p := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20"} {
		out = append(out, netip.MustParsePrefix(p))
	}
	return out
}()

var globalV6 = netip.MustParsePrefix("2000::/3")

func public(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsValid() || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsMulticast() || a.IsUnspecified() || (a.Is6() && !globalV6.Contains(a)) {
		return false
	}
	for _, p := range notPublic {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// publicOnly runs after the name is resolved and before the connection is made.
func publicOnly(_, address string, _ syscall.RawConn) error {
	to, err := netip.ParseAddrPort(address)
	if err != nil || !public(to.Addr()) {
		return fmt.Errorf("%w: the receiver's address is not public", connectorsdk.ErrNotSent)
	}
	return nil
}

// Errors of the client. They hold no address, no answer text and no credential.
var (
	errLost   = errors.New("webhook: the connection was lost")
	errAnswer = errors.New("webhook: the answer cannot be used")
)

// credential reads a mounted credential file. A file that cannot be read, or whose content is not one printable word, sends nothing.
func credential(file string) (string, error) {
	raw, err := os.ReadFile(file)
	word := strings.TrimSpace(string(raw))
	if err != nil || word == "" || strings.ContainsFunc(word, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return "", fmt.Errorf("%w: a credential file cannot be used", connectorsdk.ErrNotSent)
	}
	return word, nil
}

// answer is what came back: the status, the headers and the bounded body.
type answer struct {
	status int
	header http.Header
	body   []byte
}

func (c *client) do(ctx context.Context, verb, path, header, value string, content []byte) (answer, error) {
	req, err := http.NewRequestWithContext(ctx, verb, c.base.String()+path, bytes.NewReader(content))
	if err != nil {
		return answer{}, fmt.Errorf("%w: the request cannot be built", connectorsdk.ErrNotSent)
	}
	req.Header.Set(header, value)
	if verb == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
		connectorsdk.NoReplay(req) // one apply is one POST on the wire (AGENT-08)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return answer{}, transport(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, c.max)) // a longer answer is cut, and a cut answer does not verify
	if err != nil {
		return answer{}, transport(err)
	}
	return answer{res.StatusCode, res.Header, raw}, nil
}

// transport keeps what a lost request was and drops the library's text, which names the address.
func transport(err error) error {
	var ne net.Error
	switch {
	case errors.Is(err, connectorsdk.ErrNotSent):
		return fmt.Errorf("%w: the receiver's address is not public", connectorsdk.ErrNotSent)
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()):
		return context.DeadlineExceeded
	}
	return errLost
}
