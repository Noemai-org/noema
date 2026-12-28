package config

import (
	"encoding/pem"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// ENV-21: the CA of an upstream is read from a file directly inside CADir; it is only for an https upstream.
func TestTheUpstreamCAIsAFileAndOnlyForHTTPS(t *testing.T) {
	srv := httptest.NewTLSServer(nil)
	defer srv.Close()
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}))
	https := map[string]*url.URL{"fineract": {Scheme: "https", Host: "h"}, "plain": {Scheme: "http", Host: "h"}}
	c := &Config{}
	path := CADir + "/fineract.pem"
	got, err := c.UpstreamCAs(https, env(map[string]string{"HOSTILITY_PROXY_TLS_CA_FINERACT": path}), files(map[string]string{path: ca}))
	if err != nil || got["fineract"] == nil || len(got) != 1 {
		t.Fatalf("got %v %v", got, err)
	}
	for name, tc := range map[string]struct{ variable, path, content, want string }{
		"outside the directory": {"HOSTILITY_PROXY_TLS_CA_FINERACT", "/etc/passwd", ca, "directly inside"},
		"not a certificate":     {"HOSTILITY_PROXY_TLS_CA_FINERACT", path, "x", "no certificate"},
		"plain http upstream":   {"HOSTILITY_PROXY_TLS_CA_PLAIN", path, ca, "https"},
		"missing file":          {"HOSTILITY_PROXY_TLS_CA_FINERACT", path, "", "no such file"},
	} {
		m := map[string]string{}
		if tc.content != "" {
			m[tc.path] = tc.content
		}
		if _, err := c.UpstreamCAs(https, env(map[string]string{tc.variable: tc.path}), files(m)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: want %q, got %v", name, tc.want, err)
		}
	}
}
