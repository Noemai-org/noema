package agentkeys

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// The synchronous reload of OD-P-228 (BEN-39 P4; A1490 D13; A1507; A1509 as amended; A1556; Founder-approved, relayed). Each served tenant's list is read
// on the request path at every check point, with no timer and no mtime test: the bytes are read through the size cap, hashed, and compared with the digest
// of the state the tenant holds; they are parsed only when the digest differs, so a same-second replacement of equal size is still seen. The state is
// VALID(list) or INVALID(reason), held behind one atomic pointer and swapped whole. The previous list is never a fallback (point 2), a return to VALID
// never clears a brake (the brake is not here), and revocation is the absence of an entry.

// State is a list's state: one value of record-event.v6's AgentKeyListState.
type State string

const (
	StateValid   State = "VALID"
	StateInvalid State = "INVALID"
)

// Change is one transition of one tenant's list: the payload of AGENT_KEY_LIST_STATE_CHANGED (record-event.v6). From is "" for the first state the process
// holds. A VALID state names its digest and generation; an INVALID one names its reason and no digest of the refused bytes.
type Change struct {
	Tenant     string
	From       State
	To         State
	Digest     string
	Generation int64
	Reason     Reason
}

// ChangeRecorder appends AGENT_KEY_LIST_STATE_CHANGED (point 5). Only the check that wins a transition calls it.
type ChangeRecorder interface {
	RecordKeyListChange(ctx context.Context, c Change) error
}

// ErrRecordFirst refuses a list that parsed and validated but whose transition event could not be appended: a list becomes VALID only after its event is in
// the Record (Record first), and the earlier list is not used meanwhile (no stale fallback). It is a refusal like an INVALID list; the agent sees the same
// coarse class.
var ErrRecordFirst = errors.New("agentkeys: the key list's transition event could not be recorded; the list is not used")

// state is what a tenant holds. Exactly one of list and err is set.
type state struct {
	list *List
	err  error
	// seen is the digest of the bytes that produced an INVALID state, or "" when there were none (missing, unreadable, too large): the same bytes seen again
	// make no second event (one event per change, point 5).
	seen string
	// reason is the INVALID state's reason; reasonRecordFirst marks the internal state of ErrRecordFirst.
	reason Reason
	// recorded is, for a held-back state, the state the Record last holds ("" when it holds none), so the event that finally goes in names it as from_state.
	recorded State
}

func (s *state) name() State {
	if s == nil {
		return ""
	}
	if s.list != nil {
		return StateValid
	}
	return StateInvalid
}

// reasonRecordFirst is internal: a list held back because its event could not be appended. It is never written to the Record (it is not a contract reason).
const reasonRecordFirst Reason = "RECORD_FIRST"

type tenantSlot struct {
	path string
	cur  atomic.Pointer[state]
	mu   sync.Mutex // serialises transitions only; the unchanged path takes no lock
	// highest is the highest generation this process has held VALID for the tenant (A1556: monotonic). Guarded by mu.
	highest int64
	// lastDigest and lastGeneration name the last VALID list (held, or seeded from the Record), so the identical bytes restored after a fault or a restart are
	// accepted at that generation and no other bytes are. Guarded by mu.
	lastDigest     string
	lastGeneration int64
}

// Reloader is the OD-P-228 KeySource. It holds no list it has not read on the request path.
type Reloader struct {
	bounds  Bounds
	rec     ChangeRecorder
	tenants map[string]*tenantSlot
	metrics *Metrics
}

// NewReloader serves <dir>/<tenant>.json for each tenant. It reads nothing at construction: the first check of a tenant is its first load. Every argument is
// required.
func NewReloader(dir string, tenants []string, b Bounds, rec ChangeRecorder) (*Reloader, error) {
	if dir == "" || len(tenants) == 0 || rec == nil {
		return nil, errors.New("agentkeys: a directory, tenants and a change recorder are required")
	}
	if !b.set() {
		return nil, ErrBoundsUnset
	}
	r := &Reloader{bounds: b, rec: rec, tenants: make(map[string]*tenantSlot, len(tenants)), metrics: newMetrics()}
	for _, t := range tenants {
		if !tenantRe.MatchString(t) {
			return nil, errors.New("agentkeys: a served tenant is not a tenant id")
		}
		if _, dup := r.tenants[t]; dup {
			return nil, errors.New("agentkeys: a tenant is served twice")
		}
		r.tenants[t] = &tenantSlot{path: filepath.Join(dir, t+".json")}
	}
	return r, nil
}

// Metrics returns the reloader's in-process metrics (PERD 44.1; the core has no registry or exporter yet, A722).
func (r *Reloader) Metrics() *Metrics { return r.metrics }

// Recorded is a tenant's last VALID state as the Record holds it: the generation and the digest of AGENT_KEY_LIST_STATE_CHANGED (record-event.v6).
type Recorded struct {
	Generation int64
	Digest     string
}

// Seed restores, before the first check, the last VALID state the Record holds for a tenant (A1674; A1556): its generation becomes the floor and its digest the
// one set of bytes accepted at that generation, so the unchanged file is served after a restart and nothing else at or below it is. It may only raise the floor.
func (r *Reloader) Seed(tenant string, rec Recorded) error {
	s, ok := r.tenants[tenant]
	if !ok {
		return ErrUnknownTenant
	}
	if rec.Generation < 1 || !digestRe.MatchString(rec.Digest) {
		return errors.New("agentkeys: a seed names a positive generation and a digest")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.cur.Load() != nil:
		return ErrSeedAfterCheck
	case rec.Generation == s.highest && rec.Digest != s.lastDigest:
		return errors.New("agentkeys: a second digest at the seeded generation")
	case rec.Generation > s.highest:
		s.highest, s.lastDigest, s.lastGeneration = rec.Generation, rec.Digest, rec.Generation
	}
	return nil
}

// ErrSeedAfterCheck refuses a seed once the tenant holds a state: the held state is already the floor, and the spend's check relies on the held VALID list
// being the highest generation (DelegationStatus).
var ErrSeedAfterCheck = errors.New("agentkeys: a seed comes before the first check")

// Current is the synchronous check (point 1): it returns the tenant's VALID list as the file holds it now, or the error of its INVALID state.
func (r *Reloader) Current(ctx context.Context, tenant string) (*List, error) {
	s, ok := r.tenants[tenant]
	if !ok {
		return nil, ErrUnknownTenant
	}
	raw, readErr := readLimited(s.path, r.bounds.FileSizeCap)
	digest := ""
	if readErr == nil {
		digest = crypto.Hash(raw)
	}
	if cur := s.cur.Load(); unchanged(cur, digest, readErr) {
		return cur.list, cur.err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// Read again under the lock: bytes read before it may be older than the state another check installed meanwhile, and an older list must never be judged
	// against a newer one's generation (a spurious GENERATION_NOT_HIGHER) or installed over it.
	raw, readErr = readLimited(s.path, r.bounds.FileSizeCap)
	digest = ""
	if readErr == nil {
		digest = crypto.Hash(raw)
	}
	cur := s.cur.Load()
	if unchanged(cur, digest, readErr) { // another check won this transition while this one waited
		return cur.list, cur.err
	}
	next := r.next(s, raw, digest, readErr)
	return r.transition(ctx, tenant, s, cur, next)
}

// unchanged is true when the bytes read are the ones the held state came from: the same VALID digest, the same refused bytes, or the same read failure.
func unchanged(cur *state, digest string, readErr error) bool {
	if cur == nil || cur.reason == reasonRecordFirst {
		return false
	}
	if readErr != nil {
		var ie *InvalidError
		return cur.list == nil && errors.As(readErr, &ie) && ie.Reason == cur.reason && cur.seen == ""
	}
	if cur.list != nil {
		return cur.list.Digest() == digest
	}
	return cur.seen == digest
}

// next is the state the bytes give, before any event: VALID only for a list that parses, validates and has a generation above the highest held (or the very
// bytes of the last VALID list).
func (r *Reloader) next(s *tenantSlot, raw []byte, digest string, readErr error) *state {
	if readErr != nil {
		return invalidState(readErr, "")
	}
	l, err := Parse(raw, tenantOf(s), r.bounds)
	if err != nil {
		return invalidState(err, digest)
	}
	if (digest != s.lastDigest || l.Generation() != s.lastGeneration) && l.Generation() <= s.highest {
		return &state{err: invalid(ReasonGenerationNotHigher), reason: ReasonGenerationNotHigher, seen: digest}
	}
	return &state{list: l}
}

func invalidState(err error, seen string) *state {
	var ie *InvalidError
	if !errors.As(err, &ie) {
		ie = &InvalidError{Reason: ReasonUnreadable}
	}
	return &state{err: ie, reason: ie.Reason, seen: seen}
}

// tenantOf recovers the tenant from its file name; the name was built from a checked tenant id.
func tenantOf(s *tenantSlot) string {
	base := filepath.Base(s.path)
	return base[:len(base)-len(".json")]
}

// transition swaps the state and appends its event. To VALID: Record first; if the append fails the list is held back (ErrRecordFirst) and the earlier list
// is not used. To INVALID: the swap stands whatever the append does (fail closed), and a failed append is an alert.
func (r *Reloader) transition(ctx context.Context, tenant string, s *tenantSlot, cur, next *state) (*List, error) {
	from := cur.name()
	if cur != nil && cur.reason == reasonRecordFirst {
		from = cur.recorded // the Record's last state: the held-back transition was never written
	}
	ch := Change{Tenant: tenant, From: from, To: next.name()}
	if next.list != nil {
		ch.Digest, ch.Generation = next.list.Digest(), next.list.Generation()
		if err := r.rec.RecordKeyListChange(ctx, ch); err != nil {
			held := &state{err: ErrRecordFirst, reason: reasonRecordFirst, recorded: from}
			s.cur.Store(held)
			r.metrics.recordFailed()
			slog.Error("agent key list transition not recorded; the list is not used", "to_state", string(StateValid), "generation", ch.Generation)
			return nil, ErrRecordFirst
		}
		s.cur.Store(next)
		if g := next.list.Generation(); g > s.highest {
			s.highest = g
		}
		s.lastDigest, s.lastGeneration = next.list.Digest(), next.list.Generation()
		r.metrics.transitioned(from, StateValid, "")
		slog.Info("agent key list state changed", "from_state", string(from), "to_state", string(StateValid), "generation", ch.Generation)
		return next.list, nil
	}
	s.cur.Store(next)
	if cur != nil && cur.list == nil && cur.reason == next.reason {
		return nil, next.err // the refused bytes changed but the reason did not: still one INVALID state; no second event
	}
	ch.Reason = next.reason
	r.metrics.transitioned(from, StateInvalid, next.reason)
	slog.Warn("agent key list state changed", "from_state", string(from), "to_state", string(StateInvalid), "reason", string(next.reason))
	if err := r.rec.RecordKeyListChange(ctx, ch); err != nil {
		r.metrics.recordFailed()
		slog.Error("agent key list transition to INVALID not recorded; the refusal stands", "reason", string(next.reason))
	}
	return nil, next.err
}

// DelegationStatus is the check at the E8 spend, immediately before the commit (A1509 as amended; A1513, S4). It runs inside the spend transaction, which
// holds the Record's chain head, so it has no side effect (A1674, SR B1): it appends nothing and takes no transition lock. It answers from the recorded VALID
// list the tenant holds and the file as it is now. listValid is false when no recorded VALID list is held (never loaded, INVALID or held back), or when the file
// changed to bytes that are unreadable, invalid or not higher than the held generation. authorized is true only when the delegation is in the held list, is principalID's (A1831) and,
// when the file changed, in the new list too: an unrecorded list can revoke at the spend but never authorise alone (Record first). The transition itself is
// recorded by the next check outside the transaction (Settle).
func (r *Reloader) DelegationStatus(_ context.Context, tenant, delegationRef, principalID, capability string, now time.Time) (listValid, authorized bool) {
	s, ok := r.tenants[tenant]
	if !ok {
		return false, false
	}
	cur := s.cur.Load()
	if cur == nil || cur.list == nil {
		return false, false
	}
	raw, err := readLimited(s.path, r.bounds.FileSizeCap)
	if err != nil {
		return false, false
	}
	if crypto.Hash(raw) == cur.list.Digest() {
		return true, authorizesFor(cur.list, delegationRef, principalID, capability, now)
	}
	// The held VALID list is the highest generation this process holds (a seed comes before the first check), so other bytes must be higher.
	l, err := Parse(raw, tenantOf(s), r.bounds)
	if err != nil || l.Generation() <= cur.list.Generation() {
		return false, false
	}
	return true, authorizesFor(cur.list, delegationRef, principalID, capability, now) && authorizesFor(l, delegationRef, principalID, capability, now)
}

// Settle is the check after the spend transaction has ended: it records the transition the spend's check saw and could not record (A1674, SR B1). Its answer
// is not used; a failure is already counted and logged by the transition.
func (r *Reloader) Settle(ctx context.Context, tenant string) {
	_, _ = r.Current(ctx, tenant)
}

// authorizesFor is the spend's rule (A1831): Authorizes, and the delegation is the grant's own principal's. A grant of another principal, or of none, is never
// authorised on a delegation, whatever its scope.
func authorizesFor(l *List, delegationRef, principalID, capability string, now time.Time) bool {
	d, ok := l.Delegation(delegationRef)
	return ok && principalID != "" && d.PrincipalID == principalID && Authorizes(l, delegationRef, capability, now)
}

// Authorizes is the delegation rule every check point applies to a VALID list: present, unexpired at now, the capability inside its ceiling, and its key present.
func Authorizes(l *List, delegationRef, capability string, now time.Time) bool {
	d, ok := l.Delegation(delegationRef)
	if !ok || !now.Before(d.ExpiresAt) || !d.Covers(capability) {
		return false
	}
	_, keyPresent := l.Key(d.Kid)
	return keyPresent
}

// Metrics are the reloader's counters: noema_agent_key_list_transitions_total by from, to and reason (enum labels), noema_agent_key_list_record_failures_total
// (no label). The state gauge, noema_agent_key_list_state, is the tenants per state, read from the held states by States.
type Metrics struct {
	mu             sync.Mutex
	transitions    map[[3]string]uint64
	recordFailures atomic.Uint64
}

// The metric names (PERD 44.1: noema_<name>_<unit|total>, enum-only labels).
const (
	MetricState          = "noema_agent_key_list_state"
	MetricTransitions    = "noema_agent_key_list_transitions_total"
	MetricRecordFailures = "noema_agent_key_list_record_failures_total"
)

func newMetrics() *Metrics { return &Metrics{transitions: map[[3]string]uint64{}} }

func (m *Metrics) transitioned(from, to State, reason Reason) {
	m.mu.Lock()
	m.transitions[[3]string{string(from), string(to), string(reason)}]++
	m.mu.Unlock()
}

func (m *Metrics) recordFailed() { m.recordFailures.Add(1) }

// Transitions is the count for one label set.
func (m *Metrics) Transitions(from, to State, reason Reason) uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.transitions[[3]string{string(from), string(to), string(reason)}]
}

// RecordFailures is the count of transition events that could not be appended.
func (m *Metrics) RecordFailures() uint64 { return m.recordFailures.Load() }

// States counts the tenants in each state, from what each holds now (a tenant never checked holds none).
func (r *Reloader) States() map[State]int {
	out := map[State]int{}
	for _, s := range r.tenants {
		if n := s.cur.Load().name(); n != "" {
			out[n]++
		}
	}
	return out
}
