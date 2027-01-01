package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/telemetry"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/keycustody"
)

// compose_custody.go composes the key-custody check of the one GOVERNED check (SEC-24; A2017, A2131, A2402; REQ-SEC-005, REQ-TRU-017, REQ-AUD-007; INV-03, INV-12, INV-29; SoT §47.4): the facts the
// check reads (the identities, their composed signers, the creation of each newest active key, the anchoring status) and the alert of a lapse. No number is in this file: the rotation interval, the
// key ceiling and the anchor bounds arrive by configuration and an unset one is refused (AGENT-16).

const (
	// EnvCustodyIdentities is the closed set of signing identities on a GOVERNED path, comma separated (for example the identities of the deployed key ring). Required, no default.
	EnvCustodyIdentities = "NOEMA_CUSTODY_IDENTITIES"
	// EnvCustodyRotationDays is the rotation interval, in whole days: a key is rotated at least this often. It must not exceed the ceiling. Required, no default (A2402).
	EnvCustodyRotationDays = "NOEMA_CUSTODY_ROTATION_DAYS"
	// EnvCustodyKeyCeilingDays is the ceiling, in whole days: the longest an active key may be in force before GOVERNED is held at ASSISTED. Required, no default (A2402).
	EnvCustodyKeyCeilingDays = "NOEMA_CUSTODY_KEY_CEILING_DAYS"
	// EnvCustodyAnchorIntervalS is the interval at which the Record chain heads are anchored, in whole seconds. Required, no default.
	EnvCustodyAnchorIntervalS = "NOEMA_CUSTODY_ANCHOR_INTERVAL_S"
	// EnvCustodyAnchorToleranceS is how much older than the interval the newest anchor may be, in whole seconds. Required, no default.
	EnvCustodyAnchorToleranceS = "NOEMA_CUSTODY_ANCHOR_TOLERANCE_S"
	// EnvCustodyStatusTimeoutMS bounds the read of the anchoring status, in whole milliseconds. Required, no default.
	EnvCustodyStatusTimeoutMS = "NOEMA_CUSTODY_STATUS_TIMEOUT_MS"
)

// errCustodyUnset is the state of a process that was given no key-custody setting at all. It is not a start-up failure (a bench of synthetic tenants needs no custody) but it composes no facts: a gate
// without facts treats every real tenant's GOVERNED capability as ASSISTED, never as GOVERNED (A2017). A setting that is given in part is an error that names the settings that are missing.
var errCustodyUnset = errors.New("cmd/core: no key-custody setting is given")

var (
	custodyWholeRe    = regexp.MustCompile(`^[1-9][0-9]{0,8}$`)
	custodyIdentityRe = regexp.MustCompile(`^[a-z][a-z-]*$`) // the identity part of a key ID (migration 0013, signing_key_id_shape)
)

// custodySettings are the settings of the check, from configuration only.
type custodySettings struct {
	Identities []string
	// Rotation is the interval a key is rotated at; the check itself reads KeyCeiling. It is required so that a deployment cannot name a ceiling and no rotation.
	Rotation, KeyCeiling, AnchorInterval, AnchorTolerance, StatusTimeout time.Duration
}

func custodyWhole(env Env, name string, unit time.Duration) (time.Duration, error) {
	raw := env.Getenv(name)
	n, err := strconv.ParseInt(raw, 10, 64)
	if !custodyWholeRe.MatchString(raw) || err != nil {
		return 0, fmt.Errorf("cmd/core: %s must be a whole positive number", name)
	}
	return time.Duration(n) * unit, nil
}

// loadCustodySettings reads the settings strictly: every one is required and none has a default. Nothing set is errCustodyUnset; some set is an error that names the missing ones; one invalid is an
// error that names it and never its value; a rotation interval above the ceiling is refused, because a key would reach the ceiling before it was rotated.
func loadCustodySettings(env Env) (custodySettings, error) {
	names := []string{EnvCustodyIdentities, EnvCustodyRotationDays, EnvCustodyKeyCeilingDays, EnvCustodyAnchorIntervalS, EnvCustodyAnchorToleranceS, EnvCustodyStatusTimeoutMS}
	var missing []string
	for _, n := range names {
		if env.Getenv(n) == "" {
			missing = append(missing, n)
		}
	}
	switch {
	case len(missing) == len(names):
		return custodySettings{}, errCustodyUnset
	case len(missing) > 0:
		return custodySettings{}, fmt.Errorf("cmd/core: the key-custody settings are given in part; missing: %s", strings.Join(missing, ", "))
	}
	var s custodySettings
	var err error
	seen := map[string]bool{}
	for _, id := range strings.Split(env.Getenv(EnvCustodyIdentities), ",") {
		if !custodyIdentityRe.MatchString(id) || seen[id] {
			return custodySettings{}, fmt.Errorf("cmd/core: %s must be distinct signing identities, comma separated", EnvCustodyIdentities)
		}
		seen[id] = true
		s.Identities = append(s.Identities, id)
	}
	day := 24 * time.Hour
	for _, f := range []struct {
		name string
		unit time.Duration
		to   *time.Duration
	}{{EnvCustodyRotationDays, day, &s.Rotation}, {EnvCustodyKeyCeilingDays, day, &s.KeyCeiling}, {EnvCustodyAnchorIntervalS, time.Second, &s.AnchorInterval},
		{EnvCustodyAnchorToleranceS, time.Second, &s.AnchorTolerance}, {EnvCustodyStatusTimeoutMS, time.Millisecond, &s.StatusTimeout}} {
		if *f.to, err = custodyWhole(env, f.name, f.unit); err != nil {
			return custodySettings{}, err
		}
	}
	if s.Rotation > s.KeyCeiling {
		return custodySettings{}, fmt.Errorf("cmd/core: %s must not exceed %s", EnvCustodyRotationDays, EnvCustodyKeyCeilingDays)
	}
	return s, nil
}

// signingKeyCreatedIn is when the newest ACTIVE key of an identity was registered, read from signing_key on the caller's transaction (migration 0013 grants SELECT to the Trust login). No active key, and
// a read that fails, are no rotation in force (the check treats both as a lapse). The table holds public keys only.
func signingKeyCreatedIn(ctx context.Context, tx pgx.Tx, identity string) (time.Time, bool, error) {
	var created time.Time
	err := tx.QueryRow(ctx, `SELECT registered_at FROM signing_key WHERE identity = $1 AND status = 'ACTIVE' ORDER BY version DESC LIMIT 1`, identity).Scan(&created)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("cmd/core: the creation of the newest key of an identity could not be read: %w", err)
	}
	return created.UTC(), true, nil
}

// custodyIn is what the facts are composed from.
type custodyIn struct {
	Env   Env
	Clock clock.Clock
	// Signers is the composed signer of each identity the process holds (a managed signer, or a key file's signer). An identity of the settings with none here is not managed.
	Signers map[string]signer.Signer
}

// custodyFactsOf composes the facts of the check. With no setting at all it returns errCustodyUnset and no facts.
func custodyFactsOf(in custodyIn) (*modegate.KeyCustody, error) {
	s, err := loadCustodySettings(in.Env)
	if err != nil {
		return nil, err
	}
	if in.Clock == nil {
		return nil, errors.New("cmd/core: the key custody needs the clock: it is not configured")
	}
	base := keycustody.Inputs{Identities: s.Identities, Signers: map[string]signer.Signer{}, RotationInterval: s.KeyCeiling, RotationAlertAfter: s.Rotation, AnchorInterval: s.AnchorInterval, AnchorTolerance: s.AnchorTolerance}
	for _, id := range s.Identities {
		if sg, ok := in.Signers[id]; ok && sg != nil {
			base.Signers[id] = sg
		}
	}
	k, err := modegate.NewKeyCustody(modegate.KeyCustodyConfig{Base: base, KeyCreatedIn: signingKeyCreatedIn, Clock: in.Clock, Timeout: s.StatusTimeout})
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the key custody: %w", err)
	}
	return k, nil
}

var custodyKeyIDRe = regexp.MustCompile(`^([a-z][a-z-]*)\.ed25519\.[1-9][0-9]*$`)

// custodySignersOf names the signers the process composed by the identity of their key ID. Trust's is the one this lane holds; the signers of the other powers are added where they are composed
// (Execution, Outcome, the edge): an identity of the settings that has none here is not managed, which keeps a real tenant at ASSISTED.
func custodySignersOf(composed ...signer.Signer) map[string]signer.Signer {
	out := map[string]signer.Signer{}
	for _, s := range composed {
		if isNilValue(s) {
			continue
		}
		if m := custodyKeyIDRe.FindStringSubmatch(s.KeyID()); m != nil {
			out[m[1]] = s
		}
	}
	return out
}

// custodyAlertsIn is what the alert of a lapse is written with: the Trust logins, the Trust appender, a deadline for the write and the log of a write that failed.
type custodyAlertsIn struct {
	Begin    trustport.TxBeginner
	Appender *chain.Appender
	Timeout  time.Duration
	Log      *slog.Logger
}

// custodyAlerts is modegate.LapseAlerter: one OPS_ALERT_RAISED on the tenant's own chain, signed as Trust, that names the missing part and no value (AGENT-13). It writes in a transaction of its own,
// as the hold of a stored GOVERNED does: the gate runs before the decision's first write, so no chain lock is held, and the alert stands whether or not the decision commits. A write that fails is
// logged and never silent; the grant is already lowered to ASSISTED, which is the safe side, so the failure does not raise anything.
type custodyAlerts struct {
	in  custodyAlertsIn
	due *rotationDueDays
}

// rotationDueDays remembers, for each tenant and capability, the UTC day of the last rotation alert that reached the Record, so that a rotation that is due is alerted once and then once for each UTC day while it
// is still due (the Architect's ruling of 31 Dec 2026, item 26), never once for each grant issuance. It is process memory: a restart may repeat one alert, which is harmless; a lost alert is not possible, since a
// write that failed is not remembered.
type rotationDueDays struct {
	mu   sync.Mutex
	last map[string]string
}

var _ modegate.LapseAlerter = custodyAlerts{}

func newCustodyAlerts(in custodyAlertsIn) (custodyAlerts, error) {
	if in.Begin == nil || in.Appender == nil || in.Appender.IDs == nil || in.Timeout <= 0 {
		return custodyAlerts{}, errors.New("cmd/core: the lapse alert needs the Trust logins, the appender and a deadline")
	}
	if in.Log == nil { // a write that fails is never silent: the redacted default log
		in.Log = redactedLog(slog.Default())
	}
	return custodyAlerts{in: in, due: &rotationDueDays{last: map[string]string{}}}, nil
}

// custodyPartName is the name of a missing part. An error that is not a part of the custody is named as unread: its text is never carried.
func custodyPartName(part error) string {
	switch {
	case errors.Is(part, keycustody.ErrNotManaged):
		return "KEYS_NOT_MANAGED"
	case errors.Is(part, keycustody.ErrNoRotation):
		return "NO_ROTATION_IN_FORCE"
	case errors.Is(part, keycustody.ErrNotAnchored):
		return "CHAIN_NOT_ANCHORED"
	}
	return "CUSTODY_UNREAD"
}

// custodyObjectRef is the object of the alert: a reference of the contract's shape (object_ref is <prefix>_<id>) that is the same for every alert about one capability.
func custodyObjectRef(capabilityID string) string {
	sum := sha256.Sum256([]byte(capabilityID))
	return "cust_" + hex.EncodeToString(sum[:16])
}

// CustodyLapsed implements modegate.LapseAlerter.
func (a custodyAlerts) CustodyLapsed(ctx context.Context, tenantID, capabilityID string, part error) {
	if err := a.write(ctx, tenantID, capabilityID, "KEY_CUSTODY_LAPSED", custodyPartName(part), ""); err != nil {
		telemetry.Logger(ctx, a.in.Log).LogAttrs(ctx, slog.LevelError, "the alert of a key-custody lapse could not be put on the Record: the capability is held at ASSISTED all the same",
			slog.String("tenant_id", tenantID), slog.String("capability_id", capabilityID), slog.String("part", custodyPartName(part)), slog.String("error", err.Error()))
	}
}

var _ modegate.RotationAlerter = custodyAlerts{}

// RotationDue implements modegate.RotationAlerter: a key has been in force past the rotation interval (the alert of the Architect's ruling of 31 Dec 2026, item 4). The custody holds, so GOVERNED stands; the
// alert names the capability and the part and no value, and a write that fails is logged, never silent.
func (a custodyAlerts) RotationDue(ctx context.Context, tenantID, capabilityID string) {
	day, key := a.in.Appender.Clock.Now().UTC().Format("2006-01-02"), tenantID+"/"+capabilityID
	if a.due != nil {
		a.due.mu.Lock()
		seen := a.due.last[key] == day
		a.due.mu.Unlock()
		if seen {
			return
		}
	}
	err := a.write(ctx, tenantID, capabilityID, "KEY_ROTATION_DUE", "ROTATION_DUE", day)
	if err != nil && !errors.Is(err, errAlertedToday) {
		telemetry.Logger(ctx, a.in.Log).LogAttrs(ctx, slog.LevelError, "the alert that a key rotation is due could not be put on the Record",
			slog.String("tenant_id", tenantID), slog.String("capability_id", capabilityID), slog.String("error", err.Error()))
		return
	}
	if a.due != nil {
		a.due.mu.Lock()
		a.due.last[key] = day
		a.due.mu.Unlock()
	}
}

// errAlertedToday is a rotation alert that the database already holds for this tenant, capability and UTC day (a process that restarted, or another one): nothing is written again.
var errAlertedToday = errors.New("cmd/core: the rotation alert of this UTC day is already on the Record")

// write appends the alert. With a day, the day is claimed first in the same transaction (rotation_alert_day, 0246): a day that is already claimed writes nothing and returns errAlertedToday, so the
// once-for-each-UTC-day rule holds across restarts and across processes, and a failed append leaves the day unclaimed.
func (a custodyAlerts) write(ctx context.Context, tenantID, capabilityID, alert, part, day string) (err error) {
	ctx, cancel := context.WithTimeout(ctx, a.in.Timeout)
	defer cancel()
	corr, err := a.in.Appender.IDs.ID("corr")
	if err != nil {
		return err
	}
	tx, err := a.in.Begin.Begin(ctx, tenantID)
	if err != nil {
		return fmt.Errorf("cmd/core: no Trust login for the alert: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(context.WithoutCancel(ctx))
		}
	}()
	if day != "" {
		tag, cerr := tx.Exec(ctx, `INSERT INTO rotation_alert_day (tenant_id, capability_id, alert_day) VALUES ($1, $2, $3::date) ON CONFLICT DO NOTHING`, tenantID, capabilityID, day)
		if cerr != nil {
			return fmt.Errorf("cmd/core: the day of the alert could not be claimed: %w", cerr)
		}
		if tag.RowsAffected() == 0 {
			return errAlertedToday
		}
	}
	if _, err = a.in.Appender.Append(ctx, tx, chain.Event{TenantID: tenantID, CorrelationID: corr, WrittenBy: trustRecordIdentity, Actor: trustRecordIdentity, EventType: "OPS_ALERT_RAISED", ObjectRef: custodyObjectRef(capabilityID),
		Payload: map[string]any{"schema_version": "1.0", "alert": alert, "capability_id": capabilityID, "part": part}}); err != nil {
		return fmt.Errorf("cmd/core: the alert could not be appended: %w", err)
	}
	return tx.Commit(ctx)
}
