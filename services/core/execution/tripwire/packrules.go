package tripwire

// The pack's tripwire rules (EXE-13; REQ-EXE-008, REQ-OPS-002; INV-14, AGENT-16; A833, A1529): the loader of the pack member `tripwires`. The member holds every rule, its signal, threshold, window and scope.
// The package holds the closed list of signals the core can observe and no number: a rule that names another signal, a document that is not exactly the contract, and a document with no rule are refused.
// There is no default. The shipped pack carries no rule until the Founders supply values (AGENT-16); absent rules start no tripwire, and present rules that refuse are recorded (LoadAtStart, A1721).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/Noemai-org/noema/services/core/execution/brake"
)

// The signals the core can observe. A rule names one of these; the observer counts it. The list is closed: a name outside it is refused at load.
const (
	// SignalChainVerificationFailure: the Record verifier found a break in a tenant's chain.
	SignalChainVerificationFailure = "CHAIN_VERIFICATION_FAILURE"
	// SignalInjectionSurge: the injection detector flagged input in the window.
	SignalInjectionSurge = "INJECTION_SURGE"
	// SignalStaleVersionRejections: grants were refused because the target changed after the decision (the stale-version void).
	SignalStaleVersionRejections = "STALE_VERSION_REJECTIONS"
)

var signals = map[string]bool{SignalChainVerificationFailure: true, SignalInjectionSurge: true, SignalStaleVersionRejections: true}

// verifiedSignals are the signals whose events name a verified principal (A1530, A1591): today only the stale-version void, whose writer holds the grant's principal (`principal_ref`). A rule on any
// other signal refuses to load (A1721): it could never be read from a verified session, and loading it only to ignore it would hide that. The injection detector's event and the chain verifier
// carry no verified principal (A1569), and the chain-verification failure needs no rule: the Record verifier halts the tenant unconditionally (A1529).
var verifiedSignals = map[string]bool{SignalStaleVersionRejections: true}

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

// LoadRules reads the pack's tripwire document and returns its rules as a Set. The caller passes the manifest-pinned bytes (LoadPackFile), which are already bounded. wantPackID is the pack the composition loaded; a document of another pack is refused. Every refusal returns a nil Set.
func LoadRules(r io.Reader, wantPackID string) (*Set, error) {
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
	if dec.More() {
		return nil, refuse("the document has content after the object", nil)
	}
	if d.SchemaVersion != "1.0" || d.PackID == "" || d.PackID != wantPackID || d.Owner != "Founder" || d.ValuesVersion < 1 || d.Source == "" || (d.Label != "SYNTHETIC" && d.Label != "VALIDATED") {
		return nil, refuse("the document header is not the contract's, or it is another pack's", nil)
	}
	seen := make(map[string]bool, len(d.Rules))
	rules := make([]Rule, 0, len(d.Rules))
	for i, pr := range d.Rules {
		rule, err := packRuleToRule(pr)
		if err != nil {
			return nil, refuse(fmt.Sprintf("rule %d is not well formed", i), err)
		}
		if seen[rule.ID] {
			return nil, refuse(fmt.Sprintf("rule %d repeats an id", i), nil)
		}
		seen[rule.ID] = true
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
	if !signals[pr.Signal] {
		return Rule{}, errors.New("the signal is not one the core observes")
	}
	if !verifiedSignals[pr.Signal] {
		return Rule{}, errors.New("the signal cannot be read from a verified session")
	}
	if pr.WindowMS < 1 {
		return Rule{}, errors.New("the window is below one millisecond")
	}
	scope, err := brake.Parse(pr.Scope.Kind, pr.Scope.Key)
	if err != nil {
		return Rule{}, err
	}
	switch scope.Kind {
	case brake.Capability:
		// A833: a rule wider than one principal needs a number of distinct principals.
		if pr.DistinctPrincipals < 1 {
			return Rule{}, errors.New("a rule wider than one principal needs distinct_principals of one or more")
		}
	default:
		return Rule{}, errors.New("only a capability scope is supported by a pack rule")
	}
	if pr.DistinctPrincipals < 0 {
		return Rule{}, errors.New("distinct_principals is negative")
	}
	return Rule{ID: pr.ID, Signal: pr.Signal, Threshold: pr.Threshold, Scope: scope, WindowMS: pr.WindowMS, DistinctPrincipals: pr.DistinctPrincipals}, nil
}

// RefusalRecorder records that the pack's tripwire rules refused to load (A1721): one error event, written by core-execution in the tenant's Record before the core goes on without a tripwire.
// The event is OPS_ALERT_RAISED, an existing Record event type (record-event.v3, written as 3.0); no new event type is added. reason is the loader's fixed refusal reason and never quotes the document.
// The composition supplies the writer; this package names none.
type RefusalRecorder interface {
	RulesRefused(ctx context.Context, reason string) error
}

// LoadAtStart applies the default of OD-P-153 (A1705, A1721) at start-up. A tripwire file the manifest does not pin is absent: no Set, no error and nothing recorded, so no scope is ever engaged
// automatically (the only silent outcome). A file that is present but refuses to load, and a composition that names no file, return no Set and a refusal, and the refusal is recorded through rec;
// if the record also fails, both errors are returned. Nothing is guessed and no partial set is kept.
func LoadAtStart(ctx context.Context, files map[string][]byte, path, wantPackID string, rec RefusalRecorder) (*Set, error) {
	if _, present := files[path]; path != "" && !present {
		return nil, nil
	}
	set, err := LoadPackFile(files, path, wantPackID)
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
func LoadPackFile(files map[string][]byte, path, wantPackID string) (*Set, error) {
	if path == "" {
		return nil, refuse("no tripwire file is named", nil)
	}
	b, ok := files[path]
	if !ok {
		return nil, refuse("the named tripwire file is not one the manifest pins", nil)
	}
	return LoadRules(bytes.NewReader(b), wantPackID)
}
