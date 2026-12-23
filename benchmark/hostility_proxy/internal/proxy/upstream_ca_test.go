package proxy_test

import (
	"crypto/x509"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/Noemai-org/noema/benchmark/hostility_proxy/internal/numbers"
	"github.com/Noemai-org/noema/benchmark/hostility_proxy/internal/proxy"
)

// ENV-21, ENV-22: Fineract serves a certificate from a synthetic bench CA that the proxy alone trusts, for that one upstream. SYNTHETIC.
func TestABenchCAIsTrustedOnlyForTheUpstreamItIsGivenFor(t *testing.T) {
	up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{}`)) }))
	t.Cleanup(up.Close)
	roots := x509.NewCertPool()
	roots.AddCert(up.Certificate())
	table := vellumTable(t)
	base, _ := url.Parse(up.URL)
	ups := map[string]*url.URL{}
	for _, name := range table.UpstreamNames() {
		ups[name] = base
	}
	mapper, err := numbers.New([]byte(numberKey))
	if err != nil {
		t.Fatal(err)
	}
	srv, err := proxy.New(proxy.Options{Routes: table, Upstreams: ups, UpstreamRoots: map[string]*x509.CertPool{"fineract": roots}, Numbers: mapper, BenchToken: benchToken,
		Log: slog.New(slog.NewJSONHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	front := httptest.NewServer(srv.DataHandler())
	t.Cleanup(front.Close)
	for path, want := range map[string]int{"/vellum/fineract/v1/clients/5": http.StatusOK, "/vellum/ledger/v1/describe": http.StatusBadGateway} {
		res, err := http.Get(front.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("%s answered %d, want %d", path, res.StatusCode, want)
		}
	}
}
