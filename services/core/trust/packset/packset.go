// Package packset resolves the set of verified packs a tenant is bound to (REQ-TRU-016, TRU-19 N16; REQ-TRU-013).
//
// A tenant is bound to a set of packs, each named by its pack_ref (`<vertical>@<version>`, the form the manifest and the verified pack carry). The binding is provisioning data (migration 0054,
// written by the provisioning function only). Resolve takes the bindings and the packs the loader has already verified (platform/packload), and returns the set or no set: a binding with no
// verified pack, or one whose manifest hash is not the bound one, fails the whole load (INV-16); an empty binding set fails (no default); two versions of one vertical, or one binding twice,
// are ambiguous and refused. A verified pack that is not bound is never in the set.
//
// Members are read only through a pack_ref: the same member name in two packs gives each its own bytes, and no ref gives another pack's (cross-pack leakage). The packs of one tenant share risk
// signals, so RiskSignals is the union of every pack's names. The set holds copies, and Member returns a copy.
//
// Implements REQ-TRU-016. SoT: INV-14 (no industry term here), INV-16, INV-30 (no I/O).
//
// Not built here: the composition that reads the bindings, loads each pack and appends `PACK_LOADED` (Loaded gives the pairs in a fixed order for it).
//
// May import: the standard library. Must never: read a clock, file, environment, database or network, or name an industry.
package packset

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
)

// The kinds of refusal. Callers compare with errors.Is.
var (
	// ErrEmpty is a tenant with no bound pack: there is no default set.
	ErrEmpty = errors.New("packset: the tenant is bound to no pack")
	// ErrUnverified is a binding with no verified pack of that ref and manifest hash, or a ref verified twice.
	ErrUnverified = errors.New("packset: a bound pack is not verified")
	// ErrAmbiguous is one binding twice, or two versions of one vertical.
	ErrAmbiguous = errors.New("packset: the bindings name one vertical or one pack more than once")
	// ErrMalformed is a ref, hash or risk signal outside its form.
	ErrMalformed = errors.New("packset: a ref, a manifest hash, a locale or a risk signal is malformed")
	// ErrLocale is a bound locale that a bound pack, which declares its locales, does not declare.
	ErrLocale = errors.New("packset: the tenant's locale is not one the bound pack declares")
)

// Binding is a row of the tenant's pack set (tenant_pack_set).
type Binding struct {
	Ref            string // <vertical>@<version>
	ManifestSHA256 string // sha256:<64 lower-case hex>
	Locale         string // the tenant's locale (a language code, an optional region), or "" for a binding made with none; one tenant has one
}

// Verified is a pack the loader has verified against its manifest. Members are the pack's verified bytes by member name; the names are the pack's own and mean nothing across packs.
type Verified struct {
	Ref            string
	ManifestSHA256 string
	Members        map[string][]byte
	RiskSignals    []string
	Locales        []string // the codes the pack declares (its understanding.locales); none: the pack carries no locale constraint
}

// Loaded is what a PACK_LOADED event names, in the fixed order of Set.Loaded.
type Loaded struct {
	Ref            string
	ManifestSHA256 string
}

var (
	reRef    = regexp.MustCompile(`^([a-z][a-z0-9_]*)@[1-9][0-9]{0,8}$`)
	reHash   = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	reSignal = regexp.MustCompile(`^[a-z][a-z0-9_]{1,40}$`)
	reLocale = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z]{2})?$`)
)

type entry struct {
	hash    string
	members map[string][]byte
}

// Set is the resolved set. The zero Set is empty.
type Set struct {
	packs   map[string]entry
	signals []string
	locale  string
}

// Resolve returns the set of the bound packs, each verified, or no set and an error. It fails closed and reads nothing but its arguments.
func Resolve(bindings []Binding, verified []Verified) (Set, error) {
	if len(bindings) == 0 {
		return Set{}, ErrEmpty
	}
	verticals := map[string]bool{}
	for _, b := range bindings {
		m := reRef.FindStringSubmatch(b.Ref)
		if m == nil || !reHash.MatchString(b.ManifestSHA256) {
			return Set{}, fmt.Errorf("%w: a binding", ErrMalformed)
		}
		if verticals[m[1]] { // the same ref twice is the same vertical twice
			return Set{}, fmt.Errorf("%w: %s", ErrAmbiguous, m[1])
		}
		verticals[m[1]] = true
		if b.Locale != "" && !reLocale.MatchString(b.Locale) {
			return Set{}, fmt.Errorf("%w: a locale", ErrMalformed)
		}
		if b.Locale != bindings[0].Locale { // one tenant, one locale: every binding carries it, or none does
			return Set{}, fmt.Errorf("%w: the bindings carry more than one locale", ErrAmbiguous)
		}
	}
	byRef := map[string]Verified{}
	for _, v := range verified {
		if _, dup := byRef[v.Ref]; dup {
			return Set{}, fmt.Errorf("%w: a pack is verified twice", ErrUnverified)
		}
		byRef[v.Ref] = v
	}
	out := Set{packs: map[string]entry{}, locale: bindings[0].Locale}
	seenSignal := map[string]bool{}
	for _, b := range bindings {
		v, ok := byRef[b.Ref]
		if !ok || v.ManifestSHA256 != b.ManifestSHA256 {
			return Set{}, fmt.Errorf("%w: %s", ErrUnverified, b.Ref)
		}
		if b.Locale != "" && len(v.Locales) > 0 && !contains(v.Locales, b.Locale) {
			return Set{}, fmt.Errorf("%w: %s", ErrLocale, b.Ref)
		}
		for _, s := range v.RiskSignals {
			if !reSignal.MatchString(s) {
				return Set{}, fmt.Errorf("%w: a risk signal of %s", ErrMalformed, b.Ref)
			}
			if !seenSignal[s] {
				seenSignal[s] = true
				out.signals = append(out.signals, s)
			}
		}
		members := make(map[string][]byte, len(v.Members))
		for name, data := range v.Members {
			members[name] = append([]byte(nil), data...)
		}
		out.packs[b.Ref] = entry{hash: b.ManifestSHA256, members: members}
	}
	sort.Strings(out.signals)
	return out, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Locale is the tenant's locale the bindings carry, or "" when they carry none.
func (s Set) Locale() string { return s.locale }

// Refs lists the pack_refs of the set in sorted order.
func (s Set) Refs() []string {
	refs := make([]string, 0, len(s.packs))
	for ref := range s.packs {
		refs = append(refs, ref)
	}
	sort.Strings(refs)
	return refs
}

// Loaded lists the pack_ref and manifest hash of each pack, sorted by ref, for the PACK_LOADED events.
func (s Set) Loaded() []Loaded {
	refs := s.Refs()
	out := make([]Loaded, 0, len(refs))
	for _, ref := range refs {
		out = append(out, Loaded{Ref: ref, ManifestSHA256: s.packs[ref].hash})
	}
	return out
}

// Member returns a copy of the named member of the pack with this exact pack_ref. A ref that is not in the set, or a name the pack does not hold, gives nothing: there is no search across packs.
func (s Set) Member(ref, name string) ([]byte, bool) {
	e, ok := s.packs[ref]
	if !ok {
		return nil, false
	}
	data, ok := e.members[name]
	if !ok {
		return nil, false
	}
	return append([]byte(nil), data...), true
}

// MemberNames lists, sorted, the names of the members the pack with this exact pack_ref holds; a ref that is not in the set gives none. It lets a caller read the pack's own limits files
// without a guess at their names (A1361). The names mean nothing across packs.
func (s Set) MemberNames(ref string) []string {
	e, ok := s.packs[ref]
	if !ok {
		return nil
	}
	names := make([]string, 0, len(e.members))
	for name := range e.members {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// RiskSignals is the union of the risk signal names of every pack of the set, sorted, each once (the packs of one tenant share them).
func (s Set) RiskSignals() []string {
	return append([]string(nil), s.signals...)
}
