package main

// OBS-06 · REQ-OBS-001, INV-29, INV-12, AGENT-13 (the review of noema#1630, Codex: a wrong or expired client certificate, and no tenant, principal or capability identity in the exposition). All keys and
// certificates are SYNTHETIC and made here.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
)

// An expired client certificate of the right CA is refused as a certificate of another CA is: the handshake fails and nothing is served.
func TestTheMetricsEndpointRefusesAnExpiredClientCertificate(t *testing.T) {
	ca := newTestCA(t, "synthetic-metrics-ca")
	crt, key := ca.issue(t, "core-metrics", true)
	r := newMetricsRigWith(t, ca, crt, key)
	roots := x509.NewCertPool()
	roots.AddCert(ca.cert)
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: nextSerial(), Subject: pkix.Name{CommonName: "scraper"}, NotBefore: validFrom, NotAfter: time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tpl, ca.cert, &k.PublicKey, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	expired := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: k}}}}}
	if code, _, err := r.get(t, expired, http.MethodGet, metricsPath); err == nil {
		t.Fatalf("an expired client certificate was answered with %d", code)
	}
	if code, _, err := r.get(t, r.withCert, http.MethodGet, metricsPath); err != nil || code != 200 {
		t.Fatalf("a valid certificate: %d %v", code, err)
	}
}

// The exposition names no tenant, principal, capability or reason: its label names are a closed set, so a scrape cannot be used to learn who or what exists, and a high-cardinality input cannot grow it.
func TestTheExpositionCarriesOnlyEnumLabels(t *testing.T) {
	r := newMetricsRig(t)
	_, body, err := r.get(t, r.withCert, http.MethodGet, metricsPath)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, m := range regexp.MustCompile(`([a-z_]+)="`).FindAllStringSubmatch(body, -1) {
		names[m[1]] = true
	}
	if !names["le"] {
		t.Fatalf("the label reader found no histogram bucket label in %d bytes: the test would pass on nothing", len(body))
	}
	allowed := map[string]bool{"le": true, "stage": true, "kind": true, "outcome": true, "gate": true, "class": true}
	var extra []string
	for n := range names {
		if !allowed[n] {
			extra = append(extra, n)
		}
	}
	sort.Strings(extra)
	if len(extra) > 0 {
		t.Fatalf("label names outside the closed set %v: %s", allowed, strings.Join(extra, ", "))
	}
	for _, banned := range []string{"tenant", "principal", "capability", "reason", "account"} {
		if strings.Contains(strings.ToLower(body), banned+"=") || strings.Contains(strings.ToLower(body), "_"+banned+"_id") {
			t.Errorf("the exposition carries a %s label", banned)
		}
	}
}
