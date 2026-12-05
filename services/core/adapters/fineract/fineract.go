// Package fineract is the Action Connector adapter (action-connector.v1) for a core banking system that serves the Apache Fineract REST API (ENV-22; A861, A874, A878; REQ-CAP-007, REQ-EXE-007).
// It only translates: no command layer, no retry, no policy. The write credential holds four permissions (undo, hold, deposit, client update). Releasing a hold is a prohibited capability (A878,
// BD-08, INV-05): there is no operation, no configuration and no request for it. Reads use the read credential only (INV-38). SYNTHETIC use only.
package fineract

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// Op is one of the four writes the role holds (A874 as corrected by A878). Releasing a hold is not one of them.
type Op string

// The four operations.
const (
	Undo         Op = "undo"
	Hold         Op = "hold"
	Deposit      Op = "deposit"
	ClientUpdate Op = "client_update"
)

// prohibitedWord marks a command that names a release: it is refused whatever the configuration says.
const prohibitedWord = "release"

// Credential is a user name and the file that holds its password, read at each call and never logged (INV-38).
type Credential struct{ User, PasswordFile string }

// Config is what the adapter is given; it has no defaults of its own.
type Config struct {
	BaseURL        string // ends before /v1
	FineractTenant string // the Fineract-Platform-TenantId header
	Tenant         contracts.CommonV1TenantId
	Write, Read    Credential
	Commands       map[string]Op // the pack's capability command IDs; none is written in this package
	SavingsKind    string        // the resource kind of a subject_ref that is a savings account
	ClientKind     string        // the resource kind of a subject_ref that is a client record
	Zone           *time.Location
	// PaymentTypeID is the Fineract payment type a deposit names; the pinned release refuses a deposit without one.
	PaymentTypeID int64
	// DedupWindowSeconds is how long Fineract keeps a command's key in this deployment; 0 states that no window is declared.
	DedupWindowSeconds int64
	HTTP               *http.Client // carries the TLS trust and the time bound
	Clock              clock.Clock
}

// Connector is the adapter. It remembers only which subjects it has been asked about, so that find_effect has somewhere to look.
type Connector struct {
	cfg  Config
	http *http.Client
	mu   sync.Mutex
	seen map[string]bool
}

var commandRe = regexp.MustCompile(`\A[a-z][a-z0-9_.]{1,63}\z`)

// New refuses an incomplete configuration, and any command or operation that would release a hold.
func New(cfg Config) (*Connector, error) {
	if cfg.BaseURL == "" || cfg.FineractTenant == "" || cfg.Tenant == "" || cfg.SavingsKind == "" || cfg.ClientKind == "" || cfg.Zone == nil || cfg.HTTP == nil || cfg.Clock == nil ||
		cfg.Write.User == "" || cfg.Write.PasswordFile == "" || cfg.Read.User == "" || cfg.Read.PasswordFile == "" || cfg.DedupWindowSeconds < 0 || cfg.PaymentTypeID <= 0 {
		return nil, errors.New("fineract: the configuration is incomplete")
	}
	if cfg.Write.User == cfg.Read.User {
		return nil, errors.New("fineract: the read and write credentials must differ (INV-38)")
	}
	if len(cfg.Commands) == 0 {
		return nil, errors.New("fineract: no command is configured")
	}
	commands := map[string]Op{}
	for name, op := range cfg.Commands {
		if !commandRe.MatchString(name) || strings.Contains(name, prohibitedWord) {
			return nil, errors.New("fineract: a command name is not allowed")
		}
		if op != Undo && op != Hold && op != Deposit && op != ClientUpdate {
			return nil, errors.New("fineract: an operation is not one of the four")
		}
		commands[name] = op
	}
	cfg.Commands = commands
	client := *cfg.HTTP
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse } // a credential never follows a redirect
	return &Connector{cfg: cfg, http: &client, seen: map[string]bool{}}, nil
}

var keyRe = regexp.MustCompile(`\Aidk_v1_[0-9a-f]{64}\z`)

// headerKey is the Idempotency-Key Fineract is sent. Its column holds 50 characters and a Noema key has 71, so the key's 32 bytes are written in base64url (43 characters): one to one, nothing cut.
func headerKey(k contracts.CommonV1IdempotencyKeyId) string {
	if !keyRe.MatchString(string(k)) {
		return ""
	}
	raw, err := hex.DecodeString(string(k)[len("idk_v1_"):])
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

func (c *Connector) remember(subject string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seen[subject] = true
}

func (c *Connector) subjects() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, 0, len(c.seen))
	for s := range c.seen {
		out = append(out, s)
	}
	return out
}

// ReadState reads one subject with the read credential.
func (c *Connector) ReadState(ctx context.Context, req contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error) {
	if req.TenantId != c.cfg.Tenant {
		return contracts.ActionConnectorV1ReadStateResponse{}, errors.New("fineract: another tenant")
	}
	s, err := c.read(ctx, string(req.SubjectRef))
	if err != nil {
		return contracts.ActionConnectorV1ReadStateResponse{}, err
	}
	c.remember(string(req.SubjectRef))
	return c.stateResponse(s), nil
}

// FindEffect answers FOUND only from Fineract's own record, and otherwise NOT_YET_KNOWN. It never answers ABSENT_AUTHORITATIVE (INV-37): no in-flight horizon is established for this target.
// Fineract has no lookup by key alone, so only the savings accounts this process has been asked about are searched; an undo or a client update carries no key and is never found.
func (c *Connector) FindEffect(ctx context.Context, req contracts.ActionConnectorV1FindEffectRequest) contracts.ActionConnectorV1FindEffectResponse {
	if req.TenantId == c.cfg.Tenant && keyRe.MatchString(string(req.IdempotencyKey)) {
		for _, subject := range c.subjects() {
			s, err := c.read(ctx, subject)
			if err != nil {
				continue
			}
			if effect, ok := c.effectOf(s, string(req.IdempotencyKey)); ok {
				return encode(contracts.ActionConnectorV1FindEffectResponseOption1{SchemaVersion: schema, Operation: "find_effect", Kind: "response", Result: "FOUND", Effect: effect})
			}
		}
	}
	return encode(contracts.ActionConnectorV1FindEffectResponseOption3{SchemaVersion: schema, Operation: "find_effect", Kind: "response", Result: "NOT_YET_KNOWN"})
}

// Describe states the guarantees. What is not established is stated as missing: no per-original rule, no fenced writer, unknown finality, and the contract's longest in-flight horizon.
func (c *Connector) Describe() contracts.ActionConnectorV1DescribeResponse {
	d := contracts.ActionConnectorV1DescribeResponse{SchemaVersion: schema, Operation: "describe", Kind: "response", InFlightHorizonSeconds: undeclaredHorizonSeconds,
		StatusRead:    contracts.ActionConnectorV1DescribeResponseStatusRead{Consistency: "READ_YOUR_WRITES"},
		OtherWriters:  []contracts.ActionConnectorV1DescribeResponseOtherWritersItem{{Name: "staff", Fenced: false}, {Name: "batch", Fenced: false}},
		Finality:      []contracts.ActionConnectorV1DescribeResponseFinalityItem{{State: "POSTED", Finality: "UNKNOWN"}},
		TimeSemantics: contracts.ActionConnectorV1DescribeResponseTimeSemantics{Zone: c.cfg.Zone.String(), Clock: "SYNTHETIC"}}
	for _, name := range sortedCommands(c.cfg.Commands) {
		// A deposit, a hold, an undo and a client update are each one Fineract command, processed in one database transaction; the qualification kit, not this claim, decides.
		d.Commands = append(d.Commands, contracts.ActionConnectorV1DescribeResponseCommandsItem{Command: name, Atomic: true, DedupScope: "PER_TENANT", DedupWindowSeconds: c.cfg.DedupWindowSeconds, PerOriginalRule: "NONE"})
	}
	return d
}

// undeclaredHorizonSeconds is the contract's maximum: no time after which an effect cannot appear has been established, so none is claimed (REQ-AGT-005).
const undeclaredHorizonSeconds = 31536000

const schema contracts.CommonV1SchemaVersion = "1.0"
