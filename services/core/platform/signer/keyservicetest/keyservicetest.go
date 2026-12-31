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
	"regexp"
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
	FaultKeyUnavailable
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
	priv        ed25519.PrivateKey
	disabled    bool
	pending     bool
	window      int
	created     time.Time
	description string
	tags        map[string]string
	spec        string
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

	now         time.Time
	aliases     map[string]string
	targetCalls map[string]int
	bodies      map[string][][]byte
	targetFail  map[string]targetFault
	created     int
	lastStatus  int
	lastType    string
	region      string
	order       []string
	createSpec  string
	signing     int // Sign requests being answered now
	peakSign    int // the most Sign requests that were being answered at once since ResetPeakSigning
}

type targetFault struct {
	f Fault
	n int
}

type principal struct {
	name    string
	secret  string
	refs    map[string]bool // nil: every key
	sign    bool            // may call Sign and GetPublicKey
	control bool            // may create, alias, describe, disable and schedule deletion of keys
	token   string          // a session token the principal's requests must carry; empty: none
}

// New starts the double with one key per reference. Close is registered with the test.
func New(t *testing.T, label string, refs ...string) *Service {
	t.Helper()
	s := &Service{t: t, label: label, keys: map[string]*key{}, principals: map[string]principal{}, signatures: map[string]int{}, calls: map[string]int{}, release: make(chan struct{}),
		region: "eu-west-1", now: time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC), aliases: map[string]string{}, targetCalls: map[string]int{}, bodies: map[string][][]byte{}, targetFail: map[string]targetFault{}}
	for _, r := range refs {
		s.AddKey(r)
	}
	s.principals[s.AccessKeyID()] = principal{name: "default", secret: s.SecretAccessKey(), sign: true, control: true}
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
	s.keys[ref] = &key{priv: ed25519.NewKeyFromSeed(derive(s.label, "key "+ref)), created: s.now, spec: "ECC_NIST_EDWARDS25519"}
	s.order = append(s.order, ref)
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
	s.principals[accessKeyID] = principal{name: name, secret: secret, refs: allowed, sign: true}
	return accessKeyID, secret
}

// RotationPrincipal adds the control-plane principal of the design note (§2.4): it may create, alias, describe, disable and schedule the deletion of keys and read their public halves, and it may not sign.
func (s *Service) RotationPrincipal(name string) (accessKeyID, secret string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	accessKeyID = "SYNTHETIC" + hex.EncodeToString(derive(s.label, "access "+name)[:6])
	secret = hex.EncodeToString(derive(s.label, "secret "+name))
	s.principals[accessKeyID] = principal{name: name, secret: secret, control: true}
	return accessKeyID, secret
}

// RequireSessionToken makes the principal's requests carry this session token (x-amz-security-token, in the signed headers), as a short-lived credential from the security token service does.
func (s *Service) RequireSessionToken(accessKeyID, token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.principals[accessKeyID]
	p.token = token
	s.principals[accessKeyID] = p
}

// SetNow sets the time the double gives to a key it creates.
func (s *Service) SetNow(t time.Time) { s.mu.Lock(); s.now = t; s.mu.Unlock() }

// SetKeyCreated sets the creation date of a key.
func (s *Service) SetKeyCreated(ref string, t time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if k := s.keys[ref]; k != nil {
		k.created = t
	}
}

// KeyState is "Enabled", "Disabled" or "PendingDeletion", and "" for a reference that is not a key.
func (s *Service) KeyState(ref string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if k := s.keys[ref]; k != nil {
		return k.state()
	}
	return ""
}

// SetCreateSpec makes the double answer CreateKey with the metadata of another spec than the one asked for, as a service that lied would: for the test that a client checks what it was given.
func (s *Service) SetCreateSpec(spec string) { s.mu.Lock(); s.createSpec = spec; s.mu.Unlock() }

// AliasCreate names a key with an alias, as an operator's CreateAlias does.
func (s *Service) AliasCreate(name, ref string) { s.mu.Lock(); s.aliases[name] = ref; s.mu.Unlock() }

// KeyRefs are the references of every key, in the order they were made.
func (s *Service) KeyRefs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.order...)
}

// AccessKeyIDOf and SecretOf are the credentials of a principal made with Principal or RotationPrincipal, derived from its name.
func (s *Service) AccessKeyIDOf(name string) string {
	return "SYNTHETIC" + hex.EncodeToString(derive(s.label, "access "+name)[:6])
}

// SecretOf is the secret of the principal of that name.
func (s *Service) SecretOf(name string) string {
	return hex.EncodeToString(derive(s.label, "secret "+name))
}

// KeyCount is how many keys the double holds.
func (s *Service) KeyCount() int { s.mu.Lock(); defer s.mu.Unlock(); return len(s.keys) }

// KeyTag is the value of a tag of a key.
func (s *Service) KeyTag(ref, tag string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if k := s.keys[ref]; k != nil {
		return k.tags[tag]
	}
	return ""
}

// DeletionWindow is the pending window, in days, a key was scheduled for deletion with.
func (s *Service) DeletionWindow(ref string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if k := s.keys[ref]; k != nil {
		return k.window
	}
	return 0
}

// AliasTarget is the key an alias points at.
func (s *Service) AliasTarget(name string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.aliases[name]
	return r, ok
}

// RepointAlias points an alias at another key, as an operator's UpdateAlias does. It is for the test that a re-pointed alias changes nothing the signer sends.
func (s *Service) RepointAlias(name, ref string) {
	s.mu.Lock()
	s.aliases[name] = ref
	s.mu.Unlock()
}

// TargetCalls is how many requests arrived for an operation, for example "TrentService.CreateKey", whatever their answer.
func (s *Service) TargetCalls(target string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.targetCalls[target]
}

// Bodies are the request bodies the double received for an operation, in order.
func (s *Service) Bodies(target string) [][]byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([][]byte(nil), s.bodies[target]...)
}

// FailTarget makes the next n requests for one operation fail with f, whatever else is sent in between.
func (s *Service) FailTarget(target string, f Fault, n int) {
	s.mu.Lock()
	s.targetFail[target] = targetFault{f: f, n: n}
	s.mu.Unlock()
}

func (k *key) state() string {
	switch {
	case k.pending:
		return "PendingDeletion"
	case k.disabled:
		return "Disabled"
	}
	return "Enabled"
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

func (s *Service) current(target string) Fault {
	if tf := s.targetFail[target]; tf.n > 0 {
		tf.n--
		s.targetFail[target] = tf
		return tf.f
	}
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

func (s *Service) fail(w http.ResponseWriter, status int, typ string) {
	s.mu.Lock()
	s.lastStatus, s.lastType = status, typ
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/x-amz-json-1.1")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `{"__type":%q,"message":"synthetic"}`, typ)
}

// LastStatus, LastErrorType and LastContentType are what the double last answered with as an error, for the tests that read the wire form.
func (s *Service) LastStatus() int { s.mu.Lock(); defer s.mu.Unlock(); return s.lastStatus }

// LastErrorType is the type name of the last error the double sent.
func (s *Service) LastErrorType() string { s.mu.Lock(); defer s.mu.Unlock(); return s.lastType }

// LastContentType is the content type of every answer.
func (s *Service) LastContentType() string { return "application/x-amz-json-1.1" }

// request is every member of every request the double understands, with the names of the published API.
type request struct {
	KeyID               string `json:"KeyId"`
	Message             string
	MessageType         string
	SigningAlgorithm    string
	KeySpec             string
	KeyUsage            string
	Description         string
	Tags                []struct{ TagKey, TagValue string }
	AliasName           string
	TargetKeyID         string `json:"TargetKeyId"`
	PendingWindowInDays *int
}

func (s *Service) arn(ref string) string {
	return "arn:aws:kms:" + s.region + ":SYNTHETIC-ACCOUNT:key/" + ref
}

// resolve finds a key by its ID, its ARN or an alias, as the service does. The caller holds s.mu.
func (s *Service) resolve(id string) (string, *key) {
	if t, ok := s.aliases[id]; ok {
		id = t
	}
	if i := strings.LastIndex(id, ":key/"); i >= 0 {
		id = id[i+len(":key/"):]
	}
	return id, s.keys[id]
}

func (s *Service) metadata(ref string, k *key) map[string]any {
	return map[string]any{"AWSAccountId": "SYNTHETIC-ACCOUNT", "KeyId": ref, "Arn": s.arn(ref), "CreationDate": float64(k.created.UnixNano()) / 1e9, "Enabled": !k.disabled && !k.pending,
		"Description": k.description, "KeyUsage": "SIGN_VERIFY", "KeyState": k.state(), "Origin": "AWS_KMS", "KeySpec": k.spec,
		"SigningAlgorithms": []string{"ED25519_SHA_512", "ED25519_PH_SHA_512"}, "MultiRegion": false}
}

var aliasRe = regexp.MustCompile(`^alias/[a-zA-Z0-9/_-]+$`)

func (s *Service) handle(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return
	}
	target := r.Header.Get("X-Amz-Target")
	s.mu.Lock()
	fault := s.current(target)
	p, authErr := s.authenticate(r, body)
	s.targetCalls[target]++
	if authErr == nil {
		s.bodies[target] = append(s.bodies[target], append([]byte(nil), body...))
	}
	var req request
	parseErr := json.Unmarshal(body, &req)
	var msg []byte
	var msgErr error
	if authErr == nil && parseErr == nil && target == "TrentService.Sign" {
		msg, msgErr = base64.StdEncoding.DecodeString(req.Message)
		s.calls[req.KeyID]++
		s.requests = append(s.requests, Request{KeyRef: req.KeyID, Message: msg, Principal: p.name})
		if len(msg) > s.largest {
			s.largest = len(msg)
		}
	}
	ref, k := s.resolve(req.KeyID)
	canUse := authErr == nil && k != nil && p.sign && (p.refs == nil || p.refs[ref])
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
		s.fail(w, 400, "ThrottlingException")
		return
	case FaultInternal:
		s.fail(w, 500, "KMSInternalException")
		return
	case FaultKeyUnavailable:
		s.fail(w, 500, "KeyUnavailableException")
		return
	case FaultRedirect:
		http.Redirect(w, r, s.other.URL+"/", http.StatusTemporaryRedirect)
		return
	case FaultDenied:
		s.fail(w, 400, "AccessDeniedException")
		return
	case FaultNotJSON:
		if target != "TrentService.Sign" {
			w.Header().Set("Content-Type", "application/x-amz-json-1.1")
			_, _ = w.Write([]byte("<html>not json"))
			return
		}
	case FaultHugeAnswer:
		if target != "TrentService.Sign" {
			w.Header().Set("Content-Type", "application/x-amz-json-1.1")
			_, _ = w.Write(bytes.Repeat([]byte(" "), 1<<20))
			return
		}
	}
	if authErr != nil {
		s.fail(w, 400, "UnrecognizedClientException")
		return
	}
	if parseErr != nil {
		s.fail(w, 400, "SerializationException")
		return
	}
	switch target {
	case "TrentService.GetPublicKey":
		if !canUse && !(p.control && k != nil) {
			s.fail(w, 400, "AccessDeniedException")
			return
		}
		pub := k.priv.Public().(ed25519.PublicKey)
		if fault == FaultOtherPublicKey {
			pub = ed25519.NewKeyFromSeed(derive(s.label, "other public key")).Public().(ed25519.PublicKey)
		}
		der, _ := x509.MarshalPKIXPublicKey(pub)
		writeJSON(w, map[string]any{"KeyId": s.arn(ref), "PublicKey": base64.StdEncoding.EncodeToString(der), "KeySpec": k.spec, "KeyUsage": "SIGN_VERIFY",
			"SigningAlgorithms": []string{"ED25519_SHA_512", "ED25519_PH_SHA_512"}})
	case "TrentService.Sign":
		if !canUse {
			s.fail(w, 400, "AccessDeniedException")
			return
		}
		s.mu.Lock()
		lat := s.latency
		pending, dis := k.pending, k.disabled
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
			s.fail(w, 400, "ValidationException")
		case len(msg) > MessageLimit:
			s.fail(w, 400, "ValidationException")
		case pending:
			s.fail(w, 400, "KMSInvalidStateException")
		case dis || fault == FaultDisabled:
			s.fail(w, 400, "DisabledException")
		default:
			s.answer(w, ref, k, msg, fault)
		}
	default:
		s.control(w, target, p, req, fault)
	}
}

// control answers the key-management operations: only a principal with the control permission may call them.
func (s *Service) control(w http.ResponseWriter, target string, p principal, req request, fault Fault) {
	op := strings.TrimPrefix(target, "TrentService.")
	switch op {
	case "CreateKey", "CreateAlias", "UpdateAlias", "DescribeKey", "DisableKey", "ScheduleKeyDeletion":
	default:
		s.fail(w, 400, "UnknownOperationException")
		return
	}
	if !p.control {
		s.fail(w, 400, "AccessDeniedException")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	respond := func(status int, typ string) {
		s.lastStatus, s.lastType = status, typ
		w.Header().Set("Content-Type", "application/x-amz-json-1.1")
		w.WriteHeader(status)
		_, _ = fmt.Fprintf(w, `{"__type":%q,"message":"synthetic"}`, typ)
	}
	ref, k := s.resolve(req.KeyID)
	switch op {
	case "CreateKey":
		if req.KeySpec != "ECC_NIST_EDWARDS25519" || req.KeyUsage != "SIGN_VERIFY" {
			respond(400, "ValidationException")
			return
		}
		s.created++
		sum := sha256.Sum256([]byte(fmt.Sprintf("SYNTHETIC keyservicetest %s created key %d", s.label, s.created)))
		id := fmt.Sprintf("%x-%x-%x-%x-%x", sum[0:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
		spec := "ECC_NIST_EDWARDS25519"
		tags := map[string]string{}
		for _, t := range req.Tags {
			tags[t.TagKey] = t.TagValue
		}
		nk := &key{priv: ed25519.NewKeyFromSeed(derive(s.label, "created "+id)), created: s.now, description: req.Description, tags: tags, spec: spec}
		s.keys[id] = nk
		s.order = append(s.order, id)
		md := s.metadata(id, nk)
		if s.createSpec != "" {
			md["KeySpec"] = s.createSpec
		}
		writeJSON(w, map[string]any{"KeyMetadata": md})
	case "CreateAlias":
		_, tk := s.resolve(req.TargetKeyID)
		switch {
		case !aliasRe.MatchString(req.AliasName) || strings.HasPrefix(req.AliasName, "alias/aws/") || req.AliasName == "alias/":
			respond(400, "ValidationException")
		case tk == nil:
			respond(400, "NotFoundException")
		case s.aliases[req.AliasName] != "":
			respond(400, "AlreadyExistsException")
		default:
			tid, _ := s.resolve(req.TargetKeyID)
			s.aliases[req.AliasName] = tid
			writeJSON(w, map[string]any{})
		}
	case "UpdateAlias":
		tid, tk := s.resolve(req.TargetKeyID)
		switch {
		case s.aliases[req.AliasName] == "" || tk == nil:
			respond(400, "NotFoundException")
		default:
			s.aliases[req.AliasName] = tid
			writeJSON(w, map[string]any{})
		}
	case "DescribeKey":
		if k == nil {
			respond(400, "NotFoundException")
			return
		}
		writeJSON(w, map[string]any{"KeyMetadata": s.metadata(ref, k)})
	case "DisableKey":
		switch {
		case k == nil:
			respond(400, "NotFoundException")
		case k.pending:
			respond(400, "KMSInvalidStateException")
		default:
			k.disabled = true
			writeJSON(w, map[string]any{})
		}
	case "ScheduleKeyDeletion":
		switch {
		case k == nil:
			respond(400, "NotFoundException")
		case req.PendingWindowInDays == nil || *req.PendingWindowInDays < 1:
			respond(400, "ValidationException")
		case k.pending:
			respond(400, "KMSInvalidStateException")
		default:
			k.pending, k.window = true, *req.PendingWindowInDays
			writeJSON(w, map[string]any{"KeyId": s.arn(ref), "DeletionDate": float64(s.now.Add(time.Duration(*req.PendingWindowInDays) * 24 * time.Hour).Unix()), "KeyState": "PendingDeletion", "PendingWindowInDays": *req.PendingWindowInDays})
		}
	}
	_ = fault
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
	if p.token != "" && (r.Header.Get("X-Amz-Security-Token") != p.token || !contains(signed, "x-amz-security-token")) {
		return principal{}, fmt.Errorf("no valid session token")
	}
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

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
