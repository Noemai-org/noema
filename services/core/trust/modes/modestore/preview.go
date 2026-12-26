package modestore

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

// The mode preview and the facts of a capability (UI-08 slice 2; REQ-TRU-017, REQ-UI-003; INV-12; A2025). The console cannot link Trust, so the one check that decides a mode change (modes.Decide)
// is also what answers "what would this change do": the same sources, the same locked read of the setting and the kill switch, the same function. A preview is a read-only transaction that is
// rolled back, so it writes no setting, no Record event and no spent token, and it gives no operator any right: it asks Decide with a stand-in operator who holds the permission and a strong
// login, so that the answer is about the change and not about who asks. Who may ask, and whether the real login is strong enough, are the route's and the token's.

// Preview is what a mode change would do.
type Preview struct {
	Seen            int64 // the version in force; 0 when the capability has no setting
	Before          modes.Mode
	BeforeEffective modes.Mode
	// Change is what the change does to authority. It is empty when the change is refused for a reason that is not about direction.
	Change             modes.Direction
	After              modes.Mode
	AfterEffective     modes.Mode
	CappedBy           []modes.Cap
	FreshLoginRequired bool // true for a raise (A1905)
	Refusal            *modes.Refusal
}

// Preview asks the decision what the change would do, against the version in force (the request's own expected version is not read: a preview is made against the setting as it is).
func (s *Store) Preview(ctx context.Context, tenantID string, req modes.Request) (Preview, error) {
	if s == nil || s.Logins == nil || s.Sources == nil || s.Clock == nil || s.Timeout <= 0 {
		return Preview{}, ErrConfig
	}
	if !chain.ValidTenantID(tenantID) {
		return Preview{}, &modes.Refusal{Code: modes.CodeNotPermitted, Reason: "the tenant is not an ID"}
	}
	ctx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	k, err := s.known(ctx, tenantID, req.CapabilityID)
	if err != nil {
		return Preview{}, err
	}
	b, err := s.Logins.For(tenantID)
	if err != nil {
		return Preview{}, fmt.Errorf("modestore: no admin login for the tenant: %w", err)
	}
	var out Preview
	err = readTx(ctx, b, s.Timeout, func(tx pgx.Tx) error {
		prior, err := lockAndRead(ctx, tx, tenantID, req)
		if err != nil {
			return err
		}
		killed, err := killSwitch(ctx, tx)
		if err != nil {
			return err
		}
		now := s.Clock.Now().UTC().Truncate(time.Microsecond)
		out = decide(tenantID, req, prior, modes.Context{Now: now, Caps: k.caps, SyntheticTenant: k.synthetic, RealStanding: s.RealStanding, KillSwitchOn: killed, Governed: k.basis, AssistedOpen: s.AssistedOpen})
		return nil
	})
	if err != nil {
		return Preview{}, err
	}
	return out, nil
}

// decide is the one call of modes.Decide that a preview makes.
func decide(tenantID string, req modes.Request, prior *modes.Config, c modes.Context) Preview {
	p := Preview{}
	if prior != nil {
		p.Seen = prior.Version
		p.Before = prior.Requested()
		p.BeforeEffective, _ = modes.Effective(prior.Active(c.Now), c.Caps)
	}
	p.After, p.AfterEffective = p.Before, p.BeforeEffective
	req.ExpectedVersion = p.Seen
	stand := modes.Operator{PrincipalID: "operator:preview", TenantID: tenantID, Permissions: []string{modes.PermissionModeChange}, Assurance: modes.AssuranceStepUp}
	out, err := modes.Decide(stand, req, prior, c)
	if err != nil {
		var r *modes.Refusal
		if errors.As(err, &r) {
			p.Refusal = r
			switch r.Code {
			case modes.CodeKillSwitchOn, modes.CodeGovernedEvidence, modes.CodeStaleVersion, modes.CodeStepUpRequired:
				p.Change, p.FreshLoginRequired = modes.DirectionRaise, true // each is a refusal of a raise: Decide gives these only for one
			}
			return p
		}
		p.Refusal = &modes.Refusal{Code: modes.CodeInvalid, Reason: "the change could not be judged"}
		return p
	}
	p.Change, p.After, p.AfterEffective, p.CappedBy = out.Direction, out.Next.Requested(), out.Effective, out.CappedBy
	p.FreshLoginRequired = out.Direction == modes.DirectionRaise
	return p
}

// Qualification is what the sources know of the connector a capability's write is bound to. Found is false when there is no record for it.
type Qualification struct {
	ConnectorID string
	Found       bool
	Tier        string
	ValidUntil  time.Time
}

// QualificationReader is the optional part of Sources that can say which connector a capability is bound to and how its qualification stands. A Sources that does not implement it gives no connector facts.
type QualificationReader interface {
	Qualification(ctx context.Context, tenantID, capabilityID string) (Qualification, error)
}

// Facts are what limits a capability and what its evidence is: every input of the decision for one capability, read the way the decision reads them.
type Facts struct {
	CapabilityID string
	Synthetic    bool
	Caps         modes.Caps
	Basis        modes.GovernedBasis
	// GovernedRefusal is nil when the evidence rule of GOVERNED is met (always for a synthetic tenant), and the refusal CheckGoverned gives otherwise.
	GovernedRefusal *modes.Refusal
	RealStanding    bool
	KillSwitchOn    bool
	Connector       *Qualification // nil when the sources cannot say
	AsOf            time.Time
	// Current is the setting in force (nil when the capability has none and is inactive), Effective the mode it gives now after the caps and CappedBy every cap below the setting.
	Current   *modes.Config
	Effective modes.Mode
	CappedBy  []modes.Cap
}

// Facts reads the inputs of the decision for one capability. A fault in any source is an error: nothing is guessed.
func (s *Store) Facts(ctx context.Context, tenantID, capabilityID string) (Facts, error) {
	if s == nil || s.Logins == nil || s.Sources == nil || s.Clock == nil || s.Timeout <= 0 {
		return Facts{}, ErrConfig
	}
	if !chain.ValidTenantID(tenantID) {
		return Facts{}, &modes.Refusal{Code: modes.CodeNotPermitted, Reason: "the tenant is not an ID"}
	}
	ctx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	k, err := s.known(ctx, tenantID, capabilityID)
	if err != nil {
		return Facts{}, err
	}
	f := Facts{CapabilityID: capabilityID, Synthetic: k.synthetic, Caps: k.caps, Basis: k.basis, RealStanding: s.RealStanding, AsOf: s.Clock.Now().UTC()}
	if err := modes.CheckGoverned(k.synthetic, capabilityID, k.basis); err != nil {
		var r *modes.Refusal
		if !errors.As(err, &r) {
			return Facts{}, err
		}
		f.GovernedRefusal = r
	}
	if q, ok := s.Sources.(QualificationReader); ok {
		qual, err := q.Qualification(ctx, tenantID, capabilityID)
		if err != nil {
			return Facts{}, fmt.Errorf("modestore: the connector qualification could not be read: %w", err)
		}
		f.Connector = &qual
	}
	b, err := s.Logins.For(tenantID)
	if err != nil {
		return Facts{}, fmt.Errorf("modestore: no admin login for the tenant: %w", err)
	}
	if err := readTx(ctx, b, s.Timeout, func(tx pgx.Tx) error {
		var kerr error
		if f.KillSwitchOn, kerr = killSwitch(ctx, tx); kerr != nil {
			return kerr
		}
		f.Current, kerr = lockAndRead(ctx, tx, tenantID, Request(capabilityID))
		return kerr
	}); err != nil {
		return Facts{}, err
	}
	if f.Current != nil {
		f.Effective, f.CappedBy = modes.Effective(f.Current.Active(f.AsOf), k.caps)
	}
	return f, nil
}

// Request is the one capability's default setting (the segment the store keeps): what lockAndRead needs to find it.
func Request(capabilityID string) modes.Request { return modes.Request{CapabilityID: capabilityID} }

func killSwitch(ctx context.Context, tx pgx.Tx) (bool, error) {
	var killed bool
	if err := tx.QueryRow(ctx, `SELECT capability_mode_kill_switch_t()`).Scan(&killed); err != nil {
		return false, fmt.Errorf("modestore: the kill switch could not be read: %w", err)
	}
	return killed, nil
}

// readTx runs f in a transaction of the tenant's own admin login that is ALWAYS rolled back: a read.
func readTx(ctx context.Context, b Beginner, timeout time.Duration, f func(pgx.Tx) error) error {
	tx, err := b.Begin(ctx)
	if err != nil {
		return fmt.Errorf("modestore: begin: %w", err)
	}
	defer func() {
		rb, stop := context.WithTimeout(context.WithoutCancel(ctx), timeout)
		defer stop()
		_ = tx.Rollback(rb)
	}()
	return f(tx)
}
