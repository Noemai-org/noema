// Command mock-channel serves mock_channel, the synthetic channel target (A1877, CON-14): SYNTHETIC, outside the core, with credentials read from files and no default for any of them.
package main

import (
	"fmt"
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

func fatal(msg string, err error) {
	slog.Error(msg, "error", err.Error())
	os.Exit(1)
}

func must(name string) string {
	v := os.Getenv(name)
	if v == "" {
		fatal("setting", fmt.Errorf("%s is required and has no default", name))
	}
	return v
}

func secret(name string) string {
	b, err := os.ReadFile(must(name))
	v := strings.TrimSpace(string(b))
	if err != nil || v == "" {
		fatal("credential", fmt.Errorf("the file of %s cannot be read or is empty", name))
	}
	return v
}

// secrets reads every credential and refuses to start when two are the same.
func secrets(names ...string) map[string]string {
	out, seen := map[string]string{}, map[string]string{}
	for _, n := range names {
		v := secret(n)
		if other := seen[v]; other != "" {
			fatal("credentials", fmt.Errorf("%s and %s must differ", other, n))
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
		fatal("clock", err)
	}
	window, err := strconv.Atoi(must("MOCK_CHANNEL_REPLAY_WINDOW_SECONDS"))
	if err != nil || window < 1 {
		fatal("replay window", fmt.Errorf("MOCK_CHANNEL_REPLAY_WINDOW_SECONDS must be a positive number of seconds"))
	}
	w, err := world.Open(start, must("MOCK_CHANNEL_LOG_FILE"))
	if err != nil {
		fatal("log", err)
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
		fatal("bench listener", err)
	}
	go func() {
		if err := server("", bench.New(w, s[control], channel)).Serve(truth); err != nil {
			fatal("bench listener", err)
		}
	}()
	slog.Info("mock_channel (SYNTHETIC) listening")
	if err := server(must("MOCK_CHANNEL_ADDR"), mux).ListenAndServe(); err != nil {
		fatal("serve", err)
	}
}
