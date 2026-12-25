package modesource

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	"github.com/Noemai-org/noema/services/core/platform/clock"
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
}

// Custody gives the facts of the key custody of one tenant at the set-time (SEC-24; A1894, A2017): the composition's signers and intervals, the keys' creation times and REC-07's anchoring status. The
// judgement is trust/modes.CheckGoverned's, in one place; a Sources with no Custody supplies none, and a real tenant's GOVERNED is then refused.
type Custody interface {
	Facts(ctx context.Context, tenantID string) (keycustody.Inputs, error)
}

// Config is everything a Sources needs.
type Config struct {
	Logins    modestore.Logins // each tenant's own admin emitter login, and no other tenant's
	Pack      Pack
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
	pack     Pack
	evidence Evidence
	caps     *modegate.PackCaps
	clock    clock.Clock
	timeout  time.Duration
	custody  Custody
}

var _ modestore.Sources = (*Sources)(nil)

// New builds the sources.
func New(c Config) (*Sources, error) {
	if c.Logins == nil || c.Pack == nil || c.Clock == nil || c.Timeout <= 0 || c.PolicyCap < modes.Off || c.PolicyCap > modes.Governed {
		return nil, ErrConfig
	}
	caps, err := modegate.NewPackCaps(c.Pack, c.Pack.Governed, c.PolicyCap, c.Clock)
	if err != nil {
		return nil, ErrConfig
	}
	return &Sources{logins: c.Logins, pack: c.Pack, evidence: c.Evidence, caps: caps, clock: c.Clock, timeout: c.Timeout, custody: c.Custody}, nil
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

// Caps implements modestore.Sources.
func (s *Sources) Caps(ctx context.Context, tenantID, capabilityID string) (modes.Caps, error) {
	return s.caps.CapsWith(ctx, capabilityID, s.tier(ctx, tenantID))
}

// Governed implements modestore.Sources: the committed record of the capability (nil when none), with the pack version, the connector and the tier it runs under now. The tier is empty when the
// capability is not a governed write, or has no unexpired qualification: a record gathered under a tier cannot match no tier.
func (s *Sources) Governed(ctx context.Context, tenantID, capabilityID string) (modes.GovernedBasis, error) {
	b := modes.GovernedBasis{Evidence: s.evidence.For(capabilityID), PackVersion: s.pack.Ref()}
	packs, err := s.packsBound(ctx, tenantID)
	if err != nil {
		return modes.GovernedBasis{}, err
	}
	b.PacksBound = packs
	if s.custody != nil {
		// A source that cannot answer leaves the zero custody, which refuses GOVERNED on a real tenant: never a pass.
		if in, err := s.custody.Facts(ctx, tenantID); err == nil {
			b.Custody = in
		}
	}
	connector, command, ok := s.pack.Governed(capabilityID)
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

// packsBound is how many packs the tenant is bound to, through the control plane's one function (migration 0084). A tenant with no binding has none.
func (s *Sources) packsBound(ctx context.Context, tenantID string) (int, error) {
	var n int
	if err := s.read(ctx, tenantID, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT capability_mode_pack_count_t()`).Scan(&n)
	}); err != nil {
		return 0, fmt.Errorf("modesource: the tenant's pack bindings could not be read: %w", err)
	}
	if n < 0 {
		return 0, fmt.Errorf("modesource: the tenant's pack count is negative")
	}
	return n, nil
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
