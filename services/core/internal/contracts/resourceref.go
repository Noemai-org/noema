package contracts

import "errors"

// ErrResourceRef is returned for a string that is not a resource reference, <vertical>.<kind>:<id>.
var ErrResourceRef = errors.New("contracts: not a resource reference, <vertical>.<kind>:<id>")

// ParseResourceRef splits a resource reference (common.v1.json#ResourceRef) into its vertical, its kind and its id. Red stub (A785): not built.
func ParseResourceRef(ref string) (vertical, kind, id string, err error) {
	return "", "", "", ErrResourceRef
}
