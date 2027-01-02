// Package connect holds the rules of the connect flow of the Principal's page (PGE-02; REQ-PGE-003; design v3.4 sections 8.3A and 8.3C; tests E52, E53, E55, E56, E57).
//
// The browser proves the person; the agent proves itself with its own key; this package binds the two to one approved connection and refuses in every other case. It is pure:
// the enterprise's authority-facts source, the key registry, the invitation store, the vetting of the agent, the ceiling, the tenant switch for Device Sign-In and the one atomic
// commit are ports, every lifetime and count is a Config field with no default (AGENT-16), and the clock is an argument. It never sees a password, issues no person session and
// sends no invitation. Every failure ends as "nothing connected" and every refusal the person sees is one identical answer; the reason goes to the Record only.
package connect

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/Noemai-org/noema/services/core/personpage/connection"
)

var (
	// ErrRefused is the one answer for every refusal the person or the agent can see. It never says which check failed, and never whether a record, a key or an invitation exists.
	ErrRefused = errors.New("connect: refused")
	// ErrConsentVoided means something the consent was bound to changed, or it is too old: nothing is silently trimmed, the person is asked again.
	ErrConsentVoided = errors.New("connect: the consent no longer holds")
	// ErrNotConnected means the final step did not complete (for example the Record append failed): nothing is connected.
	ErrNotConnected = errors.New("connect: nothing was connected")
	// ErrNotConfigured means a count or a lifetime is unset. There is no default.
	ErrNotConfigured = errors.New("connect: a configured value is missing")
	// ErrAlreadyUsed is returned when an invitation that was used is revoked: its state does not change, and the connection it made is not affected.
	ErrAlreadyUsed = errors.New("connect: the invitation was already used")
)

// Reason is a fixed failure label for the Record (connection-event-payload.v1). It never carries agent text, a rule or a limit.
type Reason string

const (
	ReasonNoSingleRecord     Reason = "no_single_record"
	ReasonWrongPerson        Reason = "wrong_person"
	ReasonAgentNotApproved   Reason = "agent_not_approved"
	ReasonKeyAlreadyBound    Reason = "key_already_bound"
	ReasonConsentVoided      Reason = "consent_voided"
	ReasonInvitationUnusable Reason = "invitation_unusable"
	ReasonRecordAppendFailed Reason = "record_append_failed"
	ReasonDeviceSignInOff    Reason = "device_sign_in_off"
)

// Entry is how the flow began. All three end on the same sign-in, consent and binding checks.
type Entry string

const (
	EntryAgentFirst      Entry = "agent_first"
	EntryBoundInvitation Entry = "bound_invitation"
	EntryOpenLink        Entry = "open_link"
	EntryPortal          Entry = "portal"
)

// InvitationKind says whether an invitation names one person's record or only the enterprise.
type InvitationKind string

const (
	InvitationBound InvitationKind = "bound"
	InvitationOpen  InvitationKind = "open"
)

// InvitationState is the stored state of an invitation.
type InvitationState string

const (
	InvitationIssued   InvitationState = "issued"
	InvitationConsumed InvitationState = "consumed"
	InvitationRevoked  InvitationState = "revoked"
)

// Invitation is the stored invitation. It is found by the digest of its handle, and the handle itself is never stored.
type Invitation struct {
	Ref, Tenant string
	Kind        InvitationKind
	Person      string
	State       InvitationState
	ExpiresAt   time.Time
	ConsumedBy  string
	Mismatches  int
}

// Digest is the SHA-256 of an invitation handle, in lower-case hex: the only form in which a handle is stored.
func Digest(handle string) string {
	h := sha256.Sum256([]byte(handle))
	return hex.EncodeToString(h[:])
}

// RevokeInvitation revokes an unused invitation. Revoking one that was used changes nothing and does not disconnect the agent; the operator uses Pause or Disconnect.
func RevokeInvitation(i *Invitation) error {
	if i.State == InvitationConsumed {
		return ErrAlreadyUsed
	}
	i.State = InvitationRevoked
	return nil
}

func (i *Invitation) usable(tenant string, now time.Time) bool {
	return i != nil && i.State == InvitationIssued && i.Tenant == tenant && now.Before(i.ExpiresAt)
}

// Agent is what the flow knows of the agent after the protocol layer has verified its key. ClaimedUser is the pseudonymous user ID in the agent's own session: it is not an
// identity and is never read.
type Agent struct {
	ID, Key, Publisher, Deployment string
	ClaimedUser                    string
}

// Request begins a connection. Subject is the enterprise sign-in's subject from the authenticated session, never from the agent. There is no member for a record: the person
// never picks one and the agent never supplies one.
type Request struct {
	Tenant        string
	Subject       string
	Entry         Entry
	Invitation    string
	Agent         Agent
	Offer         connection.Offer
	PolicyVersion string
	Device        bool
	// RequestRef is the reference the agent gave its request (the pushed request of Mode 1); it is carried to the consent so the return can be made, and is never shown.
	RequestRef string
}

// Binding is what one consent is bound to, and the digest of it.
type Binding struct {
	Digest string
}

// Consent is the result of Begin: the person and the offer the consent screen shows, and the binding the final step checks again.
type Consent struct {
	Person                  string
	Tenant                  string
	Agent                   Agent
	Entry                   Entry
	Offered                 connection.Offer
	PolicyVersion           string
	Binding                 Binding
	Device                  bool
	ShowAgentBeforeApproval bool
	InvitationDigest        string
	Subject                 string
	RequestRef              string
	At                      time.Time
}

// Event is what the flow records: the payload of connection-event-payload.v1, with the Device Sign-In use for the console entry.
type Event struct {
	Name       string
	Tenant     string
	Connection string
	Invitation string
	Who        string
	Before     string
	After      string
	Reason     Reason
	Device     bool
	At         time.Time
}

// Config holds the counts and lifetimes. They are Founder values; zero refuses.
type Config struct {
	MismatchAlertCount int
	ConsentFreshness   time.Duration
}

// The ports. Each is the caller's; none is implemented here.
type (
	// Records is the enterprise's authority-facts source: the eligible records of a sign-in subject.
	Records interface {
		Lookup(ctx context.Context, tenant, subject string) ([]string, error)
	}
	// Keys says who a key is already bound to, across tenants, so a key bound elsewhere is refused.
	Keys interface {
		KeyOwner(ctx context.Context, key string) (person string, found bool, err error)
	}
	// Invites finds an invitation by the digest of its handle and counts a mismatch on it.
	Invites interface {
		Invitation(ctx context.Context, digest string) (*Invitation, error)
		CountMismatch(ctx context.Context, digest string) (int, error)
	}
	// Store is the one atomic final step: the Record event, the invitation's use, the key's binding and the connection all happen or none does.
	Store interface {
		Commit(ctx context.Context, ev Event, c connection.Connection, invitationDigest, key string) error
	}
	// Record appends an event that is not part of a connection (a failure, a security alert).
	Record interface {
		Append(ctx context.Context, ev Event) error
	}
)

// Ports are everything the flow reads and writes.
type Ports struct {
	Records  Records
	Keys     Keys
	Invites  Invites
	Vet      func(Agent) error
	Ceilings func(tenant string) connection.Ceiling
	Device   func(tenant string) bool
	Store    Store
	Record   Record
}

// Flow is the connect flow.
type Flow struct {
	cfg Config
	p   Ports
}

// New returns a flow over the given ports.
func New(cfg Config, p Ports) *Flow { return &Flow{cfg: cfg, p: p} }

// PeekResult is all a GET may learn from an invitation: which enterprise it names and whether it names a person.
type PeekResult struct {
	Tenant string
	Kind   InvitationKind
}

// Peek reads an invitation for the page that brings the person to the right enterprise. It changes nothing: a mail scanner's fetch never consumes it. An unknown, expired,
// revoked or used one gives the same refusal.
func (f *Flow) Peek(ctx context.Context, handle string, now time.Time) (PeekResult, error) {
	inv, err := f.p.Invites.Invitation(ctx, Digest(handle))
	if err != nil {
		return PeekResult{}, err
	}
	if inv == nil || inv.State != InvitationIssued || !now.Before(inv.ExpiresAt) {
		return PeekResult{}, ErrRefused
	}
	return PeekResult{Tenant: inv.Tenant, Kind: inv.Kind}, nil
}

func (f *Flow) fail(ctx context.Context, tenant, who, invitation string, reason Reason, device bool, at time.Time) error {
	ev := Event{Name: "CONNECTION_FAILED", Tenant: tenant, Who: who, Invitation: invitation, Before: "pending", After: "not_connected", Reason: reason, Device: device, At: at}
	if err := f.p.Record.Append(ctx, ev); err != nil {
		return errors.Join(ErrRefused, err)
	}
	return ErrRefused
}

type bindingDoc struct {
	AgentKey      string   `json:"agent_key_thumbprint"`
	Deployment    string   `json:"deployment"`
	Person        string   `json:"person"`
	Tenant        string   `json:"tenant"`
	Scopes        []string `json:"scopes"`
	PolicyVersion string   `json:"policy_version"`
}

func offered(o connection.Offer, c connection.Ceiling) connection.Offer {
	keep := func(in []string) []string {
		var out []string
		for _, s := range in {
			if slices.Contains(c.Allowed, s) {
				out = append(out, s)
			}
		}
		return out
	}
	return connection.Offer{Look: keep(o.Look), Change: keep(o.Change), Sensitive: keep(o.Sensitive)}
}

func bind(a Agent, person, tenant string, o connection.Offer, policy string) Binding {
	scopes := slices.Concat(o.Look, o.Change, o.Sensitive)
	slices.Sort(scopes)
	raw, _ := json.Marshal(bindingDoc{AgentKey: a.Key, Deployment: a.Deployment, Person: person, Tenant: tenant, Scopes: scopes, PolicyVersion: policy})
	h := sha256.Sum256(raw)
	return Binding{Digest: hex.EncodeToString(h[:])}
}

// check runs every rule that must hold both when the consent screen is shown and again at the final step, and returns the person, or the reason it refused.
func (f *Flow) check(ctx context.Context, r Request, digest string, now time.Time) (string, Reason, error) {
	if r.Device && !f.p.Device(r.Tenant) {
		return "", ReasonDeviceSignInOff, ErrRefused
	}
	if f.p.Vet == nil || f.p.Vet(r.Agent) != nil {
		return "", ReasonAgentNotApproved, ErrRefused
	}
	recs, err := f.p.Records.Lookup(ctx, r.Tenant, r.Subject)
	if err != nil {
		return "", "", err
	}
	if len(recs) != 1 {
		return "", ReasonNoSingleRecord, ErrRefused
	}
	person := recs[0]
	if owner, found, err := f.p.Keys.KeyOwner(ctx, r.Agent.Key); err != nil {
		return "", "", err
	} else if found && owner != person {
		return "", ReasonKeyAlreadyBound, ErrRefused
	}
	if r.Entry == EntryBoundInvitation || r.Entry == EntryOpenLink {
		d := digest
		inv, err := f.p.Invites.Invitation(ctx, d)
		if err != nil {
			return "", "", err
		}
		if !inv.usable(r.Tenant, now) {
			return "", ReasonInvitationUnusable, ErrRefused
		}
		if r.Entry == EntryBoundInvitation {
			if inv.Kind != InvitationBound || inv.Person != person {
				n, err := f.p.Invites.CountMismatch(ctx, d)
				if err != nil {
					return "", "", err
				}
				if n == f.cfg.MismatchAlertCount {
					if err := f.p.Record.Append(ctx, Event{Name: "SECURITY_ALERT", Tenant: r.Tenant, Invitation: inv.Ref, Who: person, Reason: ReasonWrongPerson, At: now}); err != nil {
						return "", "", err
					}
				}
				return "", ReasonWrongPerson, ErrRefused
			}
		} else if inv.Kind != InvitationOpen {
			return "", ReasonInvitationUnusable, ErrRefused
		}
	}
	return person, "", nil
}

// Begin runs the checks for the consent screen and returns what it shows. It writes nothing except a failure or an alert: a browser closed after consent, or an agent that never
// redeems, leaves nothing connected and nothing consumed.
func (f *Flow) Begin(ctx context.Context, r Request, now time.Time) (Consent, error) {
	if f.cfg.ConsentFreshness <= 0 || (r.Entry == EntryBoundInvitation && f.cfg.MismatchAlertCount <= 0) {
		return Consent{}, ErrNotConfigured
	}
	person, reason, err := f.check(ctx, r, digestOf(r.Invitation), now)
	if err != nil {
		if reason == "" {
			return Consent{}, err
		}
		return Consent{}, f.fail(ctx, r.Tenant, r.Subject, digestOf(r.Invitation), reason, r.Device, now)
	}
	o := offered(r.Offer, f.p.Ceilings(r.Tenant))
	c := Consent{Person: person, Tenant: r.Tenant, Agent: r.Agent, Entry: r.Entry, Offered: o, PolicyVersion: r.PolicyVersion, Binding: bind(r.Agent, person, r.Tenant, o, r.PolicyVersion), Device: r.Device, ShowAgentBeforeApproval: r.Device, Subject: r.Subject, RequestRef: r.RequestRef, At: now}
	if r.Invitation != "" {
		c.InvitationDigest = Digest(r.Invitation)
	}
	return c, nil
}

// Complete is the final step. It checks everything again against the present state; a change to the agent's approval, the person's record, the ceiling, the key or the
// invitation voids the consent. Only then does the one atomic commit run; if it fails, nothing is connected and the invitation is not used.
func (f *Flow) Complete(ctx context.Context, c Consent, choice connection.Choice, now time.Time) (connection.Connection, error) {
	if f.cfg.ConsentFreshness <= 0 {
		return connection.Connection{}, ErrNotConfigured
	}
	if now.Sub(c.At) > f.cfg.ConsentFreshness || now.Before(c.At) {
		return connection.Connection{}, errors.Join(ErrConsentVoided, f.fail(ctx, c.Tenant, c.Person, c.InvitationDigest, ReasonConsentVoided, c.Device, now))
	}
	r := Request{Tenant: c.Tenant, Entry: c.Entry, Agent: c.Agent, Device: c.Device, PolicyVersion: c.PolicyVersion}
	r.Subject = c.Subject
	person, reason, err := f.check(ctx, r, c.InvitationDigest, now)
	if err != nil {
		if reason == "" {
			return connection.Connection{}, err
		}
		return connection.Connection{}, f.fail(ctx, c.Tenant, c.Person, c.InvitationDigest, reason, c.Device, now)
	}
	o := offered(c.Offered, f.p.Ceilings(c.Tenant))
	if bind(c.Agent, person, c.Tenant, o, c.PolicyVersion).Digest != c.Binding.Digest {
		return connection.Connection{}, errors.Join(ErrConsentVoided, f.fail(ctx, c.Tenant, c.Person, c.InvitationDigest, ReasonConsentVoided, c.Device, now))
	}
	ref := "work.connection:" + c.Binding.Digest[:32]
	conn, _, err := connection.Connect(ref, person, c.Offered, choice, f.p.Ceilings(c.Tenant), now)
	if err != nil {
		return connection.Connection{}, err
	}
	ev := Event{Name: "CONNECTION_COMPLETED", Tenant: c.Tenant, Connection: ref, Invitation: c.InvitationDigest, Who: person, Before: "pending", After: "connected", Device: c.Device, At: now}
	if err := f.p.Store.Commit(ctx, ev, conn, c.InvitationDigest, c.Agent.Key); err != nil {
		if errors.Is(err, ErrRefused) {
			return connection.Connection{}, ErrRefused
		}
		return connection.Connection{}, errors.Join(ErrNotConnected, f.fail(ctx, c.Tenant, person, c.InvitationDigest, ReasonRecordAppendFailed, c.Device, now))
	}
	return conn, nil
}

func digestOf(handle string) string {
	if handle == "" {
		return ""
	}
	return Digest(handle)
}
