package managed

// SEC-24 (A2146, A2132, A2015; REQ-SEC-005, REQ-AUD-006; INV-29; SoT §47.4): the transport of the managed signer is one place that signs a request, checks a credential and sorts an answer, shared by
// the signer and by the key-management client of platform/signer/awskms. A real tenant takes a credential with a session token only; an endpoint is a setting and must be https. SYNTHETIC values only.

import (
	"net/http"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
)

// A2132: a short-lived credential has a session token (STS). A credential with an end but no session token is not one the platform issues for a real tenant: refused before any request.
func TestARealTenantRefusesACredentialWithNoSessionToken(t *testing.T) {
	for name, tc := range map[string]struct {
		token string
		real  bool
		ok    bool
	}{
		"real, token":     {"t1", true, true},
		"real, no token":  {"", true, false},
		"synthetic, none": {"", false, true},
	} {
		r := newRig(t, func(c *Config, svc *keyservicetest.Service) {
			c.Creds = staticCreds{Credentials{AccessKeyID: svc.AccessKeyID(), SecretAccessKey: svc.SecretAccessKey(), SessionToken: tc.token, Issued: epoch, Expires: epoch.Add(10 * time.Minute)}}
			c.RealTenant = tc.real
			if tc.real {
				c.Settings.Label = "FOUNDER"
			}
			if tc.token != "" {
				svc.RequireSessionToken(svc.AccessKeyID(), tc.token)
			}
		})
		_, err := r.s.Sign(ctx5(t), []byte("m"))
		if (err == nil) != tc.ok {
			t.Errorf("%s: err=%v, want ok=%v", name, err, tc.ok)
		}
		if !tc.ok && (signer.KindOf(err) != signer.FailureDenied || len(r.svc.Requests()) != 0) {
			t.Errorf("%s: kind=%q requests=%d, want denied and nothing sent", name, signer.KindOf(err), len(r.svc.Requests()))
		}
	}
}

// The session token is sent as x-amz-security-token and is part of what is signed: the double refuses a request without the token it was told to require.
func TestTheSessionTokenIsSentAndSigned(t *testing.T) {
	svc := keyservicetest.New(t, "managed", testRef)
	svc.RequireSessionToken(svc.AccessKeyID(), "token-A")
	for token, ok := range map[string]bool{"token-A": true, "token-B": false} {
		s, err := newAt(Config{KeyID: testKeyID, ProviderKey: testRef, Public: svc.Public(testRef), Region: testRegion, Settings: settings(), HTTP: svc.Client(), Clock: clock.NewManual(epoch),
			Creds: staticCreds{Credentials{AccessKeyID: svc.AccessKeyID(), SecretAccessKey: svc.SecretAccessKey(), SessionToken: token}}}, svc.URL())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Sign(ctx5(t), []byte("m")); (err == nil) != ok {
			t.Errorf("token %s: err=%v want ok=%v", token, err, ok)
		}
	}
}

// A2146: the endpoint is a setting, and it must be https. Anything else is refused before a credential is signed for it.
func TestAnEndpointMustBeHTTPSWithNothingElseInIt(t *testing.T) {
	svc := keyservicetest.New(t, "managed", testRef)
	good := Config{KeyID: testKeyID, ProviderKey: testRef, Public: svc.Public(testRef), Region: testRegion, Settings: settings(), HTTP: svc.Client(), Clock: clock.NewManual(epoch),
		Creds: staticCreds{Credentials{AccessKeyID: "x", SecretAccessKey: "y"}}}
	for _, ep := range []string{"http://kms.example.invalid", "ftp://kms.example.invalid", "https://", "https://user:pw@kms.example.invalid", "https://kms.example.invalid/x",
		"https://kms.example.invalid/?a=b", "https://kms.example.invalid/#f", "kms.example.invalid", "", "//kms.example.invalid", "https://kms.example.invalid:notaport"} {
		if _, err := NewAt(good, ep); err == nil {
			t.Errorf("endpoint %q was accepted", ep)
		}
	}
	for _, ep := range []string{"https://kms.example.invalid", "https://kms.example.invalid/", "https://kms.example.invalid:8443"} {
		if _, err := NewAt(good, ep); err != nil {
			t.Errorf("endpoint %q refused: %v", ep, err)
		}
	}
}

func TestARegionNameIsChecked(t *testing.T) {
	for r, ok := range map[string]bool{"eu-west-1": true, "us-gov-west-1": true, "EU-WEST-1": false, "eu west 1": false, "": false, "eu-west-1.evil": false} {
		if ValidRegion(r) != ok {
			t.Errorf("ValidRegion(%q) = %v", r, !ok)
		}
	}
}

// The transport is used by the key-management client too: it needs an endpoint (no derived one), refuses a redirect, and reports a failure as an enum with whether a retry may fix it.
func TestTheTransportNeedsAnEndpointAndNeverFollowsARedirect(t *testing.T) {
	svc := keyservicetest.New(t, "managed", testRef)
	tc := TransportConfig{Region: testRegion, Endpoint: svc.URL(), Settings: settings(), HTTP: svc.Client(), Clock: clock.NewManual(epoch),
		Creds: staticCreds{Credentials{AccessKeyID: svc.AccessKeyID(), SecretAccessKey: svc.SecretAccessKey()}}}
	noEndpoint := tc
	noEndpoint.Endpoint = ""
	if _, err := NewTransport(noEndpoint); err == nil {
		t.Fatal("a transport was built with no endpoint")
	}
	tr, err := NewTransport(tc)
	if err != nil {
		t.Fatal(err)
	}
	ok := tr.Do(ctx5(t), "TrentService.GetPublicKey", []byte(`{"KeyId":"`+testRef+`"}`))
	if ok.Kind != "" || len(ok.Data) == 0 {
		t.Fatalf("a good call: %+v", ok)
	}
	svc.SetFault(keyservicetest.FaultRedirect)
	red := tr.Do(ctx5(t), "TrentService.GetPublicKey", []byte(`{"KeyId":"`+testRef+`"}`))
	if red.Kind == "" || svc.RedirectTargetHits() != 0 {
		t.Fatalf("redirect: kind=%q hits=%d", red.Kind, svc.RedirectTargetHits())
	}
	svc.SetFault(keyservicetest.FaultThrottled)
	if th := tr.Do(ctx5(t), "TrentService.GetPublicKey", []byte(`{"KeyId":"`+testRef+`"}`)); th.Kind != signer.FailureThrottled || !th.Retry {
		t.Fatalf("throttled: %+v", th)
	}
	_ = http.StatusOK
}
