package awskms_test

// SEC-24 (A2146, A2018; REQ-SEC-005, REQ-AUD-006; INV-03, INV-07, INV-29): the signer built from the AWS KMS settings, under every fault of the key service in its own wire form. A fault gives no signature
// and a typed failure; a signature of the wrong key or for another message never leaves the signer; a throttled call is repeated with the same bytes under the same key; a redirect is not followed; an
// answer that is too large, short, not base64 or not JSON is a failure. SYNTHETIC values.

import (
	"bytes"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
)

func TestEveryFaultOfTheServiceGivesNoSignature(t *testing.T) {
	for name, tc := range map[string]struct {
		fault keyservicetest.Fault
		kind  signer.Failure
	}{
		"wrong key":       {keyservicetest.FaultWrongKey, signer.FailureBadSignature},
		"wrong message":   {keyservicetest.FaultWrongMessage, signer.FailureBadSignature},
		"short signature": {keyservicetest.FaultShortSignature, signer.FailureBadSignature},
		"not base64":      {keyservicetest.FaultNotBase64, signer.FailureBadSignature},
		"not json":        {keyservicetest.FaultNotJSON, signer.FailureBadSignature},
		"another alg":     {keyservicetest.FaultWrongAlgorithm, signer.FailureBadSignature},
		"huge answer":     {keyservicetest.FaultHugeAnswer, signer.FailureBadSignature},
		"disabled":        {keyservicetest.FaultDisabled, signer.FailureKeyDisabled},
		"denied":          {keyservicetest.FaultDenied, signer.FailureDenied},
		"redirect":        {keyservicetest.FaultRedirect, signer.FailureUnavailable},
		"internal":        {keyservicetest.FaultInternal, signer.FailureUnavailable},
		"key unavailable": {keyservicetest.FaultKeyUnavailable, signer.FailureUnavailable},
		"dropped":         {keyservicetest.FaultDropConnection, signer.FailureUnavailable},
		"throttled":       {keyservicetest.FaultThrottled, signer.FailureThrottled},
		"slow":            {keyservicetest.FaultSlow, signer.FailureTimeout},
	} {
		b := newBuildRig(t, "FOUNDER")
		s, err := b.s.NewSigner("trust.ed25519.1", b.svc.Public(b.trustRef), b.deps(true))
		if err != nil {
			t.Fatal(err)
		}
		b.svc.SetFault(tc.fault)
		sig, err := s.Sign(ctx5(t), []byte("noema/decision-grant/v2\x00{}"))
		if err == nil || sig != "" || signer.KindOf(err) != tc.kind {
			t.Errorf("%s: sig=%q kind=%q err=%v, want %q", name, sig, signer.KindOf(err), err, tc.kind)
		}
		b.svc.Release()
		if name == "redirect" && b.svc.RedirectTargetHits() != 0 {
			t.Errorf("the redirect was followed")
		}
	}
}

// A throttled call is repeated with the same bytes under the same key, and a second signature of the same bytes is the same signature (Ed25519 is deterministic), so a retry can never change what is signed.
func TestAThrottledCallIsRepeatedWithTheSameBytesUnderTheSameKey(t *testing.T) {
	b := newBuildRig(t, "FOUNDER")
	s, err := b.s.NewSigner("trust.ed25519.1", b.svc.Public(b.trustRef), b.deps(true))
	if err != nil {
		t.Fatal(err)
	}
	msg := []byte("noema/decision-grant/v2\x00{\"a\":1}")
	b.svc.FailTimes(keyservicetest.FaultThrottled, 1)
	first, err := s.Sign(ctx5(t), msg)
	if err != nil {
		t.Fatalf("one throttle with two attempts must still sign: %v", err)
	}
	reqs := b.svc.Requests()
	if len(reqs) != 2 || !bytes.Equal(reqs[0].Message, reqs[1].Message) || reqs[0].KeyRef != reqs[1].KeyRef || !bytes.Equal(reqs[0].Message, msg) {
		t.Fatalf("the attempts differ: %+v", reqs)
	}
	second, err := s.Sign(ctx5(t), msg)
	if err != nil || first != second {
		t.Fatalf("the same bytes gave another signature (%v)", err)
	}
	// throttled for longer than the attempts: no signature, and not one attempt more than the setting.
	b.svc.FailTimes(keyservicetest.FaultThrottled, 10)
	before := len(b.svc.Requests())
	if sig, err := s.Sign(ctx5(t), msg); err == nil || sig != "" || len(b.svc.Requests())-before != 2 {
		t.Fatalf("throttled past the attempts: sig=%q err=%v attempts=%d", sig, err, len(b.svc.Requests())-before)
	}
}

// The limit of the service's message is the setting; the double refuses one byte more, and a message over it is never sent.
func TestAMessageOverTheLimitIsNeverSent(t *testing.T) {
	b := newBuildRig(t, "FOUNDER")
	s, err := b.s.NewSigner("trust.ed25519.1", b.svc.Public(b.trustRef), b.deps(true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Sign(ctx5(t), bytes.Repeat([]byte("a"), 4096)); err != nil {
		t.Fatalf("a message at the limit: %v", err)
	}
	n := len(b.svc.Requests())
	if _, err := s.Sign(ctx5(t), bytes.Repeat([]byte("a"), 4097)); signer.KindOf(err) != signer.FailureOversize || len(b.svc.Requests()) != n {
		t.Fatalf("a message over the limit: %v, sent %d", err, len(b.svc.Requests())-n)
	}
}

func TestConcurrentSigningFromTheSettingsIsSafe(t *testing.T) {
	b := newBuildRig(t, "FOUNDER")
	s, err := b.s.NewSigner("trust.ed25519.1", b.svc.Public(b.trustRef), b.deps(true))
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := s.Sign(ctx5(t), []byte{byte(i), 7})
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	if b.svc.Signatures(b.trustRef) != 12 {
		t.Fatalf("%d signatures", b.svc.Signatures(b.trustRef))
	}
}
