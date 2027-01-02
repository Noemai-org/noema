// Command webhook-relay is the webhook relay of DEC-2026-10-16 E6 (ENV-13): it receives Tushe's signed deliveries,
// verifies them, stores them, and lets the core pull them. A test-environment component, not a Noema deployable.
//
//	webhook-relay                           serve
//	webhook-relay -healthcheck              exit 0 if the local server answers /healthz
//	webhook-relay pull-token                print the pull token derived from the signing secret
//	webhook-relay init-credentials -file=P [-datadir=D]  write a fresh signing secret (mode 0444) if absent; create D for the relay
//	webhook-relay init-pull-token -secret=P -file=F -uid=N  write the pull token of the secret in P to F, mode 0400, for user N
package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Noemai-org/noema/synthetic/webhook_relay/internal/config"
	"github.com/Noemai-org/noema/synthetic/webhook_relay/internal/server"
	"github.com/Noemai-org/noema/synthetic/webhook_relay/internal/store"
	"github.com/Noemai-org/noema/synthetic/webhook_relay/internal/verify"
)

// relayUID is the distroless "nonroot" user the image runs as.
const relayUID = 65532

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "-healthcheck":
			os.Exit(healthcheck())
		case "pull-token":
			cfg, err := config.OS()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			fmt.Println(verify.PullToken(cfg.Key))
			return
		case "init-credentials":
			if err := initCredentials(os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		case "init-pull-token":
			if err := initPullToken(os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		}
	}
	cfg, err := config.OS()
	if err != nil {
		log.Error("configuration refused", "error", err.Error())
		os.Exit(1)
	}
	st, err := store.Open(cfg.Store)
	if err != nil {
		log.Error("store refused", "error", err.Error())
		os.Exit(1)
	}
	defer func() {
		if err := st.Close(); err != nil {
			log.Error("store close failed", "error", err.Error())
		}
	}()
	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           holdingServer(cfg, st).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15*time.Second + cfg.Hold, // the hold is added, or the listener would cut a held answer off at its own timeout instead of sending it late
		IdleTimeout:       60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second) // the cancelled parent is the signal itself; shutdown needs its values, not its cancellation
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	log.Info("webhook relay listening (SYNTHETIC test environment)", "listen", cfg.Listen, "stored", st.Len())
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server stopped", "error", err.Error())
		os.Exit(1)
	}
}

func healthcheck() int {
	addr := os.Getenv("WEBHOOK_RELAY_LISTEN")
	if addr == "" {
		addr = ":8090"
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return 1
	}
	c := http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get("http://127.0.0.1:" + port + "/healthz") // #nosec G704 -- the health probe goes to the loopback address on the port the relay itself was given
	if err != nil {
		return 1
	}
	defer func() { _ = resp.Body.Close() }() // the status is all the probe reads; a close error cannot change it
	if resp.StatusCode != 200 {
		return 1
	}
	return 0
}

func initCredentials(args []string) error {
	fs := flag.NewFlagSet("init-credentials", flag.ContinueOnError)
	path := fs.String("file", "", "where to write the signing secret")
	dir := fs.String("datadir", "", "a directory to create for the store, owned by the relay's user")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *path == "" {
		return errors.New("-file is required")
	}
	if *dir != "" {
		if err := os.MkdirAll(*dir, 0o700); err != nil {
			return err
		}
		if err := os.Chown(*dir, relayUID, relayUID); err != nil {
			return err
		}
	}
	if _, err := os.Stat(*path); err == nil {
		return nil // keep the secret across restarts
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	return os.WriteFile(*path, []byte("whsec_"+base64.StdEncoding.EncodeToString(b)), 0o444) // #nosec G306 -- a SYNTHETIC signing secret file made read-only (0444) on purpose; it is test-only and never a real secret
}

// initPullToken gives the core its pull token as a file only its user can read. It writes it again at every start, because the secret it comes from can be replaced.
func initPullToken(args []string) (err error) {
	fs := flag.NewFlagSet("init-pull-token", flag.ContinueOnError)
	secret := fs.String("secret", "", "the file that holds the signing secret")
	path := fs.String("file", "", "where to write the pull token")
	uid := fs.Int("uid", -1, "the user that reads it")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *secret == "" || *path == "" || *uid < 0 {
		return errors.New("-secret, -file and -uid are required")
	}
	raw, err := os.ReadFile(*secret)
	if err != nil {
		return fmt.Errorf("read signing secret: %w", err)
	}
	key, err := verify.ParseSecret(string(raw))
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(*path), ".pull_token-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(f.Name()) // the first error is the one to report
		}
	}()
	_, werr := f.WriteString(verify.PullToken(key))
	if err := errors.Join(werr, f.Chmod(0o400), f.Chown(*uid, *uid), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), *path)
}

// holdingServer is the relay's handler, with the bench's hold when one is configured (A247).
func holdingServer(cfg *config.Config, st *store.Store) *server.Server {
	s := server.New(verify.New(cfg.Key), st, verify.PullToken(cfg.Key), time.Now)
	if cfg.Hold > 0 {
		s = s.WithHold(cfg.Hold, nil)
	}
	return s
}
