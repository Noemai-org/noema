// Package store is the reference target's state: a generic versioned-record service behind the Action Connector contract
// (REQ-ENV-009, REQ-CAP-007). SYNTHETIC. It holds no money, no industry term and no Noema logic. Every operation runs under one lock,
// so a command is applied entirely or not at all (the `atomic` member of describe) and read-your-writes holds.
package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"
)

// The two commands the target accepts. Both are generic: they name no industry.
const (
	CmdSetAttribute    = "ref.cap.set_attribute"
	CmdCorrectOriginal = "ref.cap.correct_original"
)

// Clock is the only source of time (SYNTHETIC; AGENTS section 7).
type Clock interface{ Now() time.Time }

// Effect is what the target holds after a command (contract: Effect).
type Effect struct {
	EffectRef      string `json:"effect_ref"`
	Command        string `json:"command"`
	IdempotencyKey string `json:"idempotency_key"`
}

// Correction is one applied correction of a record (contract: read_state, applied_corrections).
type Correction struct {
	IdempotencyKey string `json:"idempotency_key"`
	EffectRef      string `json:"effect_ref"`
}

// State is the read_state result.
type State struct {
	Facts              map[string]any
	VersionToken       string
	AppliedCorrections []Correction
	AsOf               string
}

// ApplyRequest is the apply request, typed from the contract.
type ApplyRequest struct {
	Command         string         `json:"command"`
	Params          map[string]any `json:"params"`
	IdempotencyKey  string         `json:"idempotency_key"`
	ExpectedVersion string         `json:"expected_version"`
	SlotKey         string         `json:"slot_key"`
}

// ApplyResult is the apply result; the members used depend on Result.
type ApplyResult struct {
	Result   string
	Effect   *Effect
	Existing *Effect
	Code     string
}

// FindResult is the find_effect result.
type FindResult struct {
	Result string
	Effect *Effect
	AsOf   string
}

type record struct {
	facts   map[string]any
	version int
}

type applied struct {
	effect  Effect
	hash    string
	subject string
	slot    string
}

// Store is safe for concurrent use.
type Store struct {
	mu      sync.Mutex
	clock   Clock
	records map[string]*record
	byKey   map[string]*applied
	bySlot  map[string]*applied
	seq     int
}

// New builds a store from seed records (subject id to facts), every record at version 1.
func New(clock Clock, seed map[string]map[string]any) *Store {
	s := &Store{clock: clock, records: map[string]*record{}, byKey: map[string]*applied{}, bySlot: map[string]*applied{}}
	for id, facts := range seed {
		c := map[string]any{}
		for k, v := range facts {
			c[k] = v
		}
		s.records[id] = &record{facts: c, version: 1}
	}
	return s
}

func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

func token(v int) string { return fmt.Sprintf("v%d", v) }

// ReadState returns the subject's facts, version token, corrections and as_of; false when the subject does not exist.
func (s *Store) ReadState(subject string) (State, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.records[subject]
	if !ok {
		return State{}, false
	}
	facts := map[string]any{}
	for k, v := range r.facts {
		facts[k] = v
	}
	corr := []Correction{}
	for _, a := range s.byKey {
		if a.subject == subject {
			corr = append(corr, Correction{IdempotencyKey: a.effect.IdempotencyKey, EffectRef: a.effect.EffectRef})
		}
	}
	sort.Slice(corr, func(i, j int) bool { return corr[i].EffectRef < corr[j].EffectRef })
	return State{Facts: facts, VersionToken: token(r.version), AppliedCorrections: corr, AsOf: stamp(s.clock.Now())}, true
}

// FindEffect answers from the target's own table. The target is synchronous and read-your-writes, so an unknown key is absent
// authoritatively: nothing is in flight (INV-37). It never answers NOT_YET_KNOWN.
func (s *Store) FindEffect(key string) FindResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a, ok := s.byKey[key]; ok {
		e := a.effect
		return FindResult{Result: "FOUND", Effect: &e}
	}
	return FindResult{Result: "ABSENT_AUTHORITATIVE", AsOf: stamp(s.clock.Now())}
}

func hashOf(r ApplyRequest) string {
	b, _ := json.Marshal([]any{r.Command, r.Params, r.SlotKey}) // map keys are sorted by encoding/json
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func refused(code string) ApplyResult { return ApplyResult{Result: "REFUSED", Code: code} }

// Apply runs one command. The order of the checks is the order of the contract's results: a known key first (duplicate or conflict),
// then what the command may touch, then the slot, then the version, and only then the write.
func (s *Store) Apply(r ApplyRequest) ApplyResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := hashOf(r)
	if a, ok := s.byKey[r.IdempotencyKey]; ok {
		if a.hash == h {
			e := a.effect
			return ApplyResult{Result: "DUPLICATE", Existing: &e}
		}
		return refused("IDEMPOTENCY_CONFLICT")
	}
	if r.Command != CmdSetAttribute && r.Command != CmdCorrectOriginal {
		return refused("UNKNOWN_COMMAND")
	}
	subject, _ := r.Params["subject"].(string)
	rec, ok := s.records[subject]
	if !ok {
		return refused("SUBJECT_NOT_FOUND")
	}
	if r.Command == CmdSetAttribute {
		if name, _ := r.Params["name"].(string); name == "" {
			return refused("PARAMETER_MISSING")
		}
		if _, has := r.Params["value"]; !has {
			return refused("PARAMETER_MISSING")
		}
	}
	if _, taken := s.bySlot[r.SlotKey]; taken {
		return refused("REMEDY_SLOT_TAKEN")
	}
	if r.ExpectedVersion != token(rec.version) {
		return ApplyResult{Result: "VERSION_CONFLICT"}
	}
	if r.Command == CmdSetAttribute {
		rec.facts[r.Params["name"].(string)] = r.Params["value"]
	} else {
		rec.facts["corrected"] = true
	}
	rec.version++
	s.seq++
	a := &applied{effect: Effect{EffectRef: fmt.Sprintf("SYNTHETIC-effect-%04d", s.seq), Command: r.Command, IdempotencyKey: r.IdempotencyKey}, hash: h, subject: subject, slot: r.SlotKey}
	s.byKey[r.IdempotencyKey] = a
	s.bySlot[r.SlotKey] = a
	e := a.effect
	return ApplyResult{Result: "APPLIED", Effect: &e}
}
