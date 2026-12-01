// Package resourceref is the one parser of the resource reference `<vertical>.<kind>:<id>` (common.v1.json#ResourceRef; ruling A785, interim, relayed; REQ-VER-001; INV-14). It is
// pure: no clock, no I/O, no state. It is hand-written because internal/contracts holds generated files only (AGENT-15); a test compares it with the contract's own pattern.
//
// May import: the standard library.
//
// Must never: name a vertical or a kind, or keep a second pattern beside the contract's.
package resourceref

import (
	"errors"
	"regexp"
)

// ErrRef is returned for a string that is not a resource reference, <vertical>.<kind>:<id>.
var ErrRef = errors.New("resourceref: not a resource reference, <vertical>.<kind>:<id>")

// resourceRefRe is common.v1.json#ResourceRef, `<vertical>.<kind>:<id>` (for example fin.transaction:TX88213), with the three parts in groups. `\A` and `\z` anchor the whole string, so a
// trailing newline is not accepted (the contract's `$` would accept one).
var resourceRefRe = regexp.MustCompile(`\A([a-z][a-z0-9]*)\.([a-z][a-z0-9_]*):([A-Za-z0-9_.-]{1,64})\z`)

// Parse splits a resource reference into its vertical, its kind and its id. It is the one parser of the form (ruling A785): a consumer that needs a part calls it and keeps no pattern of its own, and none names a vertical or a kind. Anything
// else, the empty string included, is ErrRef and the empty parts.
func Parse(ref string) (vertical, kind, id string, err error) {
	m := resourceRefRe.FindStringSubmatch(ref)
	if m == nil {
		return "", "", "", ErrRef
	}
	return m[1], m[2], m[3], nil
}
