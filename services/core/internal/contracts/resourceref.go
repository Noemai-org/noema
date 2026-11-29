package contracts

import (
	"errors"
	"regexp"
)

// ErrResourceRef is returned for a string that is not a resource reference, <vertical>.<kind>:<id>.
var ErrResourceRef = errors.New("contracts: not a resource reference, <vertical>.<kind>:<id>")

// resourceRefRe is common.v1.json#ResourceRef, `<vertical>.<kind>:<id>` (for example fin.transaction:TX88213), with the three parts in groups. `\A` and `\z` anchor the whole string, so a
// trailing newline is not accepted (the contract's `$` would accept one).
var resourceRefRe = regexp.MustCompile(`\A([a-z][a-z0-9]*)\.([a-z][a-z0-9_]*):([A-Za-z0-9_.-]{1,64})\z`)

// ParseResourceRef splits a resource reference into its vertical, its kind and its id. It is the one parser of the form, hand-written beside the generated CommonV1ResourceRef (as
// ParseIntentRef is for the intent reference; ruling A785): a consumer that needs a part calls it and keeps no pattern of its own, and none names a vertical or a kind. Anything
// else, the empty string included, is ErrResourceRef and the empty parts.
func ParseResourceRef(ref string) (vertical, kind, id string, err error) {
	m := resourceRefRe.FindStringSubmatch(ref)
	if m == nil {
		return "", "", "", ErrResourceRef
	}
	return m[1], m[2], m[3], nil
}
