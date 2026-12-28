package main

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"

	"github.com/Noemai-org/noema/services/core/trust/grants/keyfiles"
)

// obs_listener.go: the metrics endpoint (OBS-06; REQ-OBS-001; INV-29; AGENT-13, AGENT-16). The registry is served on a listener of its own, over mutual TLS only: a scraper without a certificate of
// the metrics CA never reaches the handler, and the handler answers GET /metrics and nothing else. It is NOT the public edge (the public mux has no route for it, a test pins that) and NOT the
// internal evidence listener (a separate address and a separate CA, so the model service's certificate is no way to read the gate counters; INV-29). It has no default and no plain-HTTP form:
// with none of its four settings given it is off (the registry still counts); with some given the process refuses to start, naming the missing ones and never a value.
//
// The exposition carries enum labels and counts only: no identifier, tenant, principal or action reference (the registry refuses any such label, AGENT-13).
const (
	EnvMetricsAddr     = "NOEMA_METRICS_ADDR"
	EnvMetricsCertFile = "NOEMA_METRICS_TLS_CERT_FILE"
	EnvMetricsKeyFile  = "NOEMA_METRICS_TLS_KEY_FILE"
	EnvMetricsCAFile   = "NOEMA_METRICS_TLS_CA_FILE"

	metricsPath = "/metrics"
)

// metricsHandler serves the registry's text exposition on GET /metrics and nothing else. Other methods are 405 and other paths 404. Nil metrics serves nothing.
func metricsHandler(o *obsMetrics) http.Handler {
	mux := http.NewServeMux()
	if o != nil {
		mux.Handle("GET "+metricsPath, o.std.Reg.Handler())
	}
	return mux
}

// metricsSettings reads the four settings: none given is off, all given is on, anything between is an error that names the missing ones.
func metricsSettings(env Env) (internalConfig, bool, error) {
	c := internalConfig{addr: env.Getenv(EnvMetricsAddr), cert: env.Getenv(EnvMetricsCertFile), key: env.Getenv(EnvMetricsKeyFile), ca: env.Getenv(EnvMetricsCAFile)}
	given := 0
	var missing []string
	for _, s := range []struct{ name, v string }{{EnvMetricsAddr, c.addr}, {EnvMetricsCertFile, c.cert}, {EnvMetricsKeyFile, c.key}, {EnvMetricsCAFile, c.ca}} {
		if s.v != "" {
			given++
		} else {
			missing = append(missing, s.name)
		}
	}
	switch {
	case given == 0:
		return c, false, nil
	case given < 4:
		return c, false, fmt.Errorf("metrics listener: %s", notConfigured(missing))
	}
	return c, true, nil
}

// metricsTLS loads the server certificate, the key through the checked secret reader (a regular file you own, mode 0400, no link: SEC-09) and the CA that signs the scrapers. TLS 1.2 or later; a
// client certificate is required and verified.
func metricsTLS(c internalConfig, env Env) (*tls.Config, error) {
	if env.ReadFile == nil {
		return nil, errors.New("metrics listener: the process has no file access wired")
	}
	certPEM, err := env.ReadFile(c.cert)
	if err != nil {
		return nil, fmt.Errorf("metrics listener: %s cannot be read", EnvMetricsCertFile)
	}
	keyPEM, err := keyfiles.ReadFile(c.key, privateKeyMaxBytes)
	if err != nil {
		return nil, fmt.Errorf("metrics listener: %s: the file cannot be used as a secret (a regular file you own, mode 0400, no link)", EnvMetricsKeyFile) // never repeats the path or the key
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, fmt.Errorf("metrics listener: %s and %s are not a certificate and its private key", EnvMetricsCertFile, EnvMetricsKeyFile)
	}
	caPEM, err := env.ReadFile(c.ca)
	if err != nil {
		return nil, fmt.Errorf("metrics listener: %s cannot be read", EnvMetricsCAFile)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, fmt.Errorf("metrics listener: %s holds no PEM certificate", EnvMetricsCAFile)
	}
	return &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}, ClientCAs: pool, ClientAuth: tls.RequireAndVerifyClientCert}, nil
}

// newMetricsServer builds the listener's server, or none when it is not configured. Its address may not be the public listener's (NOEMA_CORE_ADDR, or the default of main) or the internal
// listener's: the same address would put the metrics on, or in front of, another listener. The server is TLS only: it has no plain-HTTP form.
func newMetricsServer(env Env, o *obsMetrics) (*tlsServer, error) {
	c, on, err := metricsSettings(env)
	if err != nil || !on {
		return nil, err
	}
	public := env.Getenv("NOEMA_CORE_ADDR")
	if public == "" {
		public = defaultAddr
	}
	if c.addr == public || (env.Getenv(EnvInternalAddr) != "" && c.addr == env.Getenv(EnvInternalAddr)) {
		return nil, fmt.Errorf("metrics listener: %s must be an address of its own, not the public or the internal listener's", EnvMetricsAddr)
	}
	cfg, err := metricsTLS(c, env)
	if err != nil {
		return nil, err
	}
	// A scrape is a GET with no body and one short answer, so the bound that main sets on the headers of a request holds for all of it: a slow or idle caller keeps no connection.
	return &tlsServer{&http.Server{Addr: c.addr, Handler: metricsHandler(o), TLSConfig: cfg, ReadHeaderTimeout: headerTimeout, ReadTimeout: headerTimeout, WriteTimeout: headerTimeout, IdleTimeout: headerTimeout}}, nil
}
