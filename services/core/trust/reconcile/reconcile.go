package reconcile

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
)

// The causes a refusal of an evidence set can be told apart by, so a caller can name one without printing the evidence (A1310).
var (
	ErrUnknownEntity = errors.New("reconcile: an evidence item names an entity the rule set does not declare")
	ErrRepeatedID    = errors.New("reconcile: an evidence id is empty or repeated")
	ErrUndeclared    = errors.New("reconcile: an evidence item carries a field its entity does not declare")
	ErrRuleEval      = errors.New("reconcile: a rule could not be evaluated")
)

type rowRef struct {
	id  string
	row predicate.Row
}

// Reconcile classifies an evidence set. It is pure: the same evidence, rule set and now give the same Result, whatever
// the order of the evidence. It returns an error only for a malformed evidence set or a rule that cannot be evaluated
// (a KNOWN item missing a field the rule reads); the caller treats an error as UNKNOWN and fails closed.
func Reconcile(rs *RuleSet, evidence []Evidence, now int64) (Result, error) {
	items := append([]Evidence(nil), evidence...)
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	byEntity, unavailable, err := rs.index(items)
	if err != nil {
		return Result{}, err
	}
	all := rs.findContradictions(byEntity, now)
	contradictions, waiting := splitByWindow(all, now)
	env := predicate.Env{Now: now, Variables: map[string]predicate.Value{}, Entities: map[string][]predicate.Row{}}
	for entity, refs := range byEntity {
		for _, r := range refs {
			env.Entities[entity] = append(env.Entities[entity], r.row)
		}
	}
	// The rules see every disagreement as soon as one is outside its window: a rule that guards against a contradiction (a compensation that stands unless the pack's own conflict condition holds) must not
	// give a verdict because the pair it guards against is still inside its window while another pair has expired. Only when every disagreement is inside its window are they all set aside.
	visible := contradictions
	if len(contradictions) > 0 {
		visible = all
	}
	for _, c := range visible {
		env.Entities[entityContradiction] = append(env.Entities[entityContradiction],
			predicate.Row{"label": predicate.Ref(c.Label), "a": predicate.Ref(c.A), "b": predicate.Ref(c.B)})
	}
	env.Entities[entityDuplicate] = rs.findDuplicates(byEntity)
	for _, u := range unavailable {
		env.Entities[entityUnavailable] = append(env.Entities[entityUnavailable], u.row)
	}
	matched, ruled := rs.fallback, false
	for _, r := range rs.rules {
		ok, err := r.prog.EvalBool(env)
		if err != nil {
			return Result{}, fmt.Errorf("rule %s: %w: %w", r.id, ErrRuleEval, err)
		}
		if ok {
			matched, ruled = r, true
			break
		}
	}
	var wait *Wait
	var waitingFor []string
	if len(contradictions) == 0 && len(waiting) > 0 {
		// Every disagreement is inside its window (A642): the answer waits, and it is never a verdict. No rule may speak while evidence disagrees: a terminal one would end the
		// question about the effect, and a settled-looking one (a pending completion) would let the Trust intake go on. The result is always INSUFFICIENT_EVIDENCE, which the intake
		// never lets go on (A659).
		wait, waitingFor = waitOf(waiting), pairIDs(waiting)
		matched = rs.fallback
	} else if len(all) == 0 && !ruled {
		wait, waitingFor = rs.pendingWait(items, now)
	}
	stoppedBy := contradicted(items)
	if saysTheStateIsOpen(matched.classification) {
		stoppedBy = nil
	} else if len(stoppedBy) > 0 {
		matched = rs.fallback
	}
	contributing := rs.contributing(matched, items, byEntity, contradictions, unavailable)
	if len(stoppedBy) > 0 {
		contributing = stoppedBy
	}
	until := validUntil(items, contributing, now)
	if wait != nil {
		contributing = union(contributing, waitingFor)
		until = validUntil(items, contributing, now)
		if wait.Until < until {
			until = wait.Until
		}
	}
	return Result{Classification: matched.classification, RuleID: matched.id, Contributing: contributing,
		Contradictions: contradictions, InWindow: waiting, ValidUntil: until, Wait: wait}, nil
}

// splitByWindow separates the disagreements outside any window (including those with no window: fail closed) from those still inside theirs. A
// disagreement is inside its window while now is before its deadline; at the deadline it is a contradiction.
func splitByWindow(all []Contradiction, now int64) (open, waiting []Contradiction) {
	for _, c := range all {
		if c.Deadline > 0 && now < c.Deadline {
			waiting = append(waiting, c)
		} else {
			open = append(open, c)
		}
	}
	return open, waiting
}

func waitOf(waiting []Contradiction) *Wait {
	w := &Wait{Until: waiting[0].Deadline}
	for _, c := range waiting {
		if c.Deadline < w.Until {
			w.Until = c.Deadline
		}
		w.Labels = append(w.Labels, c.Label)
	}
	sort.Strings(w.Labels)
	return w
}

func pairIDs(waiting []Contradiction) []string {
	var out []string
	for _, c := range waiting {
		out = append(out, c.A, c.B)
	}
	return out
}

// union is the ids of both lists, each once, sorted.
func union(a, b []string) []string {
	out := append(append([]string(nil), a...), b...)
	sort.Strings(out)
	return slices.Compact(out)
}

func (rs *RuleSet) index(items []Evidence) (map[string][]rowRef, []rowRef, error) {
	byEntity := map[string][]rowRef{}
	var unavailable []rowRef
	seen := map[string]bool{}
	for _, it := range items {
		fields, ok := rs.scope.Entities[it.Entity]
		if !ok || it.Entity == entityContradiction || it.Entity == entityDuplicate || it.Entity == entityUnavailable {
			return nil, nil, fmt.Errorf("evidence %s: %w (%q)", it.ID, ErrUnknownEntity, it.Entity)
		}
		if seen[it.ID] || it.ID == "" {
			return nil, nil, fmt.Errorf("evidence id %q: %w", it.ID, ErrRepeatedID)
		}
		seen[it.ID] = true
		row := predicate.Row{"status": predicate.Enum(string(it.Status)), "source": predicate.Ref(it.Source),
			"evidence_id": predicate.Ref(it.ID), "effective_at": predicate.Time(it.EffectiveAt), "required": predicate.Bool(it.Required)}
		for name, v := range it.Fields {
			if _, declared := fields[name]; !declared {
				return nil, nil, fmt.Errorf("evidence %s: entity %s: %w (%q)", it.ID, it.Entity, ErrUndeclared, name)
			}
			row[name] = v
		}
		byEntity[it.Entity] = append(byEntity[it.Entity], rowRef{it.ID, row})
		if it.Status == Unavailable {
			unavailable = append(unavailable, rowRef{it.ID, predicate.Row{"entity": predicate.Ref(it.Entity),
				"required": predicate.Bool(it.Required), "evidence_id": predicate.Ref(it.ID)}})
		}
	}
	return byEntity, unavailable, nil
}

func isKnown(r rowRef) bool { return r.row["status"].S == string(Known) }

func matches(r rowRef, f factRef) bool { return isKnown(r) && r.row[f.Field].S == f.Value }

func anyMatch(refs []rowRef, f factRef) bool {
	for _, r := range refs {
		if matches(r, f) {
			return true
		}
	}
	return false
}

func (rs *RuleSet) findContradictions(byEntity map[string][]rowRef, now int64) []Contradiction {
	var out []Contradiction
	for _, sv := range rs.single {
		rows := byEntity[sv.Entity]
		for i := range rows {
			for j := i + 1; j < len(rows); j++ {
				a, b := rows[i], rows[j]
				if isKnown(a) && isKnown(b) && a.row[sv.Field] != b.row[sv.Field] {
					out = append(out, Contradiction{Label: "conflict:" + sv.Entity, A: a.id, B: b.id, Deadline: deadlineOf(a, b, sv.ConvergenceWindowSeconds, now)})
				}
			}
		}
	}
	for _, m := range rs.incompatible {
		if m.Unless != nil && anyMatch(byEntity[m.Unless.Entity], *m.Unless) {
			continue
		}
		for _, a := range byEntity[m.A.Entity] {
			for _, b := range byEntity[m.B.Entity] {
				if matches(a, m.A) && matches(b, m.B) {
					out = append(out, Contradiction{Label: m.Label, A: a.id, B: b.id, Deadline: deadlineOf(a, b, m.ConvergenceWindowSeconds, now)})
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.Join([]string{out[i].Label, out[i].A, out[i].B}, "\x00") < strings.Join([]string{out[j].Label, out[j].A, out[j].B}, "\x00")
	})
	return out
}

// deadlineOf is the end of a pair's convergence window: the earlier of the two facts' effective times plus the window, so the window never opens
// later than the first fact (the shorter wait is the safer one). A pair with no window has no deadline (0): it is contradictory at once. So is a pair with a fact dated in the
// future (A659, interim, relayed): a forward-dated fact must not buy a wait, and the instant is never clamped to now.
func deadlineOf(a, b rowRef, windowSeconds, now int64) int64 {
	if windowSeconds <= 0 {
		return 0
	}
	t := a.row["effective_at"].I
	if bt := b.row["effective_at"].I; bt < t {
		t = bt
	}
	if a.row["effective_at"].I > now || b.row["effective_at"].I > now {
		return 0
	}
	return t + windowSeconds
}

// findDuplicates clusters matching KNOWN rows that agree on the `same` fields and lie within the window of the
// cluster's earliest row. Rows are taken in (time, id) order, so the answer does not depend on input order.
func (rs *RuleSet) findDuplicates(byEntity map[string][]rowRef) []predicate.Row {
	var out []predicate.Row
	for _, d := range rs.derived {
		groups := map[string][]rowRef{}
		for _, r := range byEntity[d.Entity] {
			if !matches(r, d.Require) {
				continue
			}
			parts := make([]string, 0, len(d.Same))
			for _, f := range d.Same {
				v := r.row[f]
				parts = append(parts, fmt.Sprintf("%d:%s:%d", v.Kind, v.S, v.I))
			}
			key := strings.Join(parts, "|")
			groups[key] = append(groups[key], r)
		}
		keys := make([]string, 0, len(groups))
		for k := range groups {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			g := groups[k]
			sort.Slice(g, func(i, j int) bool {
				ti, tj := g[i].row[d.TimeField].I, g[j].row[d.TimeField].I
				return ti < tj || (ti == tj && g[i].id < g[j].id)
			})
			for start := 0; start < len(g); {
				end := start + 1
				for end < len(g) && g[end].row[d.TimeField].I-g[start].row[d.TimeField].I <= d.WithinSeconds {
					end++
				}
				out = append(out, predicate.Row{"size": predicate.Int(int64(end - start)), "key": predicate.Ref(k)})
				start = end
			}
		}
	}
	return out
}

func (rs *RuleSet) contributing(r rule, items []Evidence, byEntity map[string][]rowRef, cs []Contradiction, unavailable []rowRef) []string {
	set := map[string]bool{}
	for _, u := range r.uses {
		switch u {
		case entityContradiction:
			for _, c := range cs {
				set[c.A], set[c.B] = true, true
			}
		case entityUnavailable:
			for _, x := range unavailable {
				if x.row["required"].B {
					set[x.id] = true
				}
			}
		case entityDuplicate:
			for _, ref := range byEntity[rs.derived[0].Entity] {
				if matches(ref, rs.derived[0].Require) {
					set[ref.id] = true
				}
			}
		default:
			for _, ref := range byEntity[u] {
				if isKnown(ref) {
					set[ref.id] = true
				}
			}
		}
	}
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// validUntil is the earliest effective expiry among the contributing evidence (REQ-RES-001). With no contributing
// evidence the answer is not reusable, so it expires now.
func validUntil(items []Evidence, contributing []string, now int64) int64 {
	expiry := map[string]int64{}
	for _, it := range items {
		expiry[it.ID] = it.ExpiresAt
	}
	until := now
	for i, id := range contributing {
		if i == 0 || expiry[id] < until {
			until = expiry[id]
		}
	}
	return until
}
