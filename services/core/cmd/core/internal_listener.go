package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// The internal listener serves the one route the model service's Evidence link calls: POST /internal/v1/evidence/candidates (PERD REQ-CTX-006, REQ-AMB-002; candidates-request.v2
// in, candidates-response.v3 out). It listens over mutual TLS only: a caller without a certificate from the service CA never reaches the handler (INV-29; the model service holds
// no other path into the core). Its settings have no default; with none of them given the listener is off, with some of them given the process refuses to start (A1244).
const (
	EnvInternalAddr     = "NOEMA_INTERNAL_ADDR"
	EnvInternalCertFile = "NOEMA_INTERNAL_TLS_CERT_FILE"
	EnvInternalKeyFile  = "NOEMA_INTERNAL_TLS_KEY_FILE"
	EnvInternalCAFile   = "NOEMA_INTERNAL_TLS_CA_FILE"

	evidenceCandidatesPath = "/internal/v1/evidence/candidates"
	maxEvidenceRequest     = 65536
	evidenceReadTimeout    = 5 * time.Second
)

// evidenceReader is the candidate read the listener answers from (candidates_api.Reader behind the served tenant's scope).
type evidenceReader interface {
	Read(ctx context.Context, req contracts.CandidatesRequestV2) (contracts.CandidatesResponseV3, error)
}

// evidenceHandler answers the candidates call. A body that is not one request is 400; a tenant the core does not serve is 403 (the model maps both); any other failure is 503 with
// no word of the cause (AGENT-13).
func evidenceHandler(read evidenceReader) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != evidenceCandidatesPath {
			http.NotFound(w, r)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxEvidenceRequest))
		if err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		var req contracts.CandidatesRequestV2
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil || dec.More() {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), evidenceReadTimeout)
		defer cancel()
		resp, err := read.Read(ctx, req)
		switch {
		case errors.Is(err, errReadTenant):
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		case err != nil:
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		out, err := json.Marshal(resp)
		if err != nil {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(out) // the status is already sent; a failed write is the caller's loss
	})
}

// internalConfig is a mutual-TLS listener's settings: none given means off. label names the listener in its errors.
type internalConfig struct {
	addr, cert, key, ca, label string
}

func internalSettings(env Env) (internalConfig, bool, error) {
	return listenerSettings(env, "internal listener", [4]string{EnvInternalAddr, EnvInternalCertFile, EnvInternalKeyFile, EnvInternalCAFile})
}

// listenerSettings reads a mutual-TLS listener's four settings (address, certificate, key, CA, in that order): none given means off, some but not all is an error naming
// the missing ones and never a value (A1244).
func listenerSettings(env Env, label string, names [4]string) (internalConfig, bool, error) {
	c := internalConfig{addr: env.Getenv(names[0]), cert: env.Getenv(names[1]), key: env.Getenv(names[2]), ca: env.Getenv(names[3]), label: label}
	given := 0
	var missing []string
	for i, v := range []string{c.addr, c.cert, c.key, c.ca} {
		if v != "" {
			given++
		} else {
			missing = append(missing, names[i])
		}
	}
	switch {
	case given == 0:
		return c, false, nil
	case given < 4:
		return c, false, fmt.Errorf("%s: %s", label, notConfigured(missing))
	}
	return c, true, nil
}

// tlsConfig loads the server certificate and the CA that signs the callers. TLS 1.2 or later; a client certificate is required and verified.
func (c internalConfig) tlsConfig(env Env) (*tls.Config, error) {
	certPEM, err := env.ReadFile(c.cert)
	if err != nil {
		return nil, errors.New(c.label + ": the certificate file cannot be read")
	}
	keyPEM, err := env.ReadFile(c.key)
	if err != nil {
		return nil, errors.New(c.label + ": the key file cannot be read")
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, errors.New(c.label + ": the certificate and key are not a pair")
	}
	caPEM, err := env.ReadFile(c.ca)
	if err != nil {
		return nil, errors.New(c.label + ": the CA file cannot be read")
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, errors.New(c.label + ": the CA file holds no certificate")
	}
	return &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}, ClientCAs: pool, ClientAuth: tls.RequireAndVerifyClientCert}, nil
}

// tlsServer serves its handler over the TLS config it carries.
type tlsServer struct{ *http.Server }

func (s tlsServer) ListenAndServe() error { return s.Server.ListenAndServeTLS("", "") }

// newInternalServer builds the listener's server, or none when it is not configured. A configured listener over a core with no candidate read is an error: it would answer nothing.
func newInternalServer(env Env, read evidenceReader) (*tlsServer, error) {
	c, on, err := internalSettings(env)
	if err != nil || !on {
		return nil, err
	}
	if read == nil {
		return nil, errors.New("internal listener: the candidate read is not wired")
	}
	cfg, err := c.tlsConfig(env)
	if err != nil {
		return nil, err
	}
	return &tlsServer{&http.Server{Addr: c.addr, Handler: evidenceHandler(read), TLSConfig: cfg, ReadHeaderTimeout: headerTimeout}}, nil
}
