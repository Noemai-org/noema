package trustport

// RES-02 (REQ-RES-002, INV-20; A642, A677, interim, relayed): the Record side of the freeze row. CONTRADICTION_FREEZE_SET and CONTRADICTION_FREEZE_CLEARED are appended as Trust's own
// events (core-trust), and a target's freeze state is the latest of the two for it, read back through the Record's one read path (record_read_chain_t, as the tenant's own login). Each
// append runs in a transaction of its own: the derived freeze (the classification) still freezes if the SET is lost, and a lost CLEARED leaves the target frozen, so both losses fail closed.
// This file decides nothing; the pure rules are trust/reconcile's.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

const (
	freezeEmitter = "core-trust"
	eventSet      = "CONTRADICTION_FREEZE_SET"
	eventCleared  = "CONTRADICTION_FREEZE_CLEARED"
)

// recordRefRe is the Record's own shape of an object reference (record/chain: `<prefix>_<id>`). A target is a resource reference (`<vertical>.<kind>:<id>`, what a plan step names) and has
// another shape, so the Record cannot hold it as the row's object reference.
var recordRefRe = regexp.MustCompile(`^[a-z]{2,6}_[0-9A-Za-z_]{2,64}$`)

// freezeObjectRef is the object reference of the freeze rows of a target (A783). A target that already has the Record's shape is its own reference; any other, such as a step's resource
// reference, is `frz_` and the first 32 hex digits of the SHA-256 of the target. The same target always gives the same reference, so a step's target string and the target a freeze was
// recorded for meet at one reference; the payload's `target_ref` keeps the target itself and is checked against it on every read (A756), so a collision cannot freeze or clear another target.
func freezeObjectRef(target string) string {
	if recordRefRe.MatchString(target) {
		return target
	}
	sum := sha256.Sum256([]byte(target))
	return "frz_" + hex.EncodeToString(sum[:])[:32]
}

// ErrFreezeConfig is returned by the freeze row when it is not wired.
var ErrFreezeConfig = errors.New("trustport: the freeze row needs a transaction source, a reader and an appender")

// ErrNothingToClear is returned when a clearing is asked for a target whose latest freeze row is not a SET.
var ErrNothingToClear = errors.New("trustport: no recorded freeze to clear")

// classificationContradictory is the sealed reconciliation classification that says the contradiction stands (enums.v1 ReconciliationClassification).
const classificationContradictory = "CONTRADICTORY_STATE"

// ErrClearingDecision is returned when the decision named by a clearing does not exist for the tenant or is not of the kind that lifts a freeze.
var ErrClearingDecision = errors.New("trustport: the decision does not lift a freeze")

// ErrFreezeCause is returned when a freeze is recorded with a cause that is neither CONTRADICTION nor REVERSAL.
var ErrFreezeCause = errors.New("trustport: a freeze row has the cause CONTRADICTION or REVERSAL")

// ErrFreezeCorrelation is returned when a freeze is recorded with no correlation: a clearing is tied to the investigation the SET names.
var ErrFreezeCorrelation = errors.New("trustport: a freeze is recorded with the correlation of its investigation")

// FreezeRowConfig builds a FreezeRow. Begin opens a transaction as the tenant's own Trust login; Reads gives the tenant's Record read login (nil: no reader, the answer is unknown).
type FreezeRowConfig struct {
	Begin    TxBeginner
	Reads    func(tenantID string) chain.Queryer
	Appender *chain.Appender
}

// FreezeRow implements reconcile.FreezeRecorder and reconcile.FreezeReader over the Record.
type FreezeRow struct{ c FreezeRowConfig }

var (
	_ reconcile.FreezeRecorder = (*FreezeRow)(nil)
	_ reconcile.FreezeReader   = (*FreezeRow)(nil)
)

// NewFreezeRow returns a FreezeRow.
func NewFreezeRow(c FreezeRowConfig) *FreezeRow { return &FreezeRow{c: c} }

func (f *FreezeRow) ready() error {
	if f == nil || f.c.Begin == nil || f.c.Reads == nil || f.c.Appender == nil {
		return ErrFreezeConfig
	}
	return nil
}

// RecordedFreeze reads the tenant's chain and returns the state the latest freeze row of the target gives. Any failure is an error, which reconcile.ReadFreeze turns into FreezeUnknown.
func (f *FreezeRow) RecordedFreeze(ctx context.Context, tenantID, target string) (reconcile.RecordedFreeze, error) {
	if err := f.ready(); err != nil {
		return reconcile.FreezeUnknown, err
	}
	q := f.c.Reads(tenantID)
	if q == nil {
		return reconcile.FreezeUnknown, fmt.Errorf("trustport: no Record reader for the tenant")
	}
	rows, err := chain.ReadChain(ctx, q)
	if err != nil {
		return reconcile.FreezeUnknown, fmt.Errorf("trustport: read the freeze row: %w", err)
	}
	v, err := freezeViewOf(rows, target)
	if err != nil {
		return reconcile.FreezeUnknown, err
	}
	return v.State(), nil
}

// payloadCause reads the row's cause: an absent one is CONTRADICTION, a present one must be one of the two causes.
func payloadCause(r chain.Row) (reconcile.FreezeCause, bool) {
	if r.Payload == nil {
		return "", false
	}
	var p struct {
		Cause *string `json:"cause"`
	}
	if err := json.Unmarshal([]byte(*r.Payload), &p); err != nil {
		return "", false
	}
	if p.Cause == nil {
		return reconcile.CauseContradiction, true
	}
	c := reconcile.FreezeCause(*p.Cause)
	return c, c.Valid()
}

// adminEmitter is the identity of the control plane (the ops process): the only writer, besides core-trust, of a freeze clearing (A802).
const adminEmitter = "admin"

// adminActor reports that the clearing's actor is `admin:<certificate name>` with a name (INV-12): the identity is the verified certificate's, never a bare `admin`.
func adminActor(r chain.Row) bool {
	name, ok := strings.CutPrefix(r.Actor, adminEmitter+":")
	return ok && name != ""
}

var errFreezeRow = errors.New("trustport: a freeze row does not name the target it is recorded for")

// payloadNamesTarget reports that the row's payload carries a target_ref equal to the target.
func payloadNamesTarget(r chain.Row, target string) bool {
	if r.Payload == nil {
		return false
	}
	var p struct {
		TargetRef string `json:"target_ref"`
	}
	if err := json.Unmarshal([]byte(*r.Payload), &p); err != nil {
		return false
	}
	return p.TargetRef == target
}

// RecordFreezeSet appends CONTRADICTION_FREEZE_SET for the target.
func (f *FreezeRow) RecordFreezeSet(ctx context.Context, s reconcile.FreezeSet) error {
	if err := f.ready(); err != nil {
		return err
	}
	if s.CorrelationID == "" {
		return ErrFreezeCorrelation // the SET names the investigation it belongs to: a SET that names none is not written
	}
	cause := s.Cause.OrDefault()
	if !cause.Valid() {
		return ErrFreezeCause
	}
	return f.append(ctx, s.TenantID, chain.Event{TenantID: s.TenantID, CorrelationID: s.CorrelationID, WrittenBy: freezeEmitter, Actor: freezeEmitter, EventType: eventSet, ObjectRef: freezeObjectRef(s.Target),
		Payload: map[string]any{"target_ref": s.Target, "cause": string(cause), "ruleset_id": s.RulesetID, "rule_id": s.RuleID, "evidence": s.Evidence, "labels": s.Labels}})
}

// RecordFreezeCleared appends CONTRADICTION_FREEZE_CLEARED for the target when a freeze is recorded for it and the named decision lifts it: an ESCALATE for an escalation, an ALLOW for
// a resolution, of the SAME investigation as the recorded SET (the same correlation) and recorded after it (SR on #1035). The Decision Record has no target member, so the link is the
// correlation and the order on the chain. Two clearings at once are serialised on the target by a transaction-scoped advisory lock, so one CLEARED is written and the other reads the
// clearing and is refused.
func (f *FreezeRow) RecordFreezeCleared(ctx context.Context, c reconcile.FreezeLift) error {
	if err := f.ready(); err != nil {
		return err
	}
	if c.By != reconcile.ClearedByEscalation && c.By != reconcile.ClearedByResolution {
		return ErrClearingDecision // Trust lifts a freeze only by its own recorded escalation or resolution; an operator's clearing is written by `admin` through the operator route (A802, BD-05, AGENT-22)
	}
	tx, err := f.c.Begin.Begin(ctx, c.TenantID)
	if err != nil {
		return fmt.Errorf("trustport: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, c.TenantID+"/freeze/"+c.Target); err != nil {
		return fmt.Errorf("trustport: lock the freeze row: %w", err)
	}
	q := f.c.Reads(c.TenantID)
	if q == nil {
		return fmt.Errorf("trustport: no Record reader for the tenant")
	}
	rows, err := chain.ReadChain(ctx, q)
	if err != nil {
		return fmt.Errorf("trustport: read the freeze row: %w", err)
	}
	v, err := freezeViewOf(rows, c.Target)
	if err != nil {
		return err
	}
	if len(v.open) == 0 {
		return ErrNothingToClear
	}
	set, ok := v.Open(reconcile.CauseContradiction)
	if !ok {
		return ErrClearingDecision // only a compensation freeze is open: it is never lifted by a Trust escalation or resolution (A794); only an operator-resolved decision lifts it, written by `admin` (A802)
	}
	if !decisionFollows(rows, set, c.DecisionID) {
		return ErrClearingDecision
	}
	var outcome, correlation, classification string
	err = tx.QueryRow(ctx, `SELECT d.outcome, d.json ->> 'correlation_id', COALESCE(s.reconciliation_classification, '')
		FROM decision_record d
		LEFT JOIN context_snapshot s ON s.tenant_id = d.tenant_id AND s.snapshot_id = d.json ->> 'evidence_snapshot_id'
		WHERE d.tenant_id = $1 AND d.decision_id = $2`, c.TenantID, c.DecisionID).Scan(&outcome, &correlation, &classification)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrClearingDecision
	}
	if err != nil {
		return fmt.Errorf("trustport: read the decision: %w", err)
	}
	switch c.By {
	case reconcile.ClearedByEscalation:
		if outcome != "ESCALATE" {
			return ErrClearingDecision
		}
	case reconcile.ClearedByResolution:
		// An ALLOW resolves the contradiction only when the snapshot it rests on is sealed and no longer says the contradiction stands: a missing or unreadable snapshot is not proof
		// (fail closed), and an ALLOW of the same investigation under the freeze (an allow-listed case write) is not a resolution (SR on #1035, condition 1).
		if outcome != "ALLOW" || classification == "" || classification == classificationContradictory {
			return ErrClearingDecision
		}
	default:
		return ErrClearingDecision // a lift that skipped NewFreezeCleared and names neither kind lifts nothing (Codex on #1035)
	}
	if _, err := f.c.Appender.Append(ctx, tx, chain.Event{TenantID: c.TenantID, CorrelationID: correlation, WrittenBy: freezeEmitter, Actor: freezeEmitter, EventType: eventCleared, ObjectRef: freezeObjectRef(c.Target),
		Payload: map[string]any{"target_ref": c.Target, "cause": string(reconcile.CauseContradiction), "freeze_event_id": set.EventID, "cleared_by": string(c.By), "decision_id": c.DecisionID}}); err != nil {
		return fmt.Errorf("trustport: append %s: %w", eventCleared, err)
	}
	return tx.Commit(ctx)
}

// decisionFollows reports that the Record holds a DECISION_MADE for the decision, after the SET and of the SET's own correlation.
func decisionFollows(rows []chain.Row, set chain.Row, decisionID string) bool {
	for _, r := range rows {
		if r.EventType != "DECISION_MADE" || r.Seq <= set.Seq || r.CorrelationID != set.CorrelationID || r.Payload == nil {
			continue
		}
		var p struct {
			DecisionID string `json:"decision_id"`
		}
		if json.Unmarshal([]byte(*r.Payload), &p) == nil && p.DecisionID == decisionID {
			return true
		}
	}
	return false
}

func (f *FreezeRow) append(ctx context.Context, tenantID string, ev chain.Event) error {
	tx, err := f.c.Begin.Begin(ctx, tenantID)
	if err != nil {
		return fmt.Errorf("trustport: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := f.c.Appender.Append(ctx, tx, ev); err != nil {
		return fmt.Errorf("trustport: append %s: %w", ev.EventType, err)
	}
	return tx.Commit(ctx)
}

// freezeSet is one SET row that no clearing has lifted, with its cause.
type freezeSet struct {
	row   chain.Row
	cause reconcile.FreezeCause
}

// freezeView is every freeze row of one target read as the union of its open SET rows (A831): a later contradiction freeze never masks an uncleared compensation freeze, and clearing a
// contradiction never clears a compensation.
type freezeView struct {
	open []freezeSet
	seen bool
}

// freezeViewOf reads the target's freeze rows. A row that does not name the target it is recorded for, and a row with an unknown cause, is an error (the answer is then unknown, which is
// frozen). A CLEARED row that names a SET row (`freeze_event_id`) lifts that SET and every earlier open SET of its cause; one that names none (a row written before the member existed)
// lifts every open SET of its cause, and a row with no cause is a contradiction.
func freezeViewOf(rows []chain.Row, target string) (freezeView, error) {
	var v freezeView
	ref := freezeObjectRef(target)
	for _, r := range rows {
		if r.EventType != eventSet && r.EventType != eventCleared {
			continue
		}
		if r.EventType == eventCleared && r.WrittenBy == adminEmitter {
			// A802, A831: every clearing the control plane wrote goes through the admin rules, whatever object reference it carries. It names the freeze row it clears, not the target, and
			// lifts it only when that row is an open SET of this target with cause REVERSAL and the actor is `admin:<certificate name>`; otherwise it clears nothing.
			if adminActor(r) {
				v.liftNamed(r)
			}
			continue
		}
		if r.WrittenBy != freezeEmitter { // A831: a freeze row counts only from the Trust emitter (or, for a clearing, `admin` above); any other writer's row is not read
			continue
		}
		if r.ObjectRef != ref {
			continue
		}
		if !payloadNamesTarget(r, target) {
			return freezeView{}, errFreezeRow
		}
		c, ok := payloadCause(r)
		if !ok {
			return freezeView{}, errFreezeRow
		}
		v.seen = true
		if r.EventType == eventSet {
			v.open = append(v.open, freezeSet{row: r, cause: c})
			continue
		}
		named := payloadFreezeEventID(r)
		kept := v.open[:0:0]
		cut := int64(-1) // the Seq of the SET a clearing names: it lifts that SET and every earlier open SET of the same cause
		if named != "" {
			for _, o := range v.open {
				if o.row.EventID == named {
					cut, c = o.row.Seq, o.cause
				}
			}
		}
		for _, o := range v.open {
			lifted := o.cause == c && (named == "" || (cut >= 0 && o.row.Seq <= cut))
			if !lifted {
				kept = append(kept, o)
			}
		}
		v.open = kept
	}
	return v, nil
}

// liftNamed applies an admin clearing: it lifts the open REVERSAL SET the row names, and every earlier open REVERSAL SET, and nothing else.
func (v *freezeView) liftNamed(r chain.Row) {
	named := payloadFreezeEventID(r)
	if named == "" {
		return
	}
	cut := int64(-1)
	for _, o := range v.open {
		if o.row.EventID == named && o.cause == reconcile.CauseCompensation {
			cut = o.row.Seq
		}
	}
	if cut < 0 {
		return
	}
	kept := v.open[:0:0]
	for _, o := range v.open {
		if !(o.cause == reconcile.CauseCompensation && o.row.Seq <= cut) {
			kept = append(kept, o)
		}
	}
	v.open = kept
}

// payloadFreezeEventID reads the SET row a clearing names, empty when it names none.
func payloadFreezeEventID(r chain.Row) string {
	if r.Payload == nil {
		return ""
	}
	var p struct {
		FreezeEventID string `json:"freeze_event_id"`
	}
	if json.Unmarshal([]byte(*r.Payload), &p) != nil {
		return ""
	}
	return p.FreezeEventID
}

// State is the recorded state of the union: compensated while a compensation's SET is open, recorded while any other is, cleared when rows exist and none is open, none when no row exists.
func (v freezeView) State() reconcile.RecordedFreeze {
	_, compensated := v.Open(reconcile.CauseCompensation)
	switch {
	case compensated:
		return reconcile.FreezeCompensated
	case len(v.open) > 0:
		return reconcile.FreezeRecorded
	case v.seen:
		return reconcile.FreezeCleared
	}
	return reconcile.FreezeNone
}

// Open returns the latest open SET of a cause.
func (v freezeView) Open(cause reconcile.FreezeCause) (chain.Row, bool) {
	for i := len(v.open) - 1; i >= 0; i-- {
		if v.open[i].cause == cause {
			return v.open[i].row, true
		}
	}
	return chain.Row{}, false
}
