package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// MEM-01 (EC-X15): the image has no shell, so the container's health check is this program asking its own listener. It is healthy only when this service answers, and the question writes nothing.
func TestTheHealthCheckPassesOnlyOnThisServiceAndWritesNothing(t *testing.T) {
	writes := 0
	v := server{s: settings{maxBody: 1024, writeTimeout: time.Second}, write: func(context.Context, contracts.MemoryObservationV2) error { writes++; return nil }}
	probe := func(h http.Handler) error {
		srv := httptest.NewServer(h)
		defer srv.Close()
		_, port, _ := strings.Cut(strings.TrimPrefix(srv.URL, "http://"), ":")
		return probeHealth(settings{listen: "0.0.0.0:" + port, headerTimeout: 5 * time.Second})
	}
	if err := probe(v); err != nil {
		t.Errorf("this service: %v", err)
	}
	if writes != 0 {
		t.Errorf("the health check wrote %d observations", writes)
	}
	for name, h := range map[string]http.HandlerFunc{
		"another service":             func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusMethodNotAllowed) },
		"a service that takes a read": func(w http.ResponseWriter, _ *http.Request) { w.Header().Set(syntheticHeader, "true") },
	} {
		if probe(h) == nil {
			t.Errorf("%s is taken for this one", name)
		}
	}
	if probeHealth(settings{listen: "127.0.0.1:1", headerTimeout: time.Second}) == nil {
		t.Error("nothing listens and the check passes")
	}
	if probeHealth(settings{listen: "no port", headerTimeout: time.Second}) == nil {
		t.Error("an address with no port passes")
	}
}
