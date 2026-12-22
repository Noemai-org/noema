package main

// obs_listener.go: the metrics endpoint. STUB: the red commit; the green commit replaces it.

import "net/http"

const (
	EnvMetricsAddr     = "NOEMA_METRICS_ADDR"
	EnvMetricsCertFile = "NOEMA_METRICS_TLS_CERT_FILE"
	EnvMetricsKeyFile  = "NOEMA_METRICS_TLS_KEY_FILE"
	EnvMetricsCAFile   = "NOEMA_METRICS_TLS_CA_FILE"
	metricsPath        = "/metrics"
)

func metricsHandler(o *obsMetrics) http.Handler { return http.NotFoundHandler() }

func newMetricsServer(env Env, o *obsMetrics) (*tlsServer, error) { return nil, nil }
