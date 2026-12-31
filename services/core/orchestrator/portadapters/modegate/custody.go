package modegate

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/record/anchorstatus"
	"github.com/Noemai-org/noema/services/core/trust/keycustody"
)

// ErrCustodyUnread is the lapse a gate reports when the facts of the key custody could not be read: a source that cannot answer is a lapse, never a pass (A2017).
var ErrCustodyUnread = errors.New("modegate: the key custody could not be read")

// CustodyFacts gives the facts the key-custody check reads for one tenant, on the caller's transaction (the Trust login's own tenant rows). The judgement is trust/modes.CustodyRefusal's, in one place.
type CustodyFacts interface {
	Facts(ctx context.Context, tx pgx.Tx, tenantID string) (keycustody.Inputs, error)
}

// LapseAlerter is told when a lapse of the key custody held a GOVERNED capability down to ASSISTED (A2017). part is the missing part (keycustody.ErrNotManaged, ErrNoRotation or ErrNotAnchored, or
// ErrCustodyUnread). It carries no value and no key. Where the alert goes (the console, the health view) is the composition's; a gate with no alerter is refused.
type LapseAlerter interface {
	CustodyLapsed(ctx context.Context, tenantID, capabilityID string, part error)
}

// RotationAlerter is the optional second half of a LapseAlerter: it is told when the custody holds and a key has been in force longer than the rotation interval (keycustody.Inputs.RotationAlertAfter), so
// a rotation is due before the ceiling lapses the custody. A LapseAlerter that does not implement it hears nothing and the gate works as before.
type RotationAlerter interface {
	RotationDue(ctx context.Context, tenantID, capabilityID string)
}

// KeyCustodyConfig is everything KeyCustody needs. No member has a default (AGENT-16): the intervals and the tolerance are the Founder's values, and a zero one is a refusal at grant issuance.
type KeyCustodyConfig struct {
	// Base is the composition's part of the facts: the closed set of signing identities, the composed signer of each, and the three intervals. Now, ActiveKeyCreated and the anchor facts are read live
	// and overwrite whatever Base holds.
	Base keycustody.Inputs
	// KeyCreated gives when the newest active key of an identity was created; found is false when there is none. An error or a missing key leaves the rotation not in force.
	KeyCreated func(ctx context.Context, identity string) (created time.Time, found bool, err error)
	// KeyCreatedIn is KeyCreated on the caller's own transaction (the Trust login's, which may read signing_key). When it is set it is asked and KeyCreated is not.
	KeyCreatedIn func(ctx context.Context, tx pgx.Tx, identity string) (created time.Time, found bool, err error)
	Clock        clock.Clock
	// Timeout bounds the status read; the read carries its own deadline (REC-07's status reader requires one).
	Timeout time.Duration
}

// KeyCustody is CustodyFacts: the composition's signers and intervals, the keys' creation times, and REC-07's anchoring status read through the Trust login.
type KeyCustody struct{ cfg KeyCustodyConfig }

var _ CustodyFacts = (*KeyCustody)(nil)

// NewKeyCustody builds the source. Every part is required.
func NewKeyCustody(c KeyCustodyConfig) (*KeyCustody, error) {
	if (c.KeyCreated == nil && c.KeyCreatedIn == nil) || c.Clock == nil || c.Timeout <= 0 {
		return nil, errors.New("modegate: the key custody needs the keys' creation times, a clock and a positive timeout")
	}
	return &KeyCustody{cfg: c}, nil
}

// Facts implements CustodyFacts. The anchoring is CURRENT by REC-07's status or it is not found: an UNKNOWN or STALE status, an unreadable one and a tenant with no result are all "not anchored".
func (k *KeyCustody) Facts(ctx context.Context, tx pgx.Tx, tenantID string) (keycustody.Inputs, error) {
	if k == nil || (k.cfg.KeyCreated == nil && k.cfg.KeyCreatedIn == nil) || k.cfg.Clock == nil || tx == nil {
		return keycustody.Inputs{}, ErrCustodyUnread
	}
	in := k.cfg.Base
	in.Signers = make(map[string]signer.Signer, len(k.cfg.Base.Signers))
	for id, s := range k.cfg.Base.Signers {
		in.Signers[id] = s
	}
	in.Now = k.cfg.Clock.Now()
	in.ActiveKeyCreated = map[string]time.Time{}
	for _, id := range in.Identities {
		created, found, err := k.keyCreated(ctx, tx, id)
		if err == nil && found {
			in.ActiveKeyCreated[id] = created
		}
	}
	rctx, cancel := context.WithTimeout(ctx, k.cfg.Timeout)
	defer cancel()
	st, err := anchorstatus.Reader{Source: anchorstatus.PGSource{DB: tx}, Clock: k.cfg.Clock, Tolerance: in.AnchorInterval + in.AnchorTolerance}.Read(rctx, tenantID)
	in.AnchorFound, in.AnchorUnreadable = false, err != nil
	if err == nil && st.State == anchorstatus.Current && st.LastAnchorAt != nil {
		in.AnchorFound, in.NewestAnchor = true, *st.LastAnchorAt
	}
	return in, nil
}

func (k *KeyCustody) keyCreated(ctx context.Context, tx pgx.Tx, identity string) (time.Time, bool, error) {
	if k.cfg.KeyCreatedIn != nil {
		return k.cfg.KeyCreatedIn(ctx, tx, identity)
	}
	return k.cfg.KeyCreated(ctx, identity)
}

// synthetic reads the class of the Trust login's own tenant: REAL when there is no row (migration 0100).
func synthetic(ctx context.Context, tx pgx.Tx) (bool, error) {
	var class string
	if err := tx.QueryRow(ctx, `SELECT tenant_class_of_login()`).Scan(&class); err != nil {
		return false, fmt.Errorf("modegate: the tenant's class could not be read: %w", err)
	}
	return class == "SYNTHETIC", nil
}
