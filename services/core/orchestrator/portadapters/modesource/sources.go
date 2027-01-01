package modesource

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"github.com/Noemai-org/noema/services/core/trust/keycustody"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
)

// ErrConfig is a missing part. There are no defaults (AGENT-16).
var ErrConfig = errors.New("modesource: the sources need admin logins, the pack's facts, a valid policy cap, a clock and a positive timeout")

// Pack is what the sources need from the loaded pack. FromTrustPack builds one from the Trust pack.
type Pack interface {
	Registered(capabilityID string) bool
	IsProhibited(capabilityID string) bool
	// Governed names the connector and command a governed write is bound to; ok is false for a capability that is not a governed write.
	Governed(capabilityID string) (connectorRef, command string, ok bool)
	// Ref is the pack's reference as a grant carries it: `<pack id>@<version>`.
	Ref() string
	// Handoff is the handoff the pack declares, or nil.
	Handoff() *packdoc.Handoff
	// ManifestSHA256 is the hash of the manifest the pack was verified against, the value a tenant's binding names (INV-16).
	ManifestSHA256() string
}

// Custody gives the facts of the key custody of one tenant at the set-time (SEC-24; A1894, A2017): the composition's signers and intervals, the keys' creation times and REC-07's anchoring status. The
// judgement is trust/modes.CheckGoverned's, in one place; a Sources with no Custody supplies none, and a real tenant's GOVERNED is then refused.
type Custody interface {
	Facts(ctx context.Context, tenantID string) (keycustody.Inputs, error)
}

// Config is everything a Sources needs.
type Config struct {
	Logins    modestore.Logins // each tenant's own admin emitter login, and no other tenant's
	Packs     []Pack           // the process's own pack first, then the others of the tenants' sets (LoadPacks)
	Evidence  Evidence
	PolicyCap modes.Mode // Trust policy's cap, the composition's value (modegate.PackCaps)
	Clock     clock.Clock
	Timeout   time.Duration
	// Custody is optional: nil supplies no key-custody facts, which refuses GOVERNED on a real tenant (the safe state).
	Custody Custody
}

// Sources implements modestore.Sources.
type Sources struct {
	logins   modestore.Logins
	packs    []capped
	evidence Evidence
	clock    clock.Clock
	timeout  time.Duration
	custody  Custody
}

// capped is a pack with its caps.
type capped struct {
	Pack
	caps *modegate.PackCaps
}

var _ modestore.Sources = (*Sources)(nil)

// New builds the sources.
func New(c Config) (*Sources, error) {
	if c.Logins == nil || len(c.Packs) == 0 || c.Clock == nil || c.Timeout <= 0 || c.PolicyCap < modes.Off || c.PolicyCap > modes.Governed {
		return nil, ErrConfig
	}
	s := &Sources{logins: c.Logins, evidence: c.Evidence, clock: c.Clock, timeout: c.Timeout, custody: c.Custody}
	for _, p := range c.Packs {
		if p == nil {
			return nil, ErrConfig
		}
		caps, err := modegate.NewPackCaps(p.Ref(), p, p.Governed, p.Handoff(), c.PolicyCap, c.Clock)
		if err != nil {
			return nil, ErrConfig
		}
		s.packs = append(s.packs, capped{Pack: p, caps: caps})
	}
	return s, nil
}

// read runs f in a read-only transaction of the tenant's own admin login, which is rolled back whatever f does: no source writes.
func (s *Sources) read(ctx context.Context, tenantID string, f func(ctx context.Context, tx pgx.Tx) error) error {
	b, err := s.logins.For(tenantID)
	if err != nil {
		return fmt.Errorf("modesource: no admin login for the tenant: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	tx, err := b.Begin(ctx)
	if err != nil {
		return fmt.Errorf("modesource: begin: %w", err)
	}
	defer func() {
		rb, stop := context.WithTimeout(context.WithoutCancel(ctx), s.timeout)
		defer stop()
		_ = tx.Rollback(rb) // a read: nothing to keep
	}()
	return f(ctx, tx)
}

// tier reads the newest qualification of the connector command through the control plane's one function.
func (s *Sources) tier(ctx context.Context, tenantID string) modegate.TierReader {
	return func(_ context.Context, connector, command string) (string, time.Time, bool, error) {
		var tier string
		var until time.Time
		err := s.read(ctx, tenantID, func(ctx context.Context, tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT o_tier, o_valid_until FROM capability_mode_tier_t($1, $2)`, connector, command).Scan(&tier, &until)
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return "", time.Time{}, false, nil
		}
		if err != nil {
			return "", time.Time{}, false, fmt.Errorf("modesource: the connector qualification could not be read: %w", err)
		}
		return tier, until, true, nil
	}
}

// Caps implements modestore.Sources: the caps under the one pack of the tenant's set that declares the capability. When none does, or two do, the cap of the pack is OFF.
func (s *Sources) Caps(ctx context.Context, tenantID, capabilityID string) (modes.Caps, error) {
	set, _, err := s.setOf(ctx, tenantID)
	if err != nil {
		return modes.Caps{}, err
	}
	if by := declaring(set, capabilityID); len(by) == 1 {
		return by[0].caps.CapsWith(ctx, capabilityID, s.tier(ctx, tenantID), s.chosen(tenantID))
	}
	caps, err := s.packs[0].caps.CapsWith(ctx, capabilityID, s.tier(ctx, tenantID), s.chosen(tenantID))
	caps.Pack, caps.Hold, caps.PackVersion = modes.Off, "", ""
	return caps, err
}

// Governed implements modestore.Sources: how many packs of the tenant's set declare the capability and, when it is one, the committed record of the capability (nil when none) with that pack's version, the connector
// and the tier it runs under now (A2116). Another pack's record is not that one's: a record names the pack version it was gathered under. The tier is empty when the capability is not a governed write, or has no
// unexpired qualification: a record gathered under a tier cannot match no tier.
func (s *Sources) Governed(ctx context.Context, tenantID, capabilityID string) (modes.GovernedBasis, error) {
	set, whole, err := s.setOf(ctx, tenantID)
	if err != nil {
		return modes.GovernedBasis{}, err
	}
	by := declaring(set, capabilityID)
	b := modes.GovernedBasis{Declaring: len(by), SetUnread: !whole}
	if s.custody != nil {
		// A source that cannot answer leaves the zero custody, which refuses GOVERNED on a real tenant: never a pass. It is read before any early return, so every basis carries it (A2017).
		if in, err := s.custody.Facts(ctx, tenantID); err == nil {
			b.Custody = in
		}
	}
	if len(by) != 1 {
		return b, nil
	}
	if h := by[0].Handoff(); h != nil {
		b.HandoffDeclared = true
		chosen, err := s.destination(ctx, tenantID, capabilityID)
		if err != nil {
			return modes.GovernedBasis{}, err
		}
		b.HandoffDestination = chosen == settings.ConsoleOnly && h.Console
	}
	b.Evidence, b.PackVersion = s.evidence.For(capabilityID), by[0].Ref()
	connector, command, ok := by[0].Governed(capabilityID)
	if !ok {
		return b, nil
	}
	b.ConnectorID = connector
	tier, until, found, err := s.tier(ctx, tenantID)(ctx, connector, command)
	if err != nil {
		return modes.GovernedBasis{}, err
	}
	if found && s.clock.Now().Before(until) {
		b.Tier = tier
	}
	return b, nil
}

func (s *Sources) chosen(tenantID string) modegate.DestinationReader {
	return func(ctx context.Context, capabilityID string) (settings.Destination, error) {
		return s.destination(ctx, tenantID, capabilityID)
	}
}

// destination is where the tenant's handoffs of the capability go: the capability's own setting, or else the tenant's default (settings.InForce, read here through the control plane's one function). It is empty
// when there is neither. A setting may change after this read; it can only become another destination of the contract, and there is one.
func (s *Sources) destination(ctx context.Context, tenantID, capabilityID string) (settings.Destination, error) {
	for _, scope := range []string{capabilityID, ""} {
		var chosen *string
		if err := s.read(ctx, tenantID, func(ctx context.Context, tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT o_destination FROM handoff_setting_lock_t($1)`, scope).Scan(&chosen)
		}); err != nil {
			return "", fmt.Errorf("modesource: the tenant's handoff setting could not be read: %w", err)
		}
		if chosen != nil {
			return settings.Destination(*chosen), nil
		}
	}
	return "", nil
}

// declaring are the packs that declare the capability, a prohibited one included.
func declaring(set []capped, capabilityID string) (by []capped) {
	for _, p := range set {
		if p.Registered(capabilityID) || p.IsProhibited(capabilityID) {
			by = append(by, p)
		}
	}
	return by
}

// setOf is the tenant's packs: the loaded ones whose manifest is the one a binding of the tenant names, read through the control plane's one function (migration 0210). whole is false when a bound pack is not among
// them. A tenant with no binding has the process's own pack.
func (s *Sources) setOf(ctx context.Context, tenantID string) (set []capped, whole bool, err error) {
	var bound []string
	if err := s.read(ctx, tenantID, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT o_manifest_sha256 FROM capability_mode_pack_set_t()`)
		if err != nil {
			return err
		}
		bound, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	}); err != nil {
		return nil, false, fmt.Errorf("modesource: the tenant's pack bindings could not be read: %w", err)
	}
	if len(bound) == 0 {
		return s.packs[:1], true, nil
	}
	for _, hash := range bound {
		for _, p := range s.packs {
			if p.ManifestSHA256() == hash {
				set = append(set, p)
			}
		}
	}
	return set, len(set) == len(bound), nil
}

// SyntheticTenant implements modestore.Sources: true only for a tenant provisioned as synthetic. A tenant with no row is real.
func (s *Sources) SyntheticTenant(ctx context.Context, tenantID string) (bool, error) {
	var class string
	err := s.read(ctx, tenantID, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT capability_mode_tenant_class_t()`).Scan(&class)
	})
	if err != nil {
		return false, fmt.Errorf("modesource: the tenant's class could not be read: %w", err)
	}
	return class == "SYNTHETIC", nil
}

// Qualification implements modestore.QualificationReader: the connector a capability's write is bound to and the newest stored qualification of it (UI-08 slice 2; REQ-UI-003, INV-34). It is the row
// the tier cap reads, as stored and not verified here: Execution verifies the signed record at dispatch and is the authority. A capability that is not a governed write has no connector.
func (s *Sources) Qualification(ctx context.Context, tenantID, capabilityID string) (modestore.Qualification, error) {
	set, _, err := s.setOf(ctx, tenantID)
	if err != nil {
		return modestore.Qualification{}, err
	}
	by := declaring(set, capabilityID) // A2116: the pack of the tenant's set that declares it; none or more than one is no connector to read
	if len(by) != 1 {
		return modestore.Qualification{}, nil
	}
	connector, command, ok := by[0].Governed(capabilityID)
	if !ok {
		return modestore.Qualification{}, nil
	}
	tier, until, found, err := s.tier(ctx, tenantID)(ctx, connector, command)
	if err != nil {
		return modestore.Qualification{}, err
	}
	if !found {
		return modestore.Qualification{ConnectorID: connector}, nil
	}
	return modestore.Qualification{ConnectorID: connector, Found: true, Tier: tier, ValidUntil: until.UTC()}, nil
}
