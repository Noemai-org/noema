package webhook

// CON-15 (AGENTS section 10): outside the simulator only a public address is connected to, whatever the name resolved to. SYNTHETIC.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

func TestOnlyAPublicAddressIsConnectedTo(t *testing.T) {
	for _, a := range []string{"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1", "0.0.0.0", "0.1.2.3", "224.0.0.1", "240.0.0.1", "255.255.255.255", "192.0.0.8",
		"198.18.0.1", "192.0.2.1", "::1", "::", "fe80::1", "fc00::1", "fd12::1", "ff02::1", "::ffff:127.0.0.1", "::ffff:10.0.0.1", "64:ff9b::7f00:1", "64:ff9b:1::1", "2002:7f00:1::", "2001::1", "2001:db8::1"} {
		if public(netip.MustParseAddr(a)) {
			t.Errorf("%s is taken as public", a)
		}
	}
	for _, a := range []string{"8.8.8.8", "172.15.0.1", "172.32.0.1", "100.128.0.1", "2606:4700::1", "::ffff:8.8.8.8"} {
		if !public(netip.MustParseAddr(a)) {
			t.Errorf("%s is taken as private", a)
		}
	}
	if public(netip.Addr{}) || publicOnly("tcp", "no address", nil) == nil {
		t.Error("an address that cannot be read is taken as public")
	}
}

// A name that passes the configuration and resolves to this machine is refused at the connection, before a byte is sent.
func TestANameThatResolvesToAPrivateAddressGetsNothing(t *testing.T) {
	reached := 0
	s := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached++ }))
	defer s.Close()
	host := strings.Replace(strings.TrimPrefix(s.URL, "https://"), "127.0.0.1", "localhost", 1)
	for synthetic, refused := range map[bool]bool{false: true, true: false} {
		base, err := address("https://"+host, host, synthetic)
		if err != nil {
			t.Fatal(err)
		}
		c := newClient(base, 5*time.Second, 1<<10, synthetic)
		c.http.Transport.(*http.Transport).TLSClientConfig = s.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
		c.http.Transport.(*http.Transport).TLSClientConfig.ServerName = "example.com" // the test certificate's name
		_, err = c.do(context.Background(), http.MethodPost, "/deliveries", "X-Test", "SYNTHETIC", []byte("{}"))
		if errors.Is(err, connectorsdk.ErrNotSent) != refused || (reached == 0) != refused {
			t.Errorf("synthetic %v: %v, reached %d times", synthetic, err, reached)
		}
		if err != nil && strings.Contains(err.Error(), "localhost") {
			t.Errorf("the error names the address: %v", err)
		}
		reached = 0
	}
}
