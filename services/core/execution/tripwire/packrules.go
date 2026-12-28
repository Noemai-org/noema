package tripwire

// The pack's tripwire rules (EXE-13; REQ-EXE-008, REQ-OPS-002; INV-14, AGENT-16; A833, A1529): the loader of the pack member `tripwires`. The member holds every rule, its signal, threshold, window and scope.
// The package holds the closed list of signals, each with a decision (signals.go), and no value of a rule: a rule on a signal that cannot fire, a document
// that is not exactly the contract, one that two readers could read differently, and one with no rule are refused.
// There is no default. The shipped pack carries no rule until the Founders supply values (AGENT-16); absent rules start no tripwire, and present rules that refuse are recorded (LoadAtStart, A1721).

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/Noemai-org/noema/services/core/execution/brake"
)

// PackError is a pack document the loader refused. Reason never carries the document.
type PackError struct {
	Reason string
	Err    error
}

func (e *PackError) Error() string { return "tripwire: pack rules: " + e.Reason }
func (e *PackError) Unwrap() error { return e.Err }

func refuse(reason string, cause error) *PackError { return &PackError{Reason: reason, Err: cause} }

type packDoc struct {
	SchemaVersion string     `json:"schema_version"`
	PackID        string     `json:"pack_id"`
	Label         string     `json:"label"`
	Owner         string     `json:"owner"`
	ValuesVersion int        `json:"values_version"`
	Source        string     `json:"source"`
	Rules         []packRule `json:"rules"`
}

type packRule struct {
	ID                 string    `json:"id"`
	Signal             string    `json:"signal"`
	Threshold          int       `json:"threshold"`
	WindowMS           int       `json:"window_ms"`
	Scope              packScope `json:"scope"`
	DistinctPrincipals int       `json:"distinct_principals"`
}

type packScope struct {
	Kind string `json:"kind"`
	Key  string `json:"key"`
}

// LoadRules reads the pack's tripwire document and returns its rules as a Set. The caller passes the manifest-pinned bytes (LoadPackFile), which are already bounded. wantPackID is the pack the composition loaded; a document of another pack is refused. registered says whether that pack registers a
// capability that may be called: a rule on any other one could never act, so it is refused (a nil registered refuses). Every refusal returns a nil Set.
func LoadRules(r io.Reader, wantPackID string, registered func(capabilityID string) bool) (*Set, error) {
	if registered == nil {
		return nil, refuse("no capability registry is given", nil)
	}
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, refuse("the document could not be read", err)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var d packDoc
	if err := dec.Decode(&d); err != nil {
		return nil, refuse("the document is not exactly the contract", err)
	}
	if err := strictDocument(b); err != nil { // after the decoder, which has bounded how deep the text nests
		return nil, refuse("the document is not exactly the contract", err)
	}
	if d.SchemaVersion != "1.0" || d.PackID == "" || d.PackID != wantPackID || d.Owner != "Founder" || d.ValuesVersion < 1 || d.Source == "" || (d.Label != "SYNTHETIC" && d.Label != "VALIDATED") {
		return nil, refuse("the document header is not the contract's, or it is another pack's", nil)
	}
	hash := fmt.Sprintf("sha256:%x", sha256.Sum256(b))
	seen := make(map[string]bool, len(d.Rules))
	rules := make([]Rule, 0, len(d.Rules))
	for i, pr := range d.Rules {
		rule, err := packRuleToRule(pr)
		if errors.Is(err, ErrTenantScope) {
			return nil, refuse(fmt.Sprintf("rule %d is on the whole tenant, which no pack rule may stop", i), err)
		}
		if err != nil {
			return nil, refuse(fmt.Sprintf("rule %d is not well formed", i), err)
		}
		if seen[rule.ID] {
			return nil, refuse(fmt.Sprintf("rule %d repeats an id", i), nil)
		}
		if !registered(rule.Scope.Key) { // a pack rule's scope is always a capability (packRuleToRule)
			return nil, refuse(fmt.Sprintf("rule %d is on a capability the pack does not register", i), nil)
		}
		seen[rule.ID] = true
		rule.RulesHash = hash
		rules = append(rules, rule)
	}
	set, err := New(rules)
	if err != nil {
		if errors.Is(err, ErrNoRules) {
			return nil, ErrNoRules
		}
		return nil, refuse("the rules are not well formed", err)
	}
	return set, nil
}

func packRuleToRule(pr packRule) (Rule, error) {
	if pr.Scope.Kind == string(brake.Tenant) { // A2155: nothing carries such a rule out, so it would be a false promise; the Record verifier stops a tenant (D5)
		return Rule{}, ErrTenantScope
	}
	d, known := decisionOn(pr.Signal)
	if !known {
		return Rule{}, errors.New("the signal is not one the core observes")
	}
	if !d.CanFire {
		return Rule{}, errors.New("no rule can fire on the signal: " + d.Why)
	}
	if !idGrammar.MatchString(pr.ID) {
		return Rule{}, errors.New("the id is not a rule id")
	}
	if pr.WindowMS < 1 || !windowFits(pr.WindowMS) {
		return Rule{}, errors.New("the window is not one the core can count over")
	}
	scope, err := brake.Parse(pr.Scope.Kind, pr.Scope.Key)
	if err != nil {
		return Rule{}, err
	}
	if scope.Kind != brake.Capability {
		return Rule{}, errors.New("only a capability scope is supported by a pack rule")
	}
	if pr.DistinctPrincipals < 1 { // A833: a rule wider than one principal needs a number of distinct principals
		return Rule{}, errors.New("a rule wider than one principal needs distinct_principals of one or more")
	}
	return Rule{ID: pr.ID, Signal: pr.Signal, Threshold: pr.Threshold, Scope: scope, WindowMS: pr.WindowMS, DistinctPrincipals: pr.DistinctPrincipals}, nil
}

// RefusalRecorder records that the pack's tripwire rules refused to load (A1721, A1960): SECURITY_EVENT TRIPWIRE_RULES_REFUSED (record-event.v4 minor 4.14) and the operator's alert, written by
// core-execution in the tenant's Record. reason is the loader's fixed refusal reason and never quotes the document. PGRecorder is the production writer.
type RefusalRecorder interface {
	RulesRefused(ctx context.Context, reason string) error
}

// LoadAtStart applies the default of OD-P-153 (A1705, A1721) at start-up. A tripwire file the manifest does not pin is absent: no Set, no error and nothing recorded, so no scope is ever engaged
// automatically (the only silent outcome). A file that is present but refuses to load, and a composition that names no file, return no Set and a refusal, and the refusal is recorded through rec;
// if the record also fails, both errors are returned. Nothing is guessed and no partial set is kept. The caller blocks the writes of a tenant whose rules were refused (A1960).
func LoadAtStart(ctx context.Context, files map[string][]byte, path, wantPackID string, registered func(capabilityID string) bool, rec RefusalRecorder) (*Set, error) {
	if _, present := files[path]; path != "" && !present {
		return nil, nil
	}
	set, err := LoadPackFile(files, path, wantPackID, registered)
	if err == nil {
		return set, nil
	}
	reason := "the document has no rule"
	var pe *PackError
	if errors.As(err, &pe) {
		reason = pe.Reason
	}
	if rec == nil {
		return nil, errors.Join(err, errors.New("tripwire: no recorder for the refusal"))
	}
	if rerr := rec.RulesRefused(ctx, reason); rerr != nil {
		return nil, errors.Join(err, fmt.Errorf("tripwire: the refusal could not be recorded: %w", rerr))
	}
	return nil, err
}

// LoadPackFile is the strict form of LoadRules over the verified pack's limits map (the bytes the manifest pinned, by pinned path). The path is the one the composition names: this package names no pack file.
func LoadPackFile(files map[string][]byte, path, wantPackID string, registered func(capabilityID string) bool) (*Set, error) {
	if path == "" {
		return nil, refuse("no tripwire file is named", nil)
	}
	b, ok := files[path]
	if !ok {
		return nil, refuse("the named tripwire file is not one the manifest pins", nil)
	}
	return LoadRules(bytes.NewReader(b), wantPackID, registered)
}
