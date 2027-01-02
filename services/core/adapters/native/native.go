// Package native is the Action Connector client for a target that serves action-connector.v1 itself, over HTTP (A1117; REQ-CAP-007, REQ-ENV-009). What differs between two uses of it is data,
// the Binding: which resource kind lives on which target, which command and parameters a pack command becomes there, and which facts make the fields of each evidence entity. The package holds
// no pack name. SYNTHETIC targets only: an answer that is not labelled synthetic is not read (AGENT-25).
//
// It only translates: no retry, no policy. Silence from a target is never an effect and never an absence (INV-37), and a read never uses the write credential (INV-38).
//
// May import: the standard library and internal/contracts.
package native

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"crypto/tls"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// Target is one system: where it is, the files that hold its two credentials, and the client to reach it with. With no WriteTokenFile nothing can be written there.
type Target struct {
	BaseURL        string
	ReadTokenFile  string
	WriteTokenFile string
	HTTP           *http.Client
}

// Binding is the data of one connector.
type Binding struct {
	Kinds    map[string]string  `json:"kinds"`    // resource kind to target name
	Commands map[string]Command `json:"commands"` // by the pack's command ID
	Entities map[string]Entity  `json:"entities"` // by evidence entity
}

// Command is what one pack command becomes on its target. Subject names the pack parameter that must hold the subject's own ID or reference; Rename gives the target's name of each other parameter;
// Drop lists parameters the target takes another way; Lookup fills one target parameter from a fact of the subject. A parameter named by none of them refuses the apply.
type Command struct {
	Kind    string `json:"kind"`
	Target  string `json:"target_command"`
	Subject string `json:"subject_param"`
	// GrantSubject says the pack's command has no subject parameter: the subject is the grant's own (the request's subject_ref) and nothing else names it. Exactly one of Subject and GrantSubject is set.
	GrantSubject bool              `json:"subject_from_grant"`
	Rename       map[string]string `json:"rename"`
	Lower        []string          `json:"lower"` // parameters whose value the target takes in lower case (a channel kind, for one); no other value is changed
	Drop         []string          `json:"drop"`
	Lookup       *Lookup           `json:"lookup"`
}

// Lookup sets the target parameter To to the subject's fact FactPrefix plus the value of the pack parameter From. A subject with no such fact is refused: the value is never taken from the caller.
type Lookup struct {
	From       string `json:"from"`
	FactPrefix string `json:"fact_prefix"`
	To         string `json:"to"`
}

// Entity is how one evidence entity is read from a subject of Kind. With When, the entity exists only while that fact has that value. Corrections adds one row per correction of one command.
type Entity struct {
	Kind        string           `json:"kind"`
	IDField     string           `json:"id_field"`
	When        *When            `json:"when"`
	Fields      map[string]Field `json:"fields"`
	Corrections *Corrections     `json:"corrections"`
	// Effects is the row a find_effect answer makes of this entity, by the pack command that made the effect (GW1, A1326 gap 8): the verdict of a governed write is read from the target's own
	// answer by idempotency key, never from a state read.
	Effects []EffectRow `json:"effects"`
}

// EffectRow is the row of an entity that an effect of one pack command makes. ID says which value is the row's id: the effect's own reference ("effect") or the subject's ("subject"). Link, when
// set, names the field that holds the subject; Fields are constants.
type EffectRow struct {
	Command string            `json:"command"`
	ID      string            `json:"id"`
	Link    string            `json:"link_field"`
	Fields  map[string]string `json:"fields"`
}

// When is a fact and the value it must have.
type When struct {
	Fact   string `json:"fact"`
	Equals any    `json:"equals"`
}

// Field is a constant, a fact read through Values, or a fact given as its own text (Text, A1377). A fact that is absent or not listed leaves the field unset, and a Text field is unset unless the
// fact is non-empty text (INV-19). Text is exclusive with Const and Values.
type Field struct {
	Const  string            `json:"const"`
	Fact   string            `json:"fact"`
	Values map[string]string `json:"values"`
	Text   bool              `json:"text"`
}

// Corrections is the rows made from the subject's corrections: the target command that makes one, the field that links it to the subject, and its constant fields.
type Corrections struct {
	Command string            `json:"target_command"`
	Link    string            `json:"link_field"`
	Fields  map[string]string `json:"fields"`
}

// ParseBinding reads a binding, refusing a member it does not know.
func ParseBinding(raw []byte) (Binding, error) {
	var b Binding
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&b); err != nil {
		return Binding{}, fmt.Errorf("native: binding: %w", err)
	}
	return b, nil
}

// Reading is what a read of one entity about one subject came to: its rows (none is a real answer), the target's own time, and the hash of the bytes received.
type Reading struct {
	Rows      []map[string]any
	AsOf      string
	RawHash   string
	Synthetic bool
}

type target struct {
	base, read, write string
	http              *http.Client
	writeHTTP         *http.Client // the writes' client: a transport that keeps no connection, so there is none to resend a write on (A2282)
	singleUse         bool         // writeHTTP's transport is one the connector made single-use; a caller's other RoundTripper is used as it is
}

// Connector serves one tenant.
type Connector struct {
	tenant  contracts.CommonV1TenantId
	binding Binding
	targets map[string]target
}

const (
	maxBody                                 = 1 << 20
	schema  contracts.CommonV1SchemaVersion = "1.0"
)

var errConfig = errors.New("native: the connector is not completely configured")

// errNotSendableOnce is an empty-body write through a transport the connector cannot make single-use: refused before it is sent (A2282).
var errNotSendableOnce = errors.New("native: an empty-body write cannot be sent once through this transport, so it was not sent")

// noReuse is a copy of hc whose transport opens a connection for each request and keeps none, and whether it is one: Go's transport resends a replayable request on a lost
// reused connection, and with no connection to reuse there is nothing to resend on (A2081, A2282; design v4.3 §11.3). A caller's RoundTripper that is not an
// *http.Transport is the caller's and is used as it is.
func noReuse(hc *http.Client) (*http.Client, bool) {
	w := *hc
	switch t := hc.Transport.(type) {
	case nil:
		base := http.DefaultTransport.(*http.Transport).Clone()
		base.DisableKeepAlives = true
		onlyHTTP1(base)
		w.Transport = base
	case *http.Transport:
		c := t.Clone()
		c.DisableKeepAlives = true
		onlyHTTP1(c)
		w.Transport = c
	default:
		return &w, false
	}
	return &w, true
}

// onlyHTTP1 makes the write transport speak HTTP/1.1 and nothing else. Go's HTTP/2 transport sends a request with no body again, on its own, when the target answers
// RST_STREAM REFUSED_STREAM, whatever DisableKeepAlives says (A2320, SR2 on noema#1855), so over HTTP/2 "one send is one request" cannot be held below the adapter.
func onlyHTTP1(t *http.Transport) {
	t.ForceAttemptHTTP2 = false
	t.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{} // a non-nil empty map turns the transport's HTTP/2 off
	if t.TLSClientConfig != nil {
		cfg := t.TLSClientConfig.Clone()
		cfg.NextProtos = slices.DeleteFunc(slices.Clone(cfg.NextProtos), func(p string) bool { return p == "h2" })
		t.TLSClientConfig = cfg
	}
}

// New refuses a missing tenant, a kind with no target, a command or entity of an unbound kind, a target with no read credential, and a write credential that is the read credential.
func New(tenant contracts.CommonV1TenantId, binding Binding, targets map[string]Target) (*Connector, error) {
	if tenant == "" || len(binding.Kinds) == 0 {
		return nil, errConfig
	}
	c := &Connector{tenant: tenant, binding: binding, targets: map[string]target{}}
	for _, name := range binding.Kinds {
		in, ok := targets[name]
		u, err := url.Parse(in.BaseURL)
		if !ok || err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || in.HTTP == nil {
			return nil, errConfig
		}
		out := target{base: strings.TrimRight(in.BaseURL, "/")}
		if out.read, err = secret(in.ReadTokenFile); err != nil {
			return nil, err
		}
		if in.WriteTokenFile != "" {
			if out.write, err = secret(in.WriteTokenFile); err != nil {
				return nil, err
			}
			if out.write == out.read {
				return nil, errConfig
			}
		}
		client := *in.HTTP
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse } // a credential never follows a redirect
		out.http = &client
		out.writeHTTP, out.singleUse = noReuse(&client)
		c.targets[name] = out
	}
	for _, cmd := range binding.Commands {
		if binding.Kinds[cmd.Kind] == "" || cmd.Target == "" || (cmd.Subject == "") == !cmd.GrantSubject {
			return nil, errConfig
		}
	}
	for _, e := range binding.Entities {
		if binding.Kinds[e.Kind] == "" || e.IDField == "" {
			return nil, errConfig
		}
		for _, f := range e.Fields {
			if f.Text && (f.Fact == "" || f.Const != "" || len(f.Values) > 0) {
				return nil, errConfig
			}
		}
	}
	return c, nil
}

func secret(path string) (string, error) {
	raw, err := os.ReadFile(path) // #nosec G304 -- the path is a file the operator names in the service's own configuration, never taken from a request
	if err != nil {
		return "", errors.New("native: a credential file cannot be read") // the path is not printed
	}
	s := strings.TrimSpace(string(raw))
	if s == "" {
		return "", errConfig
	}
	return s, nil
}

// of is the target that holds a subject, with the subject's kind and ID.
func (c *Connector) of(ref string) (t target, kind, id string, ok bool) {
	kind, id, found := strings.Cut(ref, ":")
	name, bound := c.binding.Kinds[kind]
	if !found || !bound || id == "" {
		return target{}, "", "", false
	}
	return c.targets[name], kind, id, true
}

type answer struct {
	status     int
	body       []byte
	synthetic  bool
	retryAfter time.Duration
}

func (c *Connector) call(ctx context.Context, t target, method, path, token string, body []byte) (answer, error) {
	req, err := http.NewRequestWithContext(ctx, method, t.base+path, bytes.NewReader(body))
	if err != nil {
		return answer{}, errors.New("native: the request cannot be built")
	}
	// One apply is one request on the wire (A2081, AGENT-08; design v4.3 §11.3). Go's transport resends a replayable request by itself when a reused
	// connection is lost: one with a GetBody that is idempotent by method or carries an Idempotency-Key or X-Idempotency-Key header (which a caller's
	// transport may add), and over HTTP/2 after GOAWAY or REFUSED_STREAM whatever its headers. So no request is left replayable; a write whose answer is
	// lost is an unknown outcome, found afterwards by its key. A read without a body stays replayable by method, which resends no effect.
	req.GetBody = nil
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := t.http
	if method != http.MethodGet {
		// A request with an empty body is replayable whatever its GetBody (A2282), so every write goes through a transport that keeps no connection. Through a caller's
		// RoundTripper the connector cannot make single-use, an empty-body write is refused before it is sent: not sent is never an effect.
		if !t.singleUse && len(body) == 0 {
			return answer{}, errNotSendableOnce
		}
		client = t.writeHTTP
	}
	res, err := client.Do(req)
	if err != nil {
		return answer{}, err
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if err != nil || len(raw) > maxBody {
		return answer{status: res.StatusCode}, errors.New("native: the answer cannot be read")
	}
	a := answer{status: res.StatusCode, body: raw, retryAfter: retryAfter(res.Header)}
	for name, v := range res.Header {
		if strings.HasSuffix(name, "-Synthetic") && len(v) == 1 && v[0] == "true" {
			a.synthetic = true
		}
	}
	return a, nil
}

// retryAfter is the wait the target asked for, in whole seconds under an hour; anything else is no wait. It is recorded with the failure and never acted on.
func retryAfter(h http.Header) time.Duration {
	n, err := strconv.Atoi(strings.TrimSpace(h.Get("Retry-After")))
	if err != nil || n < 0 || n >= 3600 {
		return 0
	}
	return time.Duration(n) * time.Second
}

// hashOf is the hash of the bytes the target sent, as every Reading and every failed read carries it (INV-19).
func hashOf(body []byte) string {
	sum := sha256.Sum256(body)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// ErrSubjectNotHeld is a read of another tenant's subject, or of one the connector does not hold.
var ErrSubjectNotHeld = errors.New("native: another tenant or a subject the connector does not hold")

// ErrNotSynthetic is an answer the target did not label synthetic (AGENT-25).
var ErrNotSynthetic = errors.New("native: the answer is not labelled synthetic")

// ErrNoAnswer is a read the target did not answer: no bytes arrived.
var ErrNoAnswer = errors.New("native: the target did not answer")

// ReadStatusError is a read the target answered with a status other than 200: the wait it asked for, if any, and the hash of the bytes it sent.
type ReadStatusError struct {
	Status     int
	RetryAfter time.Duration
	RawHash    string
}

func (e ReadStatusError) Error() string { return fmt.Sprintf("native: the read answered %d", e.Status) }

// UnreadableError is a 200 whose body is not an answer to the read: the reason and the hash of the bytes that arrived.
type UnreadableError struct {
	Cause   error
	RawHash string
}

func (e UnreadableError) Error() string {
	return "native: the answer cannot be used: " + e.Cause.Error()
}

// Unwrap gives the reason, so errors.Is finds ErrNotSynthetic.
func (e UnreadableError) Unwrap() error { return e.Cause }

// state reads a subject with the read credential. The state names the target's commands.
func (c *Connector) state(ctx context.Context, t target, ref string) (contracts.ActionConnectorV1ReadStateResponse, answer, error) {
	var s contracts.ActionConnectorV1ReadStateResponse
	a, err := c.call(ctx, t, http.MethodGet, "/v1/records/"+url.PathEscape(ref)+"?tenant_id="+url.QueryEscape(string(c.tenant)), t.read, nil)
	switch {
	case err != nil:
		return s, a, fmt.Errorf("%w: %w", ErrNoAnswer, err)
	case a.status != http.StatusOK:
		return s, a, ReadStatusError{Status: a.status, RetryAfter: a.retryAfter, RawHash: hashOf(a.body)}
	case !a.synthetic:
		return s, a, UnreadableError{Cause: ErrNotSynthetic, RawHash: hashOf(a.body)}
	}
	if err := json.Unmarshal(a.body, &s); err != nil {
		return s, a, UnreadableError{Cause: fmt.Errorf("the read does not match the contract: %w", err), RawHash: hashOf(a.body)}
	}
	return s, a, nil
}

// packCommand is the pack's name of a target command on a kind of subject, or the target's own name where the binding has none.
func (c *Connector) packCommand(kind, targetCommand string) string {
	for id, cmd := range c.binding.Commands {
		if cmd.Kind == kind && cmd.Target == targetCommand {
			return id
		}
	}
	return targetCommand
}

// ReadState reads one subject, with its corrections named as the pack names them.
func (c *Connector) ReadState(ctx context.Context, req contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error) {
	t, kind, _, ok := c.of(string(req.SubjectRef))
	if req.TenantId != c.tenant || !ok {
		return contracts.ActionConnectorV1ReadStateResponse{}, ErrSubjectNotHeld
	}
	s, _, err := c.state(ctx, t, string(req.SubjectRef))
	if err != nil {
		return contracts.ActionConnectorV1ReadStateResponse{}, err
	}
	for i := range s.Corrections {
		s.Corrections[i].Command = c.packCommand(kind, s.Corrections[i].Command)
	}
	return s, nil
}

// Read gives the rows of one evidence entity about one subject.
func (c *Connector) Read(ctx context.Context, tenant contracts.CommonV1TenantId, entity, ref string) (Reading, error) {
	spec, known := c.binding.Entities[entity]
	t, kind, _, ok := c.of(ref)
	if tenant != c.tenant || !known || !ok || kind != spec.Kind {
		return Reading{}, errors.New("native: another tenant, or no such entity of that subject")
	}
	s, a, err := c.state(ctx, t, ref)
	if err != nil {
		return Reading{}, err
	}
	facts := map[string]any{}
	for name, raw := range s.State {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			return Reading{}, UnreadableError{Cause: errors.New("a fact does not parse"), RawHash: hashOf(a.body)}
		}
		facts[name] = v
	}
	out := Reading{Rows: []map[string]any{}, AsOf: string(s.AsOf), RawHash: hashOf(a.body), Synthetic: true}
	if spec.When == nil || facts[spec.When.Fact] == spec.When.Equals {
		row := map[string]any{spec.IDField: ref}
		for name, f := range spec.Fields {
			if f.Const != "" {
				row[name] = f.Const
				continue
			}
			if f.Text {
				if said, ok := facts[f.Fact].(string); ok && said != "" {
					row[name] = said
				}
				continue
			}
			if said, ok := facts[f.Fact].(string); ok {
				if v, listed := f.Values[said]; listed {
					row[name] = v
				}
			}
		}
		out.Rows = append(out.Rows, row)
	}
	if cs := spec.Corrections; cs != nil {
		for _, done := range s.Corrections {
			if done.Command != cs.Command {
				continue
			}
			row := map[string]any{spec.IDField: string(done.IdempotencyKey), cs.Link: ref}
			for name, v := range cs.Fields {
				row[name] = v
			}
			out.Rows = append(out.Rows, row)
		}
	}
	return out, nil
}

var (
	principalIDRe = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)
	holdRefRe     = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
)

// Owned gives the references of the subjects of one kind that a principal holds, each as `<kind>:<id>`, from the target's own principal route with the read credential. An unknown principal holds
// none; a read that fails, an answer that is not the route's shape or a member that is not a plain reference is an error, never an empty list (INV-19). The principal is the session's, given by the
// caller; nothing here takes it from anywhere else (INV-12).
func (c *Connector) Owned(ctx context.Context, tenant contracts.CommonV1TenantId, kind, principal string) ([]string, error) {
	name, bound := c.binding.Kinds[kind]
	if tenant != c.tenant || !bound || !principalIDRe.MatchString(principal) {
		return nil, errors.New("native: another tenant, a kind the binding does not hold, or a principal that is not an ID")
	}
	t := c.targets[name]
	a, err := c.call(ctx, t, http.MethodGet, "/v1/principals/"+url.PathEscape(principal)+"?tenant_id="+url.QueryEscape(string(c.tenant)), t.read, nil)
	switch {
	case err != nil:
		return nil, fmt.Errorf("native: the target did not answer: %w", err)
	case a.status == http.StatusNotFound:
		return []string{}, nil
	case a.status != http.StatusOK:
		return nil, fmt.Errorf("native: the principal read answered %d", a.status)
	case !a.synthetic:
		return nil, errors.New("native: the answer is not labelled synthetic")
	}
	var body struct {
		Principal struct {
			Refs []string `json:"account_refs"`
		} `json:"principal"`
	}
	if err := json.Unmarshal(a.body, &body); err != nil || body.Principal.Refs == nil {
		return nil, errors.New("native: the principal read does not match its shape")
	}
	out := make([]string, 0, len(body.Principal.Refs))
	for _, ref := range body.Principal.Refs {
		if !holdRefRe.MatchString(ref) || strings.Contains(ref, "..") {
			return nil, errors.New("native: a held reference is not a plain reference")
		}
		out = append(out, kind+":"+ref)
	}
	return out, nil
}

func encode(v any) []byte {
	raw, err := json.Marshal(v)
	if err != nil {
		panic("native: a response type does not marshal: " + err.Error()) // the types are generated structs of strings
	}
	return raw
}

func refused(code string) contracts.ActionConnectorV1ApplyResponse {
	return encode(contracts.ActionConnectorV1ApplyResponseOption4{SchemaVersion: schema, Operation: "apply", Kind: "response", Result: "REFUSED", Code: code})
}

func unknown(class contracts.ActionConnectorV1ApplyResponseOption5TransportClass) contracts.ActionConnectorV1ApplyResponse {
	return encode(contracts.ActionConnectorV1ApplyResponseOption5{SchemaVersion: schema, Operation: "apply", Kind: "response", Result: "TRANSPORT_UNKNOWN", TransportClass: class})
}

// renamed rewrites the command of the effect an answer carries, under whichever member holds it.
func (c *Connector) renamed(kind string, body []byte) ([]byte, error) {
	var m map[string]any
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	for _, member := range []string{"effect", "existing"} {
		if e, ok := m[member].(map[string]any); ok {
			if cmd, ok := e["command"].(string); ok {
				e["command"] = c.packCommand(kind, cmd)
			}
		}
	}
	return json.Marshal(m)
}

// Apply sends one governed write. A command, subject or parameter the binding does not hold is refused and nothing is sent.
func (c *Connector) Apply(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	if !strings.HasPrefix(string(req.SchemaVersion), "1.") { // this connector speaks action-connector.v1 only; a new major is another contract
		return refused("UNSUPPORTED_CONTRACT_VERSION")
	}
	if req.TenantId != c.tenant {
		return refused("TENANT_MISMATCH")
	}
	cmd, ok := c.binding.Commands[req.Command]
	if !ok {
		return refused("UNKNOWN_COMMAND")
	}
	t, kind, id, ok := c.of(string(req.SubjectRef))
	if !ok || kind != cmd.Kind {
		return refused("SUBJECT_MISMATCH")
	}
	if t.write == "" {
		return refused("READ_ONLY")
	}
	given := map[string]json.RawMessage{}
	for name, v := range req.Params {
		given[name] = json.RawMessage(v)
	}
	if !cmd.GrantSubject {
		var subject string
		if json.Unmarshal(given[cmd.Subject], &subject) != nil || (subject != id && subject != string(req.SubjectRef)) { // the parameter holds the subject's ID or its reference
			return refused("SUBJECT_MISMATCH") // never apply to a subject the grant does not name (A886)
		}
	}
	params := map[string]any{"subject": id}
	for name, v := range given {
		switch {
		case name == cmd.Subject || slices.Contains(cmd.Drop, name):
		case cmd.Rename[name] != "":
			params[cmd.Rename[name]] = lowered(cmd, name, v)
		default:
			return refused("PARAMETER_INVALID")
		}
	}
	if l := cmd.Lookup; l != nil {
		var key string
		if json.Unmarshal(given[l.From], &key) != nil || key == "" {
			return refused("PARAMETER_INVALID")
		}
		s, _, err := c.state(ctx, t, string(req.SubjectRef))
		if err != nil {
			return refused("SUBJECT_NOT_READABLE") // nothing was sent
		}
		var value string
		if json.Unmarshal(s.State[l.FactPrefix+key], &value) != nil || value == "" {
			return refused("VALUE_UNVERIFIED")
		}
		params[l.To] = value
	}
	body, err := json.Marshal(map[string]any{"schema_version": schema, "operation": "apply", "kind": "request", "tenant_id": c.tenant, "subject_ref": req.SubjectRef, "command": cmd.Target,
		"idempotency_key": req.IdempotencyKey, "expected_version": req.ExpectedVersion, "slot_key": req.SlotKey, "params": params})
	if err != nil {
		return refused("PARAMETER_INVALID")
	}
	a, err := c.call(ctx, t, http.MethodPost, "/v1/apply", t.write, body)
	var timeout interface{ Timeout() bool }
	switch {
	case errors.As(err, &timeout) && timeout.Timeout():
		return unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassTIMEOUT)
	case err != nil:
		return unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassCONNECTIONRESET)
	case a.status == http.StatusBadRequest || a.status == http.StatusUnauthorized || a.status == http.StatusForbidden:
		return refused("TARGET_REJECTED") // refused before the target's store
	case a.status != http.StatusOK:
		return unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassSERVERERROR)
	}
	out, err := c.renamed(kind, a.body)
	var checked contracts.ActionConnectorV1ApplyResponse
	if err != nil || !a.synthetic || !ofContractV1(out) || json.Unmarshal(out, &checked) != nil {
		return unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE)
	}
	return checked
}

// ofContractV1 reports whether an answer says it is a message of action-connector.v1: an answer of another major version is not read, whatever else it holds.
func ofContractV1(raw []byte) bool {
	var head struct {
		SchemaVersion string `json:"schema_version"`
	}
	return json.Unmarshal(raw, &head) == nil && strings.HasPrefix(head.SchemaVersion, "1.")
}

// FindEffect passes on the target's answer. Anything else, silence included, is NOT_YET_KNOWN (INV-37).
func (c *Connector) FindEffect(ctx context.Context, req contracts.ActionConnectorV1FindEffectRequest) contracts.ActionConnectorV1FindEffectResponse {
	notYet := contracts.ActionConnectorV1FindEffectResponse(encode(contracts.ActionConnectorV1FindEffectResponseOption3{SchemaVersion: schema, Operation: "find_effect", Kind: "response", Result: "NOT_YET_KNOWN"}))
	t, kind, _, ok := c.of(string(req.SubjectRef))
	if req.TenantId != c.tenant || !ok {
		return notYet
	}
	q := url.Values{"tenant_id": {string(c.tenant)}, "subject_ref": {string(req.SubjectRef)}}
	a, err := c.call(ctx, t, http.MethodGet, "/v1/effects/"+url.PathEscape(string(req.IdempotencyKey))+"?"+q.Encode(), t.read, nil)
	if err != nil || a.status != http.StatusOK || !a.synthetic {
		return notYet
	}
	out, err := c.renamed(kind, a.body)
	var checked contracts.ActionConnectorV1FindEffectResponse
	if err != nil || !ofContractV1(out) || json.Unmarshal(out, &checked) != nil {
		return notYet
	}
	return checked
}

// Describe is what the targets declare about the bound commands, under the pack's names. Where two targets differ the weaker statement is kept: the longer horizon, any consistency that is
// not read-your-writes, and every writer and finality statement of both.
func (c *Connector) Describe(ctx context.Context) (contracts.ActionConnectorV1DescribeResponse, error) {
	out := contracts.ActionConnectorV1DescribeResponse{SchemaVersion: schema, Operation: "describe", Kind: "response"}
	asked := map[string]contracts.ActionConnectorV1DescribeResponse{}
	for _, id := range slices.Sorted(maps.Keys(c.binding.Commands)) {
		cmd := c.binding.Commands[id]
		name := c.binding.Kinds[cmd.Kind]
		d, done := asked[name]
		if !done {
			t := c.targets[name]
			a, err := c.call(ctx, t, http.MethodGet, "/v1/describe", t.read, nil)
			if err != nil || a.status != http.StatusOK || !a.synthetic || json.Unmarshal(a.body, &d) != nil {
				return out, errors.New("native: a target did not describe itself")
			}
			asked[name] = d
			out.InFlightHorizonSeconds = max(out.InFlightHorizonSeconds, d.InFlightHorizonSeconds)
			if len(asked) == 1 || d.StatusRead.Consistency != "READ_YOUR_WRITES" {
				out.StatusRead = d.StatusRead
			}
			out.OtherWriters = append(out.OtherWriters, d.OtherWriters...)
			out.Finality = append(out.Finality, d.Finality...)
			out.TimeSemantics = d.TimeSemantics
		}
		i := slices.IndexFunc(d.Commands, func(x contracts.ActionConnectorV1DescribeResponseCommandsItem) bool { return x.Command == cmd.Target })
		if i < 0 {
			return out, errors.New("native: a target does not offer a bound command")
		}
		item := d.Commands[i]
		item.Command = id
		out.Commands = append(out.Commands, item)
	}
	if out.OtherWriters == nil {
		out.OtherWriters = []contracts.ActionConnectorV1DescribeResponseOtherWritersItem{}
	}
	return out, nil
}

// The three answers of find_effect, in the contract's words (INV-37): only an authoritative absence is an absence.
const (
	EffectFound  = "FOUND"
	EffectAbsent = "ABSENT_AUTHORITATIVE"
	EffectNotYet = "NOT_YET_KNOWN"
)

// EffectRows asks the target for the effect under key with the read credential (INV-38) and gives the class of its answer, the name of the id field of the entity, and the rows the entity has
// when the effect was found (none otherwise). FOUND with a command the entity does not name is an error (the answer does not fit the entity), never an empty page; NOT_YET_KNOWN is an answer,
// never an absence. It returns plain values only, so that a reader in another package can take it through its own interface without importing this one.
func (c *Connector) EffectRows(ctx context.Context, tenant contracts.CommonV1TenantId, entity, ref, key string) (class, idField string, rows []map[string]any, err error) {
	spec, known := c.binding.Entities[entity]
	_, kind, _, ok := c.of(ref)
	if tenant != c.tenant || !known || !ok || kind != spec.Kind {
		return "", "", nil, errors.New("native: another tenant, or no such entity of that subject")
	}
	raw := c.FindEffect(ctx, contracts.ActionConnectorV1FindEffectRequest{SchemaVersion: schema, Operation: "find_effect", Kind: "request", TenantId: tenant,
		SubjectRef: contracts.CommonV1ResourceRef(ref), IdempotencyKey: contracts.CommonV1IdempotencyKeyId(key)})
	var found contracts.ActionConnectorV1FindEffectResponseOption1
	var absent contracts.ActionConnectorV1FindEffectResponseOption2
	switch {
	case json.Unmarshal(raw, &found) == nil:
		for _, e := range spec.Effects {
			if e.Command != found.Effect.Command {
				continue
			}
			row := map[string]any{spec.IDField: string(found.Effect.EffectRef)}
			if e.ID == "subject" {
				row[spec.IDField] = ref
			}
			if e.Link != "" {
				row[e.Link] = ref
			}
			for name, v := range e.Fields {
				row[name] = v
			}
			return EffectFound, spec.IDField, []map[string]any{row}, nil
		}
		return "", "", nil, errors.New("native: the effect is of a command the entity does not name")
	case json.Unmarshal(raw, &absent) == nil:
		return EffectAbsent, spec.IDField, []map[string]any{}, nil
	}
	return EffectNotYet, spec.IDField, []map[string]any{}, nil
}

// lowered is the value of a parameter as the target takes it: lower case when the binding lists the parameter, the value as it came otherwise. A value that is not a string is left as it is.
func lowered(cmd Command, name string, v json.RawMessage) json.RawMessage {
	if !slices.Contains(cmd.Lower, name) {
		return v
	}
	var text string
	if json.Unmarshal(v, &text) != nil {
		return v
	}
	out, err := json.Marshal(strings.ToLower(text))
	if err != nil {
		return v
	}
	return out
}
