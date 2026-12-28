// Command mock-channel serves mock_channel, the synthetic channel target (A1877, CON-14): SYNTHETIC, outside the core, with credentials read from files and no default for any of them.
package main

import (
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Noemai-org/noema/synthetic/mock_channel/internal/bench"
	"github.com/Noemai-org/noema/synthetic/mock_channel/internal/chat"
	"github.com/Noemai-org/noema/synthetic/mock_channel/internal/hook"
	bind "github.com/Noemai-org/noema/synthetic/mock_channel/internal/listen"
	"github.com/Noemai-org/noema/synthetic/mock_channel/internal/world"
)

// fatal logs a fixed phrase written at the call and the names of the settings it concerns, and nothing else: never the text of an error, which can carry a setting's value or a path (A1310, AGENT-13).
func fatal(msg string, settings ...string) {
	slog.Error(msg, "settings", strings.Join(settings, ","))
	os.Exit(1)
}

func must(name string) string {
	v := os.Getenv(name)
	if v == "" {
		fatal("a setting is required and has no default", name)
	}
	return v
}

func secret(name string) string {
	b, err := os.ReadFile(must(name))
	v := strings.TrimSpace(string(b))
	if err != nil || v == "" {
		fatal("a credential file cannot be read or is empty", name)
	}
	return v
}

// secrets reads every credential and refuses to start when two are the same.
func secrets(names ...string) map[string]string {
	out, seen := map[string]string{}, map[string]string{}
	for _, n := range names {
		v := secret(n)
		if other := seen[v]; other != "" {
			fatal("two credentials must differ", other, n)
		}
		out[n], seen[v] = v, n
	}
	return out
}

// synthetic labels every answer (AGENT-25).
func synthetic(h http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("X-Mock-Channel-Synthetic", "true")
		h.ServeHTTP(rw, r)
	})
}

// server has no write deadline: a held request stays in flight as long as the bench says.
func server(addr string, h http.Handler) *http.Server {
	return &http.Server{Addr: addr, Handler: synthetic(h), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second}
}

func main() {
	const post, reader, hookSecret, receipt, status, control = "MOCK_CHANNEL_POST_TOKEN_FILE", "MOCK_CHANNEL_READ_TOKEN_FILE", "MOCK_CHANNEL_HOOK_SECRET_FILE", "MOCK_CHANNEL_RECEIPT_SECRET_FILE",
		"MOCK_CHANNEL_STATUS_TOKEN_FILE", "MOCK_CHANNEL_BENCH_CREDENTIAL_FILE"
	s := secrets(post, reader, hookSecret, receipt, status, control)
	start, err := time.Parse(time.RFC3339, must("MOCK_CHANNEL_CLOCK_START"))
	if err != nil {
		fatal("the clock start is not an RFC 3339 time", "MOCK_CHANNEL_CLOCK_START")
	}
	window, err := strconv.Atoi(must("MOCK_CHANNEL_REPLAY_WINDOW_SECONDS"))
	if err != nil || window < 1 {
		fatal("the replay window must be a positive number of seconds", "MOCK_CHANNEL_REPLAY_WINDOW_SECONDS")
	}
	w, err := world.Open(start, must("MOCK_CHANNEL_LOG_FILE"))
	if err != nil {
		fatal("the log file cannot be opened", "MOCK_CHANNEL_LOG_FILE")
	}
	channel := must("MOCK_CHANNEL_CHANNEL_ID")
	mux := http.NewServeMux()
	mux.Handle("/api/", chat.New(chat.Config{Team: must("MOCK_CHANNEL_TEAM_ID"), Channel: channel, NotJoined: os.Getenv("MOCK_CHANNEL_NOT_JOINED_ID"),
		Poster: chat.App{Token: s[post], User: "USYNTHPOST", Bot: "BSYNTHPOST"}, Reader: chat.App{Token: s[reader], User: "USYNTHREAD", Bot: "BSYNTHREAD"}}, w))
	mux.Handle("/hook/v1/", hook.New(hook.Config{System: must("MOCK_CHANNEL_SYSTEM"), Tenant: must("MOCK_CHANNEL_TENANT"), HookSecret: s[hookSecret], ReceiptSecret: s[receipt], StatusKey: s[status],
		ReplayWindow: time.Duration(window) * time.Second}, w))
	mux.HandleFunc("GET /healthz", func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(http.StatusOK) })
	truth, err := bind.Bench(os.Getenv) // no default (A959): the service does not start without a setting
	if err != nil {
		fatal("the bench listener settings are not usable (exactly one of the three must be set)", "MOCK_CHANNEL_BENCH_LISTEN", "MOCK_CHANNEL_BENCH_ADDR", "MOCK_CHANNEL_BENCH_BIND_VIA")
	}
	go func() {
		if err := server("", bench.New(w, s[control], channel)).Serve(truth); err != nil {
			fatal("the bench listener stopped")
		}
	}()
	slog.Info("mock_channel (SYNTHETIC) listening")
	if err := server(must("MOCK_CHANNEL_ADDR"), mux).ListenAndServe(); err != nil {
		fatal("the listener stopped", "MOCK_CHANNEL_ADDR")
	}
}
