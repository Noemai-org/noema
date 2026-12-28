// Package targetread reads a target's own record service in the read_state shape of action-connector.v1 and answers the core's read ports (ENV-26;
// REQ-ENV-009, REQ-ENV-012). It only translates: every method is one GET, with no retry and no policy. The services it reads know a tenant and no
// principal, so the principal scope is the Owner's answer, asked before anything is sent (INV-12). A timeout, a 5xx or silence is UNAVAILABLE and an
// answer it cannot read is MALFORMED, never a guess (INV-07).
package targetread

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/Noemai-org/noema/services/core/adapters"
)

// Source is one record service.
type Source struct {
	BaseURL         string
	TokenFile       string
	SyntheticHeader string // the header the service puts on every answer; an answer without it is not read (AGENT-25)
	DataSource      string
}

// Owner says whether a transaction reference is the principal's own (INV-12).
type Owner interface {
	Owns(ctx context.Context, scope adapters.Scope, transactionRef string) (bool, error)
}

// Config configures NewRail.
type Config struct {
	Tenant      string
	SubjectKind string // the deployment's subject kind for a transfer, from data (INV-14)
	RefPrefix   string // the prefix of the core's transaction reference, "<kind>:", from data (INV-14)
	Switch      Source
	Destination Source
	Owner       Owner
	HTTP        *http.Client
}

// Rail answers adapters.Switch and adapters.Destination.
type Rail struct {
	tenant, kind string
	prefix       string // the pack's reference prefix, from data
	switches     service
	destinations service
	owner        Owner
	http         *http.Client
}

var (
	_ adapters.Switch      = (*Rail)(nil)
	_ adapters.Destination = (*Rail)(nil)
)

type service struct {
	Source
	token string // never logged or returned in an error
}

var (
	refRe  = regexp.MustCompile(`\A[A-Za-z0-9_-][A-Za-z0-9_.-]{0,63}\z`)
	kindRe = regexp.MustCompile(`\A[a-z]+\.[a-z_]+\z`)
	preRe  = regexp.MustCompile(`\A[a-z]+\.[a-z_]+:\z`)
)

const maxAnswer = 64 << 10

// NewRail refuses a configuration that could read for anyone, from anywhere or without a label.
func NewRail(cfg Config) (*Rail, error) {
	if cfg.Tenant == "" || !kindRe.MatchString(cfg.SubjectKind) || !preRe.MatchString(cfg.RefPrefix) || cfg.Owner == nil {
		return nil, errors.New("targetread: a tenant, a subject kind, a reference prefix and an ownership check are required")
	}
	r := &Rail{tenant: cfg.Tenant, kind: cfg.SubjectKind, prefix: cfg.RefPrefix, owner: cfg.Owner}
	for _, s := range []struct {
		from Source
		into *service
	}{{cfg.Switch, &r.switches}, {cfg.Destination, &r.destinations}} {
		u, err := url.Parse(s.from.BaseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return nil, errors.New("targetread: a base URL is http(s)://host[:port][/path]")
		}
		if s.from.SyntheticHeader == "" || s.from.DataSource == "" {
			return nil, errors.New("targetread: a source names its synthetic header and its label")
		}
		raw, err := os.ReadFile(s.from.TokenFile)
		token := strings.TrimSpace(string(raw))
		if err != nil || token == "" {
			return nil, errors.New("targetread: a read credential file is missing or empty")
		}
		s.from.BaseURL = strings.TrimRight(s.from.BaseURL, "/")
		*s.into = service{Source: s.from, token: token}
	}
	hc := cfg.HTTP
	if hc == nil {
		hc = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}} // every call carries its own deadline
	}
	c := *hc
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	r.http = &c
	return r, nil
}

type answer struct {
	facts      map[string]json.RawMessage
	asOf       string
	provenance adapters.Provenance
}

func fail(f adapters.ReadFailure, code, hash string) error {
	return &adapters.ReadError{Failure: f, RawCode: code, RawHash: hash}
}

// read checks the scope and the ownership, then sends the one GET.
func (r *Rail) read(ctx context.Context, from service, scope adapters.Scope, ref string) (answer, error) {
	if _, ok := ctx.Deadline(); !ok {
		return answer{}, fail(adapters.ReadInvalid, "ADAPTER:NO_DEADLINE", "")
	}
	if err := scope.Validate(); err != nil {
		return answer{}, err
	}
	if scope.TenantID != r.tenant {
		return answer{}, fail(adapters.ReadUnauthorized, "ADAPTER:TENANT", "")
	}
	id, prefixed := strings.CutPrefix(ref, r.prefix)
	if !prefixed || !refRe.MatchString(id) {
		return answer{}, fail(adapters.ReadInvalid, "ADAPTER:INVALID_INPUT", "")
	}
	owns, err := r.owner.Owns(ctx, scope, ref)
	if err != nil {
		return answer{}, fail(adapters.ReadUnavailable, "ADAPTER:OWNERSHIP_UNREADABLE", "")
	}
	if !owns {
		return answer{}, fail(adapters.ReadNotFound, "ADAPTER:NOT_IN_SCOPE", "")
	}
	target := from.BaseURL + "/v1/records/" + r.kind + ":" + id + "?" + url.Values{"tenant_id": {r.tenant}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return answer{}, fail(adapters.ReadInvalid, "ADAPTER:INVALID_INPUT", "")
	}
	req.Header.Set("Authorization", "Bearer "+from.token)
	req.Header.Set("Accept", "application/json")
	res, err := r.http.Do(req)
	if err != nil {
		return answer{}, fail(adapters.ReadUnavailable, "ADAPTER:TRANSPORT", "")
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err != nil {
		return answer{}, fail(adapters.ReadUnavailable, "ADAPTER:TRANSPORT", "")
	}
	sum := sha256.Sum256(raw)
	hash, code := "sha256:"+hex.EncodeToString(sum[:]), strconv.Itoa(res.StatusCode)
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return answer{}, fail(adapters.ReadNotFound, code, hash)
	case http.StatusBadRequest:
		return answer{}, fail(adapters.ReadInvalid, code, hash)
	case http.StatusUnauthorized, http.StatusForbidden:
		return answer{}, fail(adapters.ReadUnauthorized, code, hash)
	default: // 408, 429, 5xx and anything unforeseen
		return answer{}, fail(adapters.ReadUnavailable, code, hash)
	}
	var got struct {
		Operation string                     `json:"operation"`
		Kind      string                     `json:"kind"`
		State     map[string]json.RawMessage `json:"state"`
		AsOf      string                     `json:"as_of"`
	}
	if len(raw) > maxAnswer || res.Header.Get(from.SyntheticHeader) != "true" || json.Unmarshal(raw, &got) != nil || got.Operation != "read_state" || got.Kind != "response" || got.AsOf == "" {
		return answer{}, fail(adapters.ReadMalformed, code, hash)
	}
	return answer{facts: got.State, asOf: got.AsOf, provenance: adapters.Provenance{RawHash: hash, DataSource: from.DataSource, Synthetic: true}}, nil
}

// fact reads one required scalar; a missing or null one is not a zero value.
func fact[T string | bool](facts map[string]json.RawMessage, name string, into *T) bool {
	var v *T
	if json.Unmarshal(facts[name], &v) != nil || v == nil {
		return false
	}
	*into = *v
	return true
}

var switchStatuses = map[string]adapters.SwitchSemanticStatus{
	"SETTLED": adapters.SwitchAccepted, "FAILED": adapters.SwitchRejected, "TIMED_OUT": adapters.SwitchTimedOut, "PENDING": adapters.SwitchPending,
}

// SwitchStatus implements adapters.Switch. The final flag is the source's own.
func (r *Rail) SwitchStatus(ctx context.Context, scope adapters.Scope, transactionRef string) (adapters.SwitchRead, error) {
	a, err := r.read(ctx, r.switches, scope, transactionRef)
	if err != nil {
		return adapters.SwitchRead{}, err
	}
	rec := adapters.SwitchRecord{TransactionRef: transactionRef, RawPayloadHash: a.provenance.RawHash}
	var status string
	ok := fact(a.facts, "status", &status) && fact(a.facts, "final", &rec.IsTerminal) && fact(a.facts, "switch_ref", &rec.SwitchRef) && fact(a.facts, "raw_code", &rec.RawCode) &&
		fact(a.facts, "raw_code_label", &rec.RawCodeLabel) && fact(a.facts, "destination_ack", &rec.DestinationAck) && fact(a.facts, "received_at", &rec.ReceivedAt)
	rec.SemanticStatus = switchStatuses[status]
	if !ok || rec.Validate() != nil {
		return adapters.SwitchRead{}, fail(adapters.ReadMalformed, "200", a.provenance.RawHash)
	}
	return adapters.SwitchRead{Record: rec, Provenance: a.provenance}, nil
}

// DestinationStatus implements adapters.Destination. The observed time is the source's own as_of.
func (r *Rail) DestinationStatus(ctx context.Context, scope adapters.Scope, transactionRef string) (adapters.DestinationRead, error) {
	a, err := r.read(ctx, r.destinations, scope, transactionRef)
	if err != nil {
		return adapters.DestinationRead{}, err
	}
	var credit, settlement string
	status := adapters.DestinationStatus{TransactionRef: transactionRef, ObservedAt: a.asOf}
	ok := fact(a.facts, "credit_state", &credit) && fact(a.facts, "settlement_state", &settlement) && fact(a.facts, "effective_at", &status.EffectiveAt)
	status.CreditState, status.SettlementState = adapters.CreditState(credit), adapters.SettlementState(settlement)
	if !ok || status.Validate() != nil {
		return adapters.DestinationRead{}, fail(adapters.ReadMalformed, "200", a.provenance.RawHash)
	}
	return adapters.DestinationRead{Status: status, Provenance: a.provenance}, nil
}
