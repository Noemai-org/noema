// Package keyservicetest is a SYNTHETIC test double of a managed key service (SEC-24, A2018; design note §6). It runs in process on loopback behind TLS, speaks the request form the managed signer
// uses (a JSON body, the target named in a header, Signature Version 4), holds keys it derives from a label at start and never stores or prints, and has the failures a real service has, each switched on
// by a test and none of them timed by the wall clock: slow (the answer is held until the caller gives up), a dropped connection, throttled, an internal error, denied, a disabled key, a signature of the
// wrong size, not base64, not JSON, another key's signature, a signature of another message, another algorithm named, an answer that is too large, another public key, a redirect.
//
// It is a double of a boundary the repository does not own, not a mock of a failure of its own code (AGENT-12: Tushe's FaultPlans and the hostility proxy do not reach a key service). No real key, account
// or credential is in it: the access key and secret it hands out are derived from the label and mean nothing anywhere else. It is for tests only; no core binary imports it.
package keyservicetest

import (
	"bytes"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// Fault is a failure the double can be switched into.
type Fault int

// The faults. FaultNone is a service that works.
const (
	FaultNone Fault = iota
	FaultSlow
	FaultDropConnection
	FaultThrottled
	FaultInternal
	FaultDenied
	FaultDisabled
	FaultShortSignature
	FaultNotBase64
	FaultNotJSON
	FaultWrongKey
	FaultWrongMessage
	FaultWrongAlgorithm
	FaultHugeAnswer
	FaultOtherPublicKey
	FaultRedirect
)

// MessageLimit is the message size the double accepts, the 4096 bytes the design note records for the provider it recommends.
const MessageLimit = 4096

// Request is what the double saw of one Sign request.
type Request struct {
	KeyRef    string
	Message   []byte
	Principal string
}

type key struct {
	priv     ed25519.PrivateKey
	disabled bool
}

// Service is the double.
type Service struct {
	t     *testing.T
	label string
	srv   *httptest.Server
	other *httptest.Server

	mu         sync.Mutex
	keys       map[string]*key
	principals map[string]principal // by access key ID
	fault      Fault
	failTimes  int
	failFault  Fault
	requests   []Request
	signatures map[string]int
	calls      map[string]int
	largest    int
	redirects  int
	release    chan struct{}
	latency    time.Duration
	signing    int // Sign requests being answered now
	peakSign   int // the most Sign requests that were being answered at once since ResetPeakSigning
}

type principal struct {
	name   string
	secret string
	refs   map[string]bool // nil: every key
}

// New starts the double with one key per reference. Close is registered with the test.
func New(t *testing.T, label string, refs ...string) *Service {
	t.Helper()
	s := &Service{t: t, label: label, keys: map[string]*key{}, principals: map[string]principal{}, signatures: map[string]int{}, calls: map[string]int{}, release: make(chan struct{})}
	for _, r := range refs {
		s.AddKey(r)
	}
	s.principals[s.AccessKeyID()] = principal{name: "default", secret: s.SecretAccessKey()}
	s.other = httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		s.mu.Lock()
		s.redirects++
		s.mu.Unlock()
	}))
	s.srv = httptest.NewTLSServer(http.HandlerFunc(s.handle))
	t.Cleanup(func() {
		s.Release()
		s.srv.Close()
		s.other.Close()
	})
	return s
}

func derive(label, what string) []byte {
	sum := sha256.Sum256([]byte("SYNTHETIC keyservicetest " + label + " " + what + " (AGENT-25)"))
	return sum[:]
}

// AddKey creates a key for a reference (a new key version, for a rotation).
func (s *Service) AddKey(ref string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys[ref] = &key{priv: ed25519.NewKeyFromSeed(derive(s.label, "key "+ref))}
}

// DisableKey disables a key: a Sign for it is answered as a disabled key.
func (s *Service) DisableKey(ref string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if k := s.keys[ref]; k != nil {
		k.disabled = true
	}
}

// AccessKeyID and SecretAccessKey are the double's default principal: derived from the label, valid for every key, and good nowhere else.
func (s *Service) AccessKeyID() string {
	return "SYNTHETIC" + hex.EncodeToString(derive(s.label, "access")[:6])
}

// SecretAccessKey is the secret of the default principal.
func (s *Service) SecretAccessKey() string { return hex.EncodeToString(derive(s.label, "secret")) }

// Principal adds a principal that may use only the named keys (a separate identity per power, design note §2.4) and returns its access key ID and secret.
func (s *Service) Principal(name string, refs ...string) (accessKeyID, secret string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	accessKeyID = "SYNTHETIC" + hex.EncodeToString(derive(s.label, "access "+name)[:6])
	secret = hex.EncodeToString(derive(s.label, "secret "+name))
	allowed := map[string]bool{}
	for _, r := range refs {
		allowed[r] = true
	}
	s.principals[accessKeyID] = principal{name: name, secret: secret, refs: allowed}
	return accessKeyID, secret
}

// URL is the base URL of the double (https on loopback).
func (s *Service) URL() string { return s.srv.URL }

// Client is an HTTP client that trusts the double's certificate.
func (s *Service) Client() *http.Client { return s.srv.Client() }

// Public is the public key of a reference.
func (s *Service) Public(ref string) ed25519.PublicKey {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.keys[ref].priv.Public().(ed25519.PublicKey)
}

// SetFault switches every following request into the fault (FaultNone to heal).
func (s *Service) SetFault(f Fault) { s.mu.Lock(); s.fault = f; s.mu.Unlock() }

// FailTimes makes the next n requests fail with f and then the service works again.
func (s *Service) FailTimes(f Fault, n int) {
	s.mu.Lock()
	s.failFault, s.failTimes = f, n
	s.mu.Unlock()
}

// PeakSigning is the most Sign requests the service was answering at the same moment since the last ResetPeakSigning (or since it started). It lets a test say that two signings did, or did not, overlap
// without a wall-clock ratio, which a loaded machine bends.
func (s *Service) PeakSigning() int { s.mu.Lock(); defer s.mu.Unlock(); return s.peakSign }

// ResetPeakSigning starts a new count of the most Sign requests answered at once.
func (s *Service) ResetPeakSigning() { s.mu.Lock(); s.peakSign = s.signing; s.mu.Unlock() }

// SetLatency makes every answer to a Sign request take at least d. It is for the measurement of what a slow service does to a tenant's Record append (design note §4.4); a fault test uses FaultSlow.
func (s *Service) SetLatency(d time.Duration) { s.mu.Lock(); s.latency = d; s.mu.Unlock() }

// Release lets every held slow request go.
func (s *Service) Release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case <-s.release:
	default:
		close(s.release)
	}
}

// Requests are the Sign requests the double received, in order.
func (s *Service) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

// Calls is how many Sign requests arrived for a reference, whatever their answer.
func (s *Service) Calls(ref string) int { s.mu.Lock(); defer s.mu.Unlock(); return s.calls[ref] }

// Signatures is how many valid signatures the double gave for a reference: what a reconciliation with the Record counts (design note D7).
func (s *Service) Signatures(ref string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.signatures[ref]
}

// LargestMessage is the size of the largest message the double was asked to sign.
func (s *Service) LargestMessage() int { s.mu.Lock(); defer s.mu.Unlock(); return s.largest }

// RedirectTargetHits is how many requests reached the host a redirect pointed at.
func (s *Service) RedirectTargetHits() int { s.mu.Lock(); defer s.mu.Unlock(); return s.redirects }

func (s *Service) current() Fault {
	if s.failTimes > 0 {
		s.failTimes--
		return s.failFault
	}
	return s.fault
}

// dropConnection closes the connection without writing a byte.
func dropConnection(w http.ResponseWriter) {
	if hj, ok := w.(http.Hijacker); ok {
		if c, _, err := hj.Hijack(); err == nil {
			_ = c.Close()
		}
	}
}

func fail(w http.ResponseWriter, status int, typ string) {
	w.Header().Set("Content-Type", "application/x-amz-json-1.1")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `{"__type":%q,"message":"synthetic"}`, typ)
}

func (s *Service) handle(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return
	}
	s.mu.Lock()
	fault := s.current()
	p, authErr := s.authenticate(r, body)
	target := r.Header.Get("X-Amz-Target")
	var req struct {
		KeyID, Message, MessageType, SigningAlgorithm string
	}
	parseErr := json.Unmarshal(body, &req)
	var msg []byte
	var msgErr error
	k := s.keys[req.KeyID]
	if authErr == nil && parseErr == nil && target == "TrentService.Sign" {
		msg, msgErr = base64.StdEncoding.DecodeString(req.Message)
		s.calls[req.KeyID]++
		s.requests = append(s.requests, Request{KeyRef: req.KeyID, Message: msg, Principal: p.name})
		if len(msg) > s.largest {
			s.largest = len(msg)
		}
	}
	allowed := authErr == nil && k != nil && (p.refs == nil || p.refs[req.KeyID])
	disabled := k != nil && k.disabled
	s.mu.Unlock()
	switch fault {
	case FaultSlow:
		select {
		case <-s.release:
		case <-r.Context().Done():
		}
		// A slow service never answers: returning here would make net/http write an empty 200 that a client can read as an answer, so the connection is closed instead.
		dropConnection(w)
		return
	case FaultDropConnection:
		dropConnection(w)
		return
	case FaultThrottled:
		fail(w, 400, "ThrottlingException")
		return
	case FaultInternal:
		fail(w, 500, "KMSInternalException")
		return
	case FaultRedirect:
		http.Redirect(w, r, s.other.URL+"/", http.StatusTemporaryRedirect)
		return
	case FaultDenied:
		fail(w, 400, "AccessDeniedException")
		return
	}
	if parseErr != nil {
		fail(w, 400, "SerializationException")
		return
	}
	if !allowed {
		fail(w, 400, "AccessDeniedException")
		return
	}
	switch target {
	case "TrentService.GetPublicKey":
		pub := k.priv.Public().(ed25519.PublicKey)
		if fault == FaultOtherPublicKey {
			pub = ed25519.NewKeyFromSeed(derive(s.label, "other public key")).Public().(ed25519.PublicKey)
		}
		der, _ := x509.MarshalPKIXPublicKey(pub)
		writeJSON(w, map[string]any{"KeyId": req.KeyID, "PublicKey": base64.StdEncoding.EncodeToString(der), "KeySpec": "ECC_NIST_EDWARDS25519", "SigningAlgorithms": []string{"ED25519_SHA_512"}})
	case "TrentService.Sign":
		s.mu.Lock()
		lat := s.latency
		s.signing++
		s.peakSign = max(s.peakSign, s.signing)
		s.mu.Unlock()
		defer func() { s.mu.Lock(); s.signing--; s.mu.Unlock() }()
		if lat > 0 {
			select {
			case <-time.After(lat):
			case <-r.Context().Done():
				return
			}
		}
		switch {
		case msgErr != nil || req.MessageType != "RAW" || req.SigningAlgorithm != "ED25519_SHA_512":
			fail(w, 400, "ValidationException")
		case len(msg) > MessageLimit:
			fail(w, 400, "ValidationException")
		case disabled || fault == FaultDisabled:
			fail(w, 400, "DisabledException")
		default:
			s.answer(w, req.KeyID, k, msg, fault)
		}
	default:
		fail(w, 400, "UnknownOperationException")
	}
}

func (s *Service) answer(w http.ResponseWriter, ref string, k *key, msg []byte, fault Fault) {
	sig := ed25519.Sign(k.priv, msg)
	alg := "ED25519_SHA_512"
	switch fault {
	case FaultShortSignature:
		sig = sig[:63]
	case FaultWrongKey:
		sig = ed25519.Sign(ed25519.NewKeyFromSeed(derive(s.label, "another key")), msg)
	case FaultWrongMessage:
		sig = ed25519.Sign(k.priv, append(append([]byte(nil), msg...), 0))
	case FaultWrongAlgorithm:
		alg = "ED25519_PH_SHA_512"
	case FaultNotJSON:
		w.Header().Set("Content-Type", "application/x-amz-json-1.1")
		_, _ = w.Write([]byte("<html>not json"))
		return
	case FaultHugeAnswer:
		w.Header().Set("Content-Type", "application/x-amz-json-1.1")
		_, _ = w.Write(bytes.Repeat([]byte(" "), 1<<20))
		return
	}
	enc := base64.StdEncoding.EncodeToString(sig)
	if fault == FaultNotBase64 {
		enc = "!!!not base64!!!"
	}
	if fault == FaultNone {
		s.mu.Lock()
		s.signatures[ref]++
		s.mu.Unlock()
	}
	writeJSON(w, map[string]any{"KeyId": ref, "Signature": enc, "SigningAlgorithm": alg})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/x-amz-json-1.1")
	_ = json.NewEncoder(w).Encode(v)
}

// authenticate checks the request's Signature Version 4 with its own, separate implementation (the managed signer's is another), and returns the principal. The caller holds s.mu.
func (s *Service) authenticate(r *http.Request, body []byte) (principal, error) {
	auth := r.Header.Get("Authorization")
	const pre = "AWS4-HMAC-SHA256 "
	if !strings.HasPrefix(auth, pre) {
		return principal{}, fmt.Errorf("no signature")
	}
	parts := map[string]string{}
	for _, f := range strings.Split(strings.TrimPrefix(auth, pre), ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(f), "=")
		parts[k] = v
	}
	cred := strings.Split(parts["Credential"], "/")
	if len(cred) != 5 {
		return principal{}, fmt.Errorf("bad credential")
	}
	p, ok := s.principals[cred[0]]
	if !ok {
		return principal{}, fmt.Errorf("unknown principal")
	}
	signed := strings.Split(parts["SignedHeaders"], ";")
	sort.Strings(signed)
	var canonHeaders strings.Builder
	for _, h := range signed {
		v := r.Header.Get(h)
		if h == "host" {
			v = r.Host
		}
		canonHeaders.WriteString(h + ":" + strings.Join(strings.Fields(v), " ") + "\n")
	}
	bodySum := sha256.Sum256(body)
	canonical := strings.Join([]string{r.Method, r.URL.EscapedPath(), r.URL.RawQuery, canonHeaders.String(), strings.Join(signed, ";"), hex.EncodeToString(bodySum[:])}, "\n")
	cs := sha256.Sum256([]byte(canonical))
	scope := strings.Join(cred[1:], "/")
	toSign := strings.Join([]string{"AWS4-HMAC-SHA256", r.Header.Get("X-Amz-Date"), scope, hex.EncodeToString(cs[:])}, "\n")
	k := []byte("AWS4" + p.secret)
	for _, part := range cred[1:] {
		m := hmac.New(sha256.New, k)
		m.Write([]byte(part))
		k = m.Sum(nil)
	}
	m := hmac.New(sha256.New, k)
	m.Write([]byte(toSign))
	if !hmac.Equal([]byte(hex.EncodeToString(m.Sum(nil))), []byte(parts["Signature"])) {
		return principal{}, fmt.Errorf("signature mismatch")
	}
	return p, nil
}
