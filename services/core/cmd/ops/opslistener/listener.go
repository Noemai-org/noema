package opslistener

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// The settings of the ops listener. Every one is required and none has a default (AGENT-16, A330). The composition that builds the listener reads them and passes the file
// names here.
const (
	// EnvServerCertFile and EnvServerKeyFile are the listener's own certificate and private key (PEM, file-mounted).
	EnvServerCertFile = "NOEMA_OPS_TLS_CERT_FILE"
	EnvServerKeyFile  = "NOEMA_OPS_TLS_KEY_FILE"
	// EnvClientCAFile is the operator CA (PEM, file-mounted): the only root a client certificate is verified against. The system's roots are never used.
	EnvClientCAFile = "NOEMA_OPS_CLIENT_CA_FILE"
)

// Switcher sets the tenant's kill switch. *controlplane.Switch implements it. It has no clear: that is BrakeClearer's, for a person (A2268).
type Switcher interface {
	Set(ctx context.Context, tenantID, correlationID string, c controlplane.Caller) error
}

// Braker engages one scope of the scoped emergency brake (A866). *controlplane.Switch implements it. It has no clear: that is BrakeClearer's, for a person (A2165).
type Braker interface {
	Engage(ctx context.Context, tenantID, correlationID string, scope brake.Scope, c controlplane.Caller) error
}

// FreezeResolver clears a compensation freeze on a decision's authority (A799, A802; INV-12, INV-20). The caller is the verified certificate's identity; the resolver checks that the decision of the
// tenant names the freeze row, appends CONTRADICTION_FREEZE_CLEARED in one transaction, and returns ErrFreezeNotFound for a decision or a row that is not the tenant's and ErrFreezeRefused for a
// decision that does not name the row or does not lift the freeze.
type FreezeResolver interface {
	Resolve(ctx context.Context, tenantID, correlationID, freezeEventID, decisionID string, c controlplane.Caller) error
}

// QualificationProvisioner checks, signs and stores one connector qualification record for a tenant (EXE-15; REQ-OPS-006; A1024, A1046). The record it is given has no signature: signing is the
// provisioner's own act, made after it has checked the record against the evidence, and it stores the signed bytes through the database's one definer function as the tenant's admin emitter login.
// It returns ErrQualificationNoTenant for a tenant it holds no login for, ErrQualificationRefused for a record the evidence or the table does not allow, and ErrQualificationExists for a record
// that is already stored.
type QualificationProvisioner interface {
	Provision(ctx context.Context, tenantID string, r contracts.ConnectorQualificationRecordV1, c controlplane.Caller) error
}

// Errors of a qualification provisioning.
var (
	ErrQualificationNoTenant = errors.New("opslistener: no admin login for this tenant")
	ErrQualificationRefused  = errors.New("opslistener: the qualification record is refused")
	ErrQualificationExists   = errors.New("opslistener: the qualification record already exists")
)

// Errors of a freeze resolution.
var (
	ErrFreezeNotFound = errors.New("opslistener: no such decision or freeze row for this tenant")
	ErrFreezeRefused  = errors.New("opslistener: the decision does not clear this freeze row")
)

// Config is the listener's whole configuration. Every field is required.
type Config struct {
	ServerCertFile string
	ServerKeyFile  string
	ClientCAFile   string
	// ReadFile reads a public file (the certificate and the CA). ReadSecret reads the private key and is the checked secret reader (SEC-09, REQ-SEC-009).
	ReadFile   func(path string) ([]byte, error)
	ReadSecret func(path string) ([]byte, error)
	// Clock is the only source of time, for certificate validity (INV-21).
	Clock clock.Clock
	// Switch is the kill switch path.
	Switch Switcher
	// CorrelationIDs gives the correlation ID of one request (a corr_ ID). Without one, nothing is called: there would be no Record trail.
	CorrelationIDs func() (string, error)
	// HeaderTimeout bounds reading a request's headers and the graceful stop of Serve.
	HeaderTimeout time.Duration
	// ReadTimeout bounds reading a whole request, body included. IdleTimeout bounds a kept-alive connection between requests. MaxHeaderBytes bounds the request headers.
	ReadTimeout    time.Duration
	IdleTimeout    time.Duration
	MaxHeaderBytes int
	// WriteTimeout bounds writing a response. MaxCertValidity is the longest validity an operator certificate may have (A783): a certificate valid for longer is refused, so a lost one
	// stops working within that time (there is no revocation list).
	WriteTimeout    time.Duration
	MaxCertValidity time.Duration
	// Freezes resolves a compensation freeze (A799, A802). Required.
	Freezes FreezeResolver
	// Brakes engages the capability and principal scopes (A866, A2165). Required once the route is built.
	Brakes Braker
	// Qualifications signs and stores a connector qualification record (A1024, A1046). Required.
	Qualifications QualificationProvisioner
	// Modes verifies an operator's token and changes a capability's mode (TRU-22). OPTIONAL: a process with no operator settings serves no mode route (AGENT-16: nothing is guessed), and the mode of every
	// capability then stays what provisioning set.
	Modes ModeChanger
	// Handoffs verifies an operator's token and opens a handoff (EXE-18, A2021). OPTIONAL, as Modes is and for the same reason: without the operator settings nobody can be known, so there is no route.
	Handoffs HandoffOpener
	// Views serves the read-only mode preview and the facts of the capabilities (UI-08). OPTIONAL: without it neither route is served.
	Views ModeViews
	// BrakeClears verifies an operator's token and clears the tenant's switch or one scope of the brake (A2165, A2268). OPTIONAL, as Modes is and for the same reason: without the operator settings every clear is refused.
	BrakeClears BrakeClearer
	// Held verifies an operator's token and takes the operator's decision on a held action (UI-08, O9). OPTIONAL, as Modes is and for the same reason. With it HeldReasonMax is required: the most characters of
	// the operator's words, the enterprise's value, with no default (AGENT-16); it bounds what the route reads.
	Held          HeldDecider
	HeldReasonMax int
	// AnchorCorrections verifies a person's token and corrects one wrong anchor of the write-once anchor store (REC-07, A2241). OPTIONAL, as Modes is and for the same reason: without the operator settings nobody
	// can be known, so there is no route. The correction also needs the Record key and the anchor store, which only a deployment that decides to give them to this process has (see status/REC-07-correction-operator-action.md).
	AnchorCorrections AnchorCorrector
}

var (
	// principalRe is the grammar of the Record actor's name part (contracts record-event v3): a certificate whose name does not match is not a usable identity.
	principalRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}\z`)
	// tenantRe is the tenant ID of common.v1.
	tenantRe = regexp.MustCompile(`^ten_[0-9A-Za-z]{2,32}\z`)
)

// Listener is the ops listener.
type Listener struct {
	cfg   Config
	tls   *tls.Config
	roots *x509.CertPool
}

// New reads the certificates and builds the listener. Its errors name the setting or the field and never a path's content or a key.
func New(cfg Config) (*Listener, error) {
	for _, s := range []struct {
		name string
		ok   bool
	}{
		{EnvServerCertFile, cfg.ServerCertFile != ""}, {EnvServerKeyFile, cfg.ServerKeyFile != ""}, {EnvClientCAFile, cfg.ClientCAFile != ""},
		{"ReadFile", cfg.ReadFile != nil}, {"ReadSecret", cfg.ReadSecret != nil}, {"Clock", cfg.Clock != nil}, {"Switch", cfg.Switch != nil},
		{"CorrelationIDs", cfg.CorrelationIDs != nil}, {"HeaderTimeout", cfg.HeaderTimeout > 0},
		{"ReadTimeout", cfg.ReadTimeout > 0}, {"IdleTimeout", cfg.IdleTimeout > 0}, {"MaxHeaderBytes", cfg.MaxHeaderBytes > 0},
		{"WriteTimeout", cfg.WriteTimeout > 0}, {"MaxCertValidity", cfg.MaxCertValidity > 0}, {"Freezes", cfg.Freezes != nil}, {"Brakes", cfg.Brakes != nil}, {"HeldReasonMax", cfg.Held == nil || cfg.HeldReasonMax > 0}, {"Qualifications", cfg.Qualifications != nil},
	} {
		if !s.ok {
			return nil, fmt.Errorf("opslistener: %s is required and has no default", s.name)
		}
	}
	certPEM, err := cfg.ReadFile(cfg.ServerCertFile)
	if err != nil {
		return nil, fmt.Errorf("opslistener: %s cannot be read", EnvServerCertFile)
	}
	keyPEM, err := cfg.ReadSecret(cfg.ServerKeyFile)
	if err != nil {
		return nil, fmt.Errorf("opslistener: %s cannot be read as a secret", EnvServerKeyFile)
	}
	caPEM, err := cfg.ReadFile(cfg.ClientCAFile)
	if err != nil {
		return nil, fmt.Errorf("opslistener: %s cannot be read", EnvClientCAFile)
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM) // its error can name a PEM block type, never the key: it is dropped all the same
	if err != nil {
		return nil, fmt.Errorf("opslistener: %s and %s are not a certificate and its private key", EnvServerCertFile, EnvServerKeyFile)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caPEM) {
		return nil, fmt.Errorf("opslistener: %s holds no PEM certificate", EnvClientCAFile)
	}
	return &Listener{cfg: cfg, roots: roots, tls: &tls.Config{
		MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{pair}, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots, Time: cfg.Clock.Now,
	}}, nil
}

// TLSConfig is the listener's TLS configuration: client certificates required and verified against the operator CA only.
func (l *Listener) TLSConfig() *tls.Config { return l.tls.Clone() }

// Handler serves the routes. It checks the client certificate itself, whatever the TLS layer did.
func (l *Listener) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/ops/tenants/{tenant}/kill-switch:set", l.setSwitch)
	mux.HandleFunc("POST /v1/ops/tenants/{tenant}/kill-switch:clear", l.clearSwitch)
	mux.HandleFunc("POST /v1/ops/tenants/{tenant}/freezes/{freeze}/resolve", l.resolveFreeze)
	mux.HandleFunc("POST /v1/ops/tenants/{tenant}/brakes/{kind}/{keyaction}", l.changeScope)
	mux.HandleFunc("POST /v1/ops/tenants/{tenant}/connector-qualifications", l.provisionQualification)
	if l.cfg.Modes != nil {
		mux.HandleFunc("POST /v1/ops/tenants/{tenant}/modes", l.changeMode)
	}
	if l.cfg.Views != nil {
		mux.HandleFunc("POST /v1/ops/tenants/{tenant}/modes:preview", l.previewRoute)
		mux.HandleFunc("POST /v1/ops/tenants/{tenant}/capabilities:facts", l.factsRoute)
	}
	if l.cfg.Handoffs != nil {
		mux.HandleFunc("POST /v1/ops/tenants/{tenant}/handoffs/{handoff}/open", l.openHandoff)
	}
	if l.cfg.Held != nil {
		mux.HandleFunc("POST /v1/ops/tenants/{tenant}/actions/{ref}/hold-decision", l.decideHeld)
	}
	if l.cfg.AnchorCorrections != nil {
		mux.HandleFunc("POST /v1/ops/tenants/{tenant}/anchor-corrections", l.correctAnchor)
	}
	return mux
}

// Serve answers on ln over mutual TLS until ctx ends, then stops gracefully and returns nil.
func (l *Listener) Serve(ctx context.Context, ln net.Listener) error {
	srv := &http.Server{Handler: l.Handler(), TLSConfig: l.TLSConfig(), ReadHeaderTimeout: l.cfg.HeaderTimeout,
		ReadTimeout: l.cfg.ReadTimeout, WriteTimeout: l.cfg.WriteTimeout, IdleTimeout: l.cfg.IdleTimeout, MaxHeaderBytes: l.cfg.MaxHeaderBytes}
	done := make(chan struct{})
	go func() {
		defer close(done)
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), l.cfg.HeaderTimeout)
		defer cancel()
		if err := srv.Shutdown(sctx); err != nil {
			_ = srv.Close() // the grace period ended: stop hard; the caller learns of it from Serve's return only if serving failed
		}
	}()
	err := srv.ServeTLS(ln, "", "")
	if errors.Is(err, http.ErrServerClosed) {
		<-done
		return nil
	}
	return err
}

// callerOf maps the verified client certificate of a request to the admin Caller (INV-12). A request that did not come over TLS, carries no certificate, was not verified by the
// handshake, or whose certificate does not verify again here against the operator CA, now, for client authentication, has no identity.
func (l *Listener) callerOf(r *http.Request) (controlplane.Caller, bool) {
	if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 || len(r.TLS.VerifiedChains) == 0 { // the handshake must have verified a chain, and it is verified again here
		return controlplane.Caller{}, false
	}
	leaf := r.TLS.PeerCertificates[0]
	inter := x509.NewCertPool()
	for _, c := range r.TLS.PeerCertificates[1:] {
		inter.AddCert(c)
	}
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: l.roots, Intermediates: inter, CurrentTime: l.cfg.Clock.Now(), KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}); err != nil {
		return controlplane.Caller{}, false
	}
	if leaf.NotAfter.Sub(leaf.NotBefore) > l.cfg.MaxCertValidity { // there is no revocation: a lost certificate must expire soon (A783)
		return controlplane.Caller{}, false
	}
	if !principalRe.MatchString(leaf.Subject.CommonName) {
		return controlplane.Caller{}, false
	}
	return controlplane.Caller{Role: controlplane.RoleAdmin, PrincipalID: leaf.Subject.CommonName}, true
}

// switchRequest reads one request on the tenant's switch: a verified certificate, a tenant, no body, what more this action asks for (which answers its own refusal), and a correlation ID. The answers are fixed
// text and name no tenant, person or cause (AGENT-13).
func (l *Listener) switchRequest(w http.ResponseWriter, r *http.Request, also func(http.ResponseWriter, *http.Request) bool) (tenantID, corr string, caller controlplane.Caller, ok bool) {
	caller, known := l.callerOf(r)
	if !known {
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
		return "", "", caller, false
	}
	tenantID = r.PathValue("tenant")
	if !tenantRe.MatchString(tenantID) || hasBody(r) {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return "", "", caller, false
	}
	if also != nil && !also(w, r) {
		return "", "", caller, false
	}
	corr, err := l.cfg.CorrelationIDs()
	if err != nil || corr == "" {
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
		return "", "", caller, false
	}
	return tenantID, corr, caller, true
}

// setSwitch turns the tenant's switch on for the operator of the certificate.
func (l *Listener) setSwitch(w http.ResponseWriter, r *http.Request) {
	tenantID, corr, caller, ok := l.switchRequest(w, r, nil)
	if !ok {
		return
	}
	switch err := l.cfg.Switch.Set(r.Context(), tenantID, corr, caller); {
	case err == nil:
		reply(w, http.StatusOK, `{"kill_switch":true}`)
	case errors.Is(err, controlplane.ErrForbidden):
		reply(w, http.StatusForbidden, `{"error":"forbidden"}`)
	case errors.Is(err, controlplane.ErrCaller):
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
	default:
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
	}
}

var (
	freezeEventRe = regexp.MustCompile(`\Arecev_[0-9A-Za-z]{2,32}\z`)
	decisionIDRe  = regexp.MustCompile(`\Adec_[0-9A-Za-z]{2,32}\z`)
)

// maxFreezeBody bounds the body of the freeze route: one object with one short ID.
const maxFreezeBody = 256

// resolveFreeze clears a compensation freeze (A799, A802). Identity is the verified certificate's name (INV-12): the body names the decision and nothing else, and a body that names anyone or
// anything more is refused. The resolver checks that the decision names the freeze row.
func (l *Listener) resolveFreeze(w http.ResponseWriter, r *http.Request) {
	caller, ok := l.callerOf(r)
	if !ok {
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
		return
	}
	tenantID, freezeID := r.PathValue("tenant"), r.PathValue("freeze")
	if !tenantRe.MatchString(tenantID) || !freezeEventRe.MatchString(freezeID) || r.Body == nil {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxFreezeBody))
	dec.DisallowUnknownFields()
	var in struct {
		DecisionID string `json:"decision_id"`
	}
	if err := dec.Decode(&in); err != nil || dec.More() || !decisionIDRe.MatchString(in.DecisionID) {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	}
	if _, err := dec.Token(); err != io.EOF {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	}
	corr, err := l.cfg.CorrelationIDs()
	if err != nil || corr == "" {
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
		return
	}
	switch err := l.cfg.Freezes.Resolve(r.Context(), tenantID, corr, freezeID, in.DecisionID, caller); {
	case err == nil:
		reply(w, http.StatusOK, `{"freeze":"resolved"}`)
	case errors.Is(err, ErrFreezeNotFound):
		reply(w, http.StatusNotFound, `{"error":"not_found"}`)
	case errors.Is(err, ErrFreezeRefused):
		reply(w, http.StatusConflict, `{"error":"refused"}`)
	default:
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
	}
}

// maxQualificationBody bounds the body of the qualification route: one record, with at most two attestations, is far below it.
const maxQualificationBody = 8192

// provisionQualification signs and stores a connector qualification record (EXE-15; REQ-OPS-006; INV-12, INV-34; A1024, A1046). Identity is the verified certificate's name (INV-12). The body is
// the record WITHOUT its signature, decoded by the contract's own decoder: a body that carries `sig`, a member the contract lacks, a missing or null member or an unknown enum value is refused
// and nothing is called. Whether the record is signed at all is the provisioner's decision, after the evidence check; this handler adds no tier and reads none for meaning.
func (l *Listener) provisionQualification(w http.ResponseWriter, r *http.Request) {
	caller, ok := l.callerOf(r)
	if !ok {
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
		return
	}
	tenantID := r.PathValue("tenant")
	if !tenantRe.MatchString(tenantID) || r.Body == nil {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxQualificationBody))
	rec, derr := unsignedRecord(raw)
	if err != nil || derr != nil {
		reply(w, http.StatusBadRequest, `{"error":"bad_request"}`)
		return
	}
	switch err := l.cfg.Qualifications.Provision(r.Context(), tenantID, rec, caller); {
	case err == nil:
		reply(w, http.StatusOK, `{"qualification":"provisioned"}`)
	case errors.Is(err, ErrQualificationNoTenant):
		reply(w, http.StatusNotFound, `{"error":"not_found"}`)
	case errors.Is(err, ErrQualificationRefused):
		reply(w, http.StatusUnprocessableEntity, `{"error":"refused"}`)
	case errors.Is(err, ErrQualificationExists):
		reply(w, http.StatusConflict, `{"error":"exists"}`)
	case errors.Is(err, controlplane.ErrForbidden):
		reply(w, http.StatusForbidden, `{"error":"forbidden"}`)
	case errors.Is(err, controlplane.ErrCaller):
		reply(w, http.StatusUnauthorized, `{"error":"not_authenticated"}`)
	default:
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
	}
}

// unsignedRecord decodes exactly one JSON object that is a connector qualification record without a signature. The contract's decoder requires `sig`, so a placeholder is added only to let that
// decoder check everything else (the closed member set, the required and non-null members, the enums); a body that names `sig` itself is refused first, and the placeholder is removed again: the
// returned record has no signature.
func unsignedRecord(raw []byte) (contracts.ConnectorQualificationRecordV1, error) {
	var rec contracts.ConnectorQualificationRecordV1
	dec := json.NewDecoder(bytes.NewReader(raw))
	var members map[string]json.RawMessage
	if err := dec.Decode(&members); err != nil || members == nil {
		return rec, errors.New("not one JSON object")
	}
	if _, err := dec.Token(); err != io.EOF {
		return rec, errors.New("more than one JSON value")
	}
	if _, supplied := members["sig"]; supplied {
		return rec, errors.New("the operator supplies no signature")
	}
	members["sig"] = json.RawMessage(`{"key_id":"placeholder","value":"placeholder"}`)
	full, err := json.Marshal(members)
	if err != nil {
		return rec, err
	}
	if err := json.Unmarshal(full, &rec); err != nil {
		return contracts.ConnectorQualificationRecordV1{}, errors.New("not a qualification record")
	}
	rec.Sig = contracts.CommonV1Sig{}
	return rec, nil
}

// hasBody is true when the request carries any body: neither route takes one, so a body that names a person or a role is refused, never read for meaning.
func hasBody(r *http.Request) bool {
	if r.ContentLength > 0 {
		return true
	}
	if r.Body == nil || r.Body == http.NoBody || r.ContentLength == 0 {
		return false
	}
	var one [1]byte
	n, _ := r.Body.Read(one[:])
	return n > 0
}

// replyJSON answers 200 with the JSON of v.
func replyJSON(w http.ResponseWriter, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		reply(w, http.StatusInternalServerError, `{"error":"internal"}`)
		return
	}
	reply(w, http.StatusOK, string(b))
}

func reply(w http.ResponseWriter, code int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write([]byte(body))
}
