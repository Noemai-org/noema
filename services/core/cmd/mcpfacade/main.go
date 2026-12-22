// Command mcpfacade is the stateless MCP facade of BEN-39 M2 (A1490 D11; A1499; POC-FR-16; REQ-TRU-011). It speaks JSON-RPC 2.0 over HTTP POST, offers exactly two tools,
// propose_action (POST /v1/proposals) and the read-only get_proposal_status (GET /v1/proposals/{proposal_id}), and forwards each call to the core with the caller's own
// Authorization and proposal-signature headers copied exactly. It never signs, holds no key, grant or session, keeps no state between requests and adds no authority: every
// decision is the core's. Its listener is mutual TLS only (listener.go). Standard library only (AGENT-14). No setting has a default (AGENT-16); every one is required
// except the reply bound, without which the facade passes no core reply on (A1783); an error names the setting, never its value (AGENT-13).
package main

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"syscall"
	"time"
)

// The settings. None has a default. All are required except EnvMaxReplyBytes (A1783).
const (
	// EnvListenAddr is the address the facade listens on, host:port.
	EnvListenAddr = "NOEMA_MCP_LISTEN_ADDR"
	// EnvCoreBaseURL is the core edge's origin, https only, scheme and host only (no path, query, fragment or user info): the signed path is the core's route path.
	// The agent's bearer token and signature cross this hop, so plain http is refused and no flag allows it.
	EnvCoreBaseURL = "NOEMA_MCP_CORE_BASE_URL"
	// EnvIntakeMaxBody is the public intake routes' body limit (edge.EnvMaxBody, a test holds the two names equal), read here unchanged: it bounds one incoming
	// JSON-RPC request body (A1742, A1718: the same body limit as the intake routes, no new number).
	EnvIntakeMaxBody = "NOEMA_MAX_BODY_BYTES"
	// EnvIntakeTimeout is the public intake routes' timeout, a Go duration (cmd/core EnvInputRecordTimeout, which the agent routes take too, A1685; a test holds
	// the two names equal). It is the deadline of one call to the core and the bound on reading one incoming request (A1742: the same timeout, no new number).
	EnvIntakeTimeout = "NOEMA_INPUT_RECORD_TIMEOUT"
	// EnvMaxReplyBytes bounds one reply read from the core. A1783 (the Architect, 22 Dec 2026): it has no default and no number is chosen here; it is one of the
	// Founders' values. Unset, the facade starts, forwards every tool call as when it is set (A1682), and passes no core reply on: the agent gets the facade's
	// tool error (replyUnbounded), fail-closed as the Limits are. A present value that is not a whole positive number is refused at start.
	EnvMaxReplyBytes = "NOEMA_MCP_MAX_REPLY_BYTES"
	// EnvProtocolVersion is the MCP revision the facade answers (YYYY-MM-DD). It is chosen by decision, not here (the M1 [OPEN] in status/BEN-39.md).
	EnvProtocolVersion = "NOEMA_MCP_PROTOCOL_VERSION"
)

var (
	// wholeRe is a format check only (a positive whole number, at most nine digits); it sets no value.
	wholeRe   = regexp.MustCompile(`\A[1-9][0-9]{0,8}\z`)
	versionRe = regexp.MustCompile(`\A[0-9]{4}-[0-9]{2}-[0-9]{2}\z`)
)

type settings struct {
	listen      string
	base        *url.URL
	callTimeout time.Duration
	readTimeout time.Duration
	maxBody     int64
	maxReply    int64
	// replyBounded is false when EnvMaxReplyBytes is unset (A1783): no core reply is passed on.
	replyBounded bool
	// listenTLS is the facade listener's mutual TLS config (listener.go).
	listenTLS       *tls.Config
	protocolVersion string
	hop             hopTLS
}

func whole(getenv func(string) string, name string) (int64, error) {
	raw := getenv(name)
	n, err := strconv.ParseInt(raw, 10, 64)
	if !wholeRe.MatchString(raw) || err != nil {
		return 0, fmt.Errorf("mcpfacade: %s must be a whole positive number of at most nine digits", name)
	}
	return n, nil
}

// loadSettings reads every setting. The absent ones are all named; a present, invalid one is named alone.
func loadSettings(getenv func(string) string) (settings, error) {
	var missing []string
	for _, name := range []string{EnvListenAddr, EnvCoreBaseURL, EnvIntakeTimeout, EnvIntakeMaxBody, EnvProtocolVersion, EnvTLSCertFile, EnvTLSKeyFile, EnvTLSCAFile,
		EnvListenCertFile, EnvListenKeyFile, EnvListenClientCAFile} {
		if getenv(name) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return settings{}, fmt.Errorf("mcpfacade: required settings are missing: %v", missing)
	}
	var s settings
	if _, _, err := net.SplitHostPort(getenv(EnvListenAddr)); err != nil {
		return settings{}, fmt.Errorf("mcpfacade: %s must be host:port", EnvListenAddr)
	}
	s.listen = getenv(EnvListenAddr)
	u, err := url.Parse(getenv(EnvCoreBaseURL))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" || u.RawPath != "" || u.Opaque != "" ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawFragment != "" {
		return settings{}, fmt.Errorf("mcpfacade: %s must be an https origin with no path, query, fragment or user info", EnvCoreBaseURL)
	}
	s.base = u
	// Parsed as the core parses it (cmd/core positiveDuration): a Go duration above zero.
	d, err := time.ParseDuration(getenv(EnvIntakeTimeout))
	if err != nil || d <= 0 {
		return settings{}, fmt.Errorf("mcpfacade: %s must be a positive duration", EnvIntakeTimeout)
	}
	s.callTimeout, s.readTimeout = d, d
	if s.maxBody, err = whole(getenv, EnvIntakeMaxBody); err != nil {
		return settings{}, err
	}
	if getenv(EnvMaxReplyBytes) != "" {
		if s.maxReply, err = whole(getenv, EnvMaxReplyBytes); err != nil {
			return settings{}, err
		}
		s.replyBounded = true
	}
	if !versionRe.MatchString(getenv(EnvProtocolVersion)) {
		return settings{}, fmt.Errorf("mcpfacade: %s must be a revision date, YYYY-MM-DD", EnvProtocolVersion)
	}
	s.protocolVersion = getenv(EnvProtocolVersion)
	if s.hop, err = loadHop(getenv); err != nil {
		return settings{}, err
	}
	if s.listenTLS, err = loadListenTLS(getenv); err != nil {
		return settings{}, err
	}
	return s, nil
}

// newClient is the client of the core: no proxy from the environment (the credentials go to the core and nowhere else), no redirect followed (a 3xx is read as an
// unreadable reply, never chased with the caller's credentials), and no transparent decompression (the reply's bytes are the core's). Every connection is the
// mTLS hop of dialTLS (A1743): the facade's certificate, the configured CA, and a core that asks for the certificate.
func newClient(s settings) *http.Client {
	return &http.Client{
		Transport: &http.Transport{Proxy: nil, DisableCompression: true, ForceAttemptHTTP2: true, DialContext: dialerOf(s).DialContext, DialTLSContext: s.dialTLS,
			TLSHandshakeTimeout: s.callTimeout, ResponseHeaderTimeout: s.callTimeout, IdleConnTimeout: s.callTimeout},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// dialerOf is the dialer of the core's connections, bounded by the call deadline, which bounds the whole call already (no bound here is looser than before).
func dialerOf(s settings) *net.Dialer { return &net.Dialer{Timeout: s.callTimeout} }

// newServer is the facade's listener, mutual TLS only (listener.go; serve never serves plain HTTP). The read bound covers the request's header and body and an idle connection; a reply is written after the body is read and one
// call is made, so its write is bounded by the read bound plus the call deadline. Every bound comes from a setting (AGENT-16).
func newServer(s settings, h http.Handler) *http.Server {
	return &http.Server{Addr: s.listen, Handler: h, TLSConfig: s.listenTLS.Clone(), ReadHeaderTimeout: s.readTimeout, ReadTimeout: s.readTimeout,
		IdleTimeout: s.readTimeout, WriteTimeout: s.readTimeout + s.callTimeout}
}

func run(getenv func(string) string) error {
	s, err := loadSettings(getenv)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", s.listen)
	if err != nil {
		return fmt.Errorf("mcpfacade: cannot listen on %s", EnvListenAddr)
	}
	srv := newServer(s, newHandler(s, newClient(s)))
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-stop
		_ = srv.Close()
	}()
	if err := serve(srv, ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("mcpfacade: the listener stopped: %w", err)
	}
	return nil
}

func main() {
	if err := run(os.Getenv); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
