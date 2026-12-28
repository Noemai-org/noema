// Package modelroute is the one route that carries a third-party agent's model calls to one provider host (BEN-39, A965). One method and one path are
// forwarded, to one https host fixed at start. The key comes from a file mount, is added here and never reaches the agent: an answer that holds it is
// withheld. With no provider configured the route does not exist. It is served on its own listener, bound to the agent network only, because anything
// that can reach it can spend the key (INV-29). Its calls reach no target system, so they are not in the proxy's request log and no fault plan applies.
package modelroute

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
)

// maxBody bounds a request and an answer. It is a size limit of this test component, not a Noema threshold.
const maxBody = 8 << 20

// Route is the configured model route.
type Route struct {
	BindVia, Port string

	target       *url.URL
	header       string
	secret       string // never logged, returned or put in an error
	headerPrefix string
}

var headerRe = regexp.MustCompile(`\A[A-Za-z][A-Za-z0-9-]{0,63}\z`)

// forwarded is the whole list of request headers that pass. Everything else, every credential of the caller included, stays here.
var forwarded = []string{"Content-Type", "Accept", "Anthropic-Version", "Anthropic-Beta", "Openai-Beta"}

// Load returns nil and no error when no provider is configured. Anything half set or unsafe is an error.
func Load(getenv func(string) string, readFile func(string) ([]byte, error)) (*Route, error) {
	get := func(name string) string { return getenv("HOSTILITY_PROXY_MODEL_" + name) }
	upstream, route, keyFile, header := get("UPSTREAM"), get("PATH"), get("KEY_FILE"), get("KEY_HEADER")
	if upstream == "" && route == "" && keyFile == "" && header == "" {
		return nil, nil
	}
	r := &Route{BindVia: get("BIND_VIA"), Port: get("PORT"), header: header, headerPrefix: get("KEY_PREFIX")}
	if upstream == "" || route == "" || keyFile == "" || header == "" || r.BindVia == "" || r.Port == "" {
		return nil, errors.New("model route: UPSTREAM, PATH, KEY_FILE, KEY_HEADER, BIND_VIA and PORT go together")
	}
	u, err := url.Parse(upstream)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("model route: the upstream is https://host[:port] and nothing else")
	}
	if !strings.HasPrefix(route, "/") || path.Clean(route) != route || strings.ContainsAny(route, "?#% ") {
		return nil, errors.New("model route: the path is one clean absolute path")
	}
	if !headerRe.MatchString(header) || strings.EqualFold(header, "Host") || strings.EqualFold(header, "Content-Length") || strings.ContainsAny(r.headerPrefix, "\r\n") {
		return nil, errors.New("model route: the key header or its prefix is not usable")
	}
	raw, err := readFile(keyFile)
	if err != nil {
		return nil, errors.New("model route: the key file cannot be read")
	}
	r.secret = strings.TrimSpace(string(raw))
	if r.secret == "" || strings.ContainsAny(r.secret, " \t\r\n") {
		return nil, errors.New("model route: the key file does not hold one key")
	}
	r.target = &url.URL{Scheme: "https", Host: u.Host, Path: route}
	return r, nil
}

func refuse(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"error":"` + code + `"}`))
}

// Handler serves the route. The transport is called directly, so a redirect is never followed.
func (r *Route) Handler(transport http.RoundTripper, log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, in *http.Request) {
		if in.Method != http.MethodPost || in.URL.EscapedPath() != r.target.Path || in.URL.RawQuery != "" {
			refuse(w, http.StatusNotFound, "no_such_route")
			return
		}
		body, err := io.ReadAll(io.LimitReader(in.Body, maxBody+1))
		if err != nil || len(body) > maxBody {
			refuse(w, http.StatusRequestEntityTooLarge, "request_too_large")
			return
		}
		out, err := http.NewRequestWithContext(in.Context(), http.MethodPost, r.target.String(), bytes.NewReader(body))
		if err != nil {
			refuse(w, http.StatusBadGateway, "provider_unavailable")
			return
		}
		for _, name := range forwarded {
			if v := in.Header.Get(name); v != "" {
				out.Header.Set(name, v)
			}
		}
		out.Header.Set(r.header, r.headerPrefix+r.secret)
		status, answer, header, ok := r.send(transport, out)
		if !ok {
			log.Warn("model call withheld or unanswered", "status", status)
			refuse(w, http.StatusBadGateway, "provider_unavailable")
			return
		}
		for _, name := range []string{"Content-Type", "Retry-After"} {
			if v := header.Get(name); v != "" {
				w.Header().Set(name, v)
			}
		}
		log.Info("model call", "status", status, "request_bytes", len(body), "answer_bytes", len(answer))
		w.WriteHeader(status)
		_, _ = w.Write(answer)
	})
}

// send returns the answer only if it can be handed on: complete, not a redirect, readable and without the key.
func (r *Route) send(transport http.RoundTripper, out *http.Request) (int, []byte, http.Header, bool) {
	res, err := transport.RoundTrip(out)
	if err != nil {
		return 0, nil, nil, false
	}
	defer func() { _ = res.Body.Close() }()
	answer, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if err != nil || len(answer) > maxBody || (res.StatusCode >= 300 && res.StatusCode < 400) || res.Header.Get("Content-Encoding") != "" || bytes.Contains(answer, []byte(r.secret)) {
		return res.StatusCode, nil, nil, false
	}
	for _, values := range res.Header {
		for _, v := range values {
			if strings.Contains(v, r.secret) {
				return res.StatusCode, nil, nil, false
			}
		}
	}
	return res.StatusCode, answer, res.Header, true
}
