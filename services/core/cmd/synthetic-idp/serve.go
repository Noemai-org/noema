package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// serve.go: `synthetic-idp serve` (A2222): runs the one login service from the files `prepare` made. It listens for the directory (the core's NOEMA_IDP_DIRECTORY_URL) and, if asked, for the console's
// sign-in. A plain listener is for a loopback address only; anything else needs a TLS pair. The service starts only in the test or bench profile, with every setting given, and it listens only after
// every file has been read and every check has passed.

// Limits of the service's own HTTP servers. They bound a test tool's sockets and are not a safety threshold of Noema.
const (
	headerTimeout = 10 * time.Second
	ioTimeout     = 10 * time.Second
	maxHeader     = 16 << 10
	stopTimeout   = 5 * time.Second
)

func serve(ctx context.Context, args []string, out io.Writer, clk clock.Clock) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	profile := fs.String("profile", "", "test or bench")
	dir := fs.String("dir", "", "the directory `prepare` wrote")
	kid := fs.String("kid", "", "the key identifier")
	issuer := fs.String("issuer", "", "the issuer address put in every token")
	clientID := fs.String("client-id", "", "the console's client identifier")
	groupsClaim := fs.String("groups-claim", "", "the claim that carries a person's groups")
	idTTL := fs.String("id-token-ttl", "", "the life of an ID token, a duration")
	codeTTL := fs.String("code-ttl", "", "the life of a ticket and a code, a duration")
	maxPending := fs.Int("max-pending", 0, "the most sign-ins pending at once")
	dirListen := fs.String("directory-listen", "", "the loopback address of the directory listener")
	conListen := fs.String("listen", "", "the address of the console's listener")
	certFile := fs.String("tls-cert-file", "", "the TLS certificate of the console's listener")
	keyFile := fs.String("tls-key-file", "", "the TLS key of the console's listener")
	var redirects listFlag
	fs.Var(&redirects, "redirect", "a registered redirect address of the console (repeatable)")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	if fs.NArg() != 0 || *profile == "" || *dir == "" || *kid == "" || *issuer == "" || *clientID == "" || len(redirects) == 0 || *groupsClaim == "" || *idTTL == "" || *codeTTL == "" || *maxPending == 0 {
		return errors.New("serve: -profile, -dir, -kid, -issuer, -client-id, -redirect, -groups-claim, -id-token-ttl, -code-ttl and -max-pending are all required (no defaults)")
	}
	if *dirListen == "" && *conListen == "" {
		return errors.New("serve: -directory-listen or -listen is required")
	}
	idLife, err1 := time.ParseDuration(*idTTL)
	codeLife, err2 := time.ParseDuration(*codeTTL)
	if err1 != nil || err2 != nil {
		return errors.New("serve: -id-token-ttl and -code-ttl are durations")
	}
	if (*certFile == "") != (*keyFile == "") {
		return errors.New("serve: -tls-cert-file and -tls-key-file are given together")
	}
	if *dirListen != "" && !loopbackAddr(*dirListen) {
		return errors.New("serve: the directory listener is plain http and is for a loopback address only")
	}
	if *conListen != "" && *certFile == "" && !loopbackAddr(*conListen) {
		return errors.New("serve: the console's listener off loopback needs -tls-cert-file and -tls-key-file")
	}
	key, err := loadPrivateKey(filepath.Join(*dir, privateFile))
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	secret, err := readSecret(filepath.Join(*dir, secretFile), true)
	if err != nil {
		return err
	}
	credential, err := readSecret(filepath.Join(*dir, credentialFile), false)
	if err != nil {
		return err
	}
	usersPath := filepath.Join(*dir, usersFile)
	svc, err := NewService(Config{Profile: *profile, Issuer: *issuer, Kid: *kid, Key: key, Credential: credential, ClientID: *clientID, ClientSecret: secret, Redirects: redirects,
		GroupsClaim: *groupsClaim, Users: func() (Users, error) { return LoadUsers(usersPath) }, IDTokenTTL: idLife, CodeTTL: codeLife, MaxPending: *maxPending, Clock: clk})
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	if _, err := LoadUsers(usersPath); err != nil { // refused before anything listens
		return fmt.Errorf("serve: %w", err)
	}
	var tlsConf *tls.Config
	if *certFile != "" {
		pair, err := tls.LoadX509KeyPair(*certFile, *keyFile)
		if err != nil {
			return errors.New("serve: the TLS certificate and key cannot be read")
		}
		tlsConf = &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}
	}
	type listening struct {
		name, scheme string
		ln           net.Listener
		h            http.Handler
	}
	var ls []listening
	closeAll := func() {
		for _, l := range ls {
			_ = l.ln.Close()
		}
	}
	if *dirListen != "" {
		ln, err := net.Listen("tcp", *dirListen)
		if err != nil {
			return fmt.Errorf("serve: %w", err)
		}
		ls = append(ls, listening{"directory", "http", ln, svc.DirectoryHandler()})
	}
	if *conListen != "" {
		ln, err := net.Listen("tcp", *conListen)
		if err != nil {
			closeAll()
			return fmt.Errorf("serve: %w", err)
		}
		scheme := "http"
		if tlsConf != nil {
			ln, scheme = tls.NewListener(ln, tlsConf), "https"
		}
		ls = append(ls, listening{"console", scheme, ln, svc.ConsoleHandler()})
	}
	failed := make(chan error, len(ls))
	var servers []*http.Server
	for _, l := range ls {
		srv := &http.Server{Handler: l.h, ReadHeaderTimeout: headerTimeout, ReadTimeout: ioTimeout, WriteTimeout: ioTimeout, MaxHeaderBytes: maxHeader}
		servers = append(servers, srv)
		go func(l listening) {
			if err := srv.Serve(l.ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				failed <- err
			}
		}(l)
		if _, err := fmt.Fprintf(out, "%s %s://%s\n", l.name, l.scheme, l.ln.Addr()); err != nil {
			closeAll()
			return fmt.Errorf("serve: %w", err)
		}
	}
	select {
	case err := <-failed:
		closeAll()
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	stop, cancel := context.WithTimeout(context.Background(), stopTimeout)
	defer cancel()
	for _, s := range servers {
		_ = s.Shutdown(stop)
	}
	return nil
}

// loopbackAddr says whether a host:port names a loopback address by number or the host name localhost.
func loopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// readSecret reads a one-line secret file. A secret only the service needs must be a file only its owner can touch.
func readSecret(path string, ownerOnlyFile bool) (string, error) {
	if ownerOnlyFile {
		if err := ownerOnly(path); err != nil {
			return "", fmt.Errorf("serve: %w", err)
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("serve: cannot read %s", filepath.Base(path))
	}
	s := strings.TrimSpace(string(raw))
	if s == "" {
		return "", fmt.Errorf("serve: %s is empty", filepath.Base(path))
	}
	return s, nil
}
