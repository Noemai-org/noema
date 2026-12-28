// Package lattice holds the effect-state lattice of Trust's decision (TRU-16, N1; REQ-TRU-013, INV-14, INV-32): the nine core states, and the table by which a pack maps its own classifications
// onto them and declares, per classification, `terminal`, `freezes_target` and `finality`.
//
// Implements REQ-TRU-013.
//
// May import: the standard library.
//
// Must never: name a pack classification (the table is pack data, loaded strictly), read a clock (elapsed time is never finality, so there is no time here), fill in a default finality, or map an unmapped
// classification onto anything but INSUFFICIENT_EVIDENCE with finality UNDECLARED (it fails closed).
package lattice

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"regexp"
	"slices"
)

// State is one of the nine core states of the lattice. Trust decides only on these.
type State string

// The nine core states (PERD REQ-TRU-013).
const (
	EffectConfirmed       State = "EFFECT_CONFIRMED"
	EffectAbsentConfirmed State = "EFFECT_ABSENT_CONFIRMED"
	EffectPending         State = "EFFECT_PENDING"
	EffectUnknown         State = "EFFECT_UNKNOWN"
	CorrectionConfirmed   State = "CORRECTION_CONFIRMED"
	CorrectionPending     State = "CORRECTION_PENDING"
	Contradictory         State = "CONTRADICTORY"
	OrderUncertain        State = "ORDER_UNCERTAIN"
	InsufficientEvidence  State = "INSUFFICIENT_EVIDENCE"
)

// States lists the nine core states in the requirement's order.
func States() []State {
	return []State{EffectConfirmed, EffectAbsentConfirmed, EffectPending, EffectUnknown, CorrectionConfirmed, CorrectionPending, Contradictory, OrderUncertain, InsufficientEvidence}
}

func known(s State) bool {
	for _, k := range States() {
		if k == s {
			return true
		}
	}
	return false
}

// FinalityKind says whether an effect can still be taken back.
type FinalityKind string

// The three kinds. UNDECLARED is what an unmapped or an undeclared classification has, and it is never final.
const (
	Irrevocable     FinalityKind = "IRREVOCABLE"
	RevocableWithin FinalityKind = "REVOCABLE_WITHIN"
	Undeclared      FinalityKind = "UNDECLARED"
)

// maxWindowText is the largest integer a JSON number carries exactly (2^53-1), as the digits of a positive number with no leading zero. It is text, not a number, so the decision-code
// threshold rule (REQ-OPS-003) has no literal to flag: the ceiling is the contract's, not a threshold.
const maxWindowText = "9007199254740991"

// beyondTheContractCeiling reports whether the digits of a positive integer are more than 2^53-1.
func beyondTheContractCeiling(digits string) bool {
	return len(digits) > len(maxWindowText) || (len(digits) == len(maxWindowText) && digits > maxWindowText)
}

// Finality is a classification's declared finality. WindowSeconds is set only for REVOCABLE_WITHIN, and then it is positive.
type Finality struct {
	Kind          FinalityKind
	WindowSeconds int64
}

// Declaration is what a pack says about one classification.
type Declaration struct {
	State         State
	Terminal      bool
	FreezesTarget bool
	Finality      Finality
}

// Final reports whether the effect is final: only an IRREVOCABLE declaration is. A revocable window that has passed is not finality here: elapsed time alone is never proof (INV-32).
func (d Declaration) Final() bool { return d.Finality.Kind == Irrevocable }

// unmapped is the declaration of every classification the table does not name: not enough evidence, nothing terminal, nothing frozen, finality undeclared.
var unmapped = Declaration{State: InsufficientEvidence, Finality: Finality{Kind: Undeclared}}

// Table maps a pack's classifications onto declarations. The zero Table maps nothing.
type Table struct {
	byName      map[string]Declaration
	reasons     Reasons
	original    Original
	hasOriginal bool
	variants    map[string]map[string]Finality // classification -> the sealed original's stated finality (IRREVOCABLE, REVOCABLE, UNDECLARED) -> the finality it declares (A1353)
}

// Original returns where the pack says the original effect's magnitude is, and whether it says.
func (t Table) Original() (Original, bool) {
	o := t.original
	o.Where = append([]Condition(nil), o.Where...)
	return o, t.hasOriginal
}

// Reasons are the pack reason codes (`<vertical>.reason.<name>`) Trust gives when the finality table refuses or escalates: Reject when the effect is confirmed or a correction already exists,
// NotEstablished when an absence is not final, and EnvelopeFull when the declared envelope has no room. They are pack data; the table holds none of its own (INV-14). A table that declares none gives
// empty codes, and a caller that needs one fails closed.
type Reasons struct{ Reject, NotEstablished, EnvelopeFull string }

// Reasons returns the table's reason codes.
func (t Table) Reasons() Reasons { return t.reasons }

// Names returns the classifications the table has a row for, in order.
func (t Table) Names() []string { return slices.Sorted(maps.Keys(t.byName)) }

// Lookup returns the declaration of a classification, compared exactly (no case folding, no trimming). An unmapped one is INSUFFICIENT_EVIDENCE with finality UNDECLARED.
func (t Table) Lookup(classification string) Declaration {
	if d, ok := t.byName[classification]; ok {
		return d
	}
	return unmapped
}

// Stated finality values, as the sealed original's member names them (A1353). Any other value, and an absent member, means UNDECLARED: it fails closed and is never irrevocable.
const (
	StatedIrrevocable = "IRREVOCABLE"
	StatedRevocable   = "REVOCABLE"
	StatedUndeclared  = "UNDECLARED"
)

// LookupStated is Lookup for a classification whose finality the sealed original states (A1353). Where the row carries variants, the declaration's finality is the variant the stated value names; a
// value that is empty, unknown or in another letter case is UNDECLARED, never irrevocable. A row without variants answers as Lookup does, whatever is stated.
func (t Table) LookupStated(classification, stated string) Declaration {
	d := t.Lookup(classification)
	v, ok := t.variants[classification]
	if !ok {
		return d
	}
	f, ok := v[stated]
	if !ok {
		f = v[StatedUndeclared]
	}
	d.Finality = f
	return d
}

// ErrTable is returned for any pack table that is not exactly right. A refused table maps nothing.
var ErrTable = errors.New("lattice: the pack's classification table is not exactly right")

type finalityDoc struct {
	Kind          *string      `json:"kind"`
	WindowSeconds *json.Number `json:"window_seconds"`
}

type rowDoc struct {
	Classification *string      `json:"classification"`
	State          *string      `json:"state"`
	Terminal       *bool        `json:"terminal"`
	FreezesTarget  *bool        `json:"freezes_target"`
	Finality       *finalityDoc `json:"finality"`
	Variants       *variantsDoc `json:"variants"`
}

// variantsDoc is the finality of a row for each value the sealed original can state (A1353): all three, each of the kind its name says.
type variantsDoc struct {
	Irrevocable *finalityDoc `json:"irrevocable"`
	Revocable   *finalityDoc `json:"revocable"`
	Undeclared  *finalityDoc `json:"undeclared"`
}

type reasonsDoc struct {
	Reject         *string `json:"reject"`
	NotEstablished *string `json:"not_established"`
	EnvelopeFull   *string `json:"envelope_full"`
}

type conditionDoc struct {
	Field  *string `json:"field"`
	Equals *string `json:"equals"`
}

type originalDoc struct {
	Source *string        `json:"source"`
	List   *string        `json:"list"`
	Where  []conditionDoc `json:"where"`
	Field  *string        `json:"field"`
	Watch  *watchDoc      `json:"watch"`
	// Finality names the member of the same element that states the original's finality (A1353).
	Finality *string `json:"finality"`
}

type watchDoc struct {
	Key         *string `json:"key"`
	Correlation *string `json:"correlation"`
	Capability  *string `json:"capability"`
	Target      *string `json:"target"`
}

type tableDoc struct {
	Classifications []rowDoc     `json:"classifications"`
	Reasons         *reasonsDoc  `json:"reasons"`
	Original        *originalDoc `json:"original"`
}

// Condition is one equality a list element must satisfy.
type Condition struct{ Field, Equals string }

// Original says where, in the sealed evidence of one source, the original effect's magnitude is: the element of the payload's list whose listed fields all equal the given texts, and the field of
// it that holds the magnitude as a whole number (GW1, OD-GW1-AMOUNT). It is pack data; the core holds no source id, list name or field name (INV-14).
type Original struct {
	Source string
	List   string
	Where  []Condition
	Field  string
	// Watch names the fields of the same element that hold the original write's key, correlation, capability and target reference (A1338); nil when the pack declares none.
	Watch *WatchFields
	// Finality is the member of the same element that states the original's finality: IRREVOCABLE, REVOCABLE or UNDECLARED (A1353). Empty when the pack declares none; the stated finality is then UNDECLARED.
	Finality string
}

// WatchFields are the member names of the sealed original element that name the original write, for the post-remedy watch's first read. All four are given or none.
type WatchFields struct{ Key, Correlation, Capability, Target string }

var memberName = regexp.MustCompile(`\A[a-z][a-z0-9_.]{0,63}\z`)

func (d *originalDoc) original() (Original, bool) {
	if d.Source == nil || d.List == nil || d.Field == nil || len(d.Where) == 0 || !memberName.MatchString(*d.Source) || !memberName.MatchString(*d.List) || !memberName.MatchString(*d.Field) {
		return Original{}, false
	}
	o := Original{Source: *d.Source, List: *d.List, Field: *d.Field}
	if d.Finality != nil {
		if !memberName.MatchString(*d.Finality) {
			return Original{}, false
		}
		o.Finality = *d.Finality
	}
	if w := d.Watch; w != nil {
		if w.Key == nil || w.Correlation == nil || w.Capability == nil || w.Target == nil || !memberName.MatchString(*w.Key) || !memberName.MatchString(*w.Correlation) || !memberName.MatchString(*w.Capability) || !memberName.MatchString(*w.Target) {
			return Original{}, false
		}
		o.Watch = &WatchFields{Key: *w.Key, Correlation: *w.Correlation, Capability: *w.Capability, Target: *w.Target}
	}
	for _, c := range d.Where {
		if c.Field == nil || c.Equals == nil || !memberName.MatchString(*c.Field) || *c.Equals == "" {
			return Original{}, false
		}
		o.Where = append(o.Where, Condition{Field: *c.Field, Equals: *c.Equals})
	}
	return o, true
}

var reasonCode = regexp.MustCompile(`\A[a-z][a-z0-9]*\.reason\.[a-z][a-z0-9_]*\z`)

// Load reads the pack's table: a closed object with a non-empty list, every member of every row present, none unknown (a name in another letter case is unknown), none repeated, no data after the document. A table that fails any
// of this is refused whole and maps nothing.
func Load(raw []byte) (Table, error) {
	if hasABadMember(raw) {
		return Table{}, ErrTable
	}
	var doc tableDoc
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		return Table{}, ErrTable
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) || len(doc.Classifications) == 0 {
		return Table{}, ErrTable
	}
	byName := make(map[string]Declaration, len(doc.Classifications))
	var variants map[string]map[string]Finality
	for _, r := range doc.Classifications {
		name, d, ok := r.declaration()
		if _, dup := byName[name]; !ok || dup {
			return Table{}, ErrTable
		}
		byName[name] = d
		if r.Variants != nil {
			v, ok := r.Variants.finalities()
			if !ok {
				return Table{}, ErrTable
			}
			if variants == nil {
				variants = map[string]map[string]Finality{}
			}
			variants[name] = v
		}
	}
	t := Table{byName: byName, variants: variants}
	if doc.Original != nil {
		o, ok := doc.Original.original()
		if !ok {
			return Table{}, ErrTable
		}
		t.original, t.hasOriginal = o, true
	}
	if doc.Reasons != nil {
		r := doc.Reasons
		if r.Reject == nil || r.NotEstablished == nil || r.EnvelopeFull == nil || !reasonCode.MatchString(*r.Reject) || !reasonCode.MatchString(*r.NotEstablished) || !reasonCode.MatchString(*r.EnvelopeFull) {
			return Table{}, ErrTable
		}
		t.reasons = Reasons{Reject: *r.Reject, NotEstablished: *r.NotEstablished, EnvelopeFull: *r.EnvelopeFull}
	}
	return t, nil
}

// finalities reads the three variants; each is of the kind its name says, a window only for the revocable one and positive.
func (v *variantsDoc) finalities() (map[string]Finality, bool) {
	kinds := []struct {
		name string
		doc  *finalityDoc
		kind FinalityKind
	}{{StatedIrrevocable, v.Irrevocable, Irrevocable}, {StatedRevocable, v.Revocable, RevocableWithin}, {StatedUndeclared, v.Undeclared, Undeclared}}
	out := make(map[string]Finality, len(kinds))
	for _, k := range kinds {
		if k.doc == nil || k.doc.Kind == nil || FinalityKind(*k.doc.Kind) != k.kind {
			return nil, false
		}
		f := Finality{Kind: k.kind}
		if k.kind == RevocableWithin {
			if k.doc.WindowSeconds == nil {
				return nil, false
			}
			w, err := k.doc.WindowSeconds.Int64()
			if err != nil || w < 1 || beyondTheContractCeiling(k.doc.WindowSeconds.String()) {
				return nil, false
			}
			f.WindowSeconds = w
		} else if k.doc.WindowSeconds != nil {
			return nil, false
		}
		out[k.name] = f
	}
	return out, true
}

func (r rowDoc) declaration() (string, Declaration, bool) {
	if r.Classification == nil || *r.Classification == "" || r.State == nil || r.Terminal == nil || r.FreezesTarget == nil || r.Finality == nil || r.Finality.Kind == nil {
		return "", Declaration{}, false
	}
	st := State(*r.State)
	if !known(st) {
		return "", Declaration{}, false
	}
	f := Finality{Kind: FinalityKind(*r.Finality.Kind)}
	switch f.Kind {
	case Irrevocable, Undeclared:
		if r.Finality.WindowSeconds != nil {
			return "", Declaration{}, false
		}
	case RevocableWithin:
		if r.Finality.WindowSeconds == nil {
			return "", Declaration{}, false
		}
		w, err := r.Finality.WindowSeconds.Int64()
		if err != nil || w < 1 || beyondTheContractCeiling(r.Finality.WindowSeconds.String()) {
			return "", Declaration{}, false
		}
		f.WindowSeconds = w
	default:
		return "", Declaration{}, false
	}
	return *r.Classification, Declaration{State: st, Terminal: *r.Terminal, FreezesTarget: *r.FreezesTarget, Finality: f}, true
}

// definedMembers are the member names of the table, exactly as written. encoding/json matches a struct field without regard to letter case, so a row naming "State" after "state" would load
// and the later one would win (SR finding on #1176). Every key must therefore be one of these byte for byte. A name defined here but at the wrong depth is refused by DisallowUnknownFields.
var definedMembers = map[string]bool{
	"classifications": true, "classification": true, "state": true, "terminal": true, "freezes_target": true, "finality": true, "kind": true, "window_seconds": true,
	"reasons": true, "reject": true, "not_established": true, "envelope_full": true,
	"original": true, "source": true, "list": true, "where": true, "field": true, "equals": true, "watch": true, "key": true, "correlation": true, "capability": true, "target": true,
	"variants": true, "irrevocable": true, "revocable": true, "undeclared": true,
}

// hasABadMember reports whether any object in the document names a member twice, or names one that is not exactly a defined name (in any letter case but its own), at any depth, or the
// document is not one value. encoding/json keeps the last of a repeated member and says nothing.
func hasABadMember(raw []byte) bool {
	return walk(json.NewDecoder(bytes.NewReader(raw))) != nil
}

func walk(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	d, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	for dec.More() {
		if d == '{' {
			k, err := dec.Token()
			if err != nil {
				return err
			}
			key, _ := k.(string)
			if !definedMembers[key] || seen[key] {
				return errors.New("repeated")
			}
			seen[key] = true
		}
		if err := walk(dec); err != nil {
			return err
		}
	}
	_, err = dec.Token()
	return err
}
