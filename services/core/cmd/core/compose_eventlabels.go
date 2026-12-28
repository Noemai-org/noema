package main

import (
	"errors"
	"sort"

	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// packetLabelsMember is the name the loader gives a pack's verified packet labels file among the members of its set (A1336, A1573).
const packetLabelsMember = "packet_labels"

var errEventLabels = errors.New("cmd/core: the packs' packet labels do not agree")

// labelsFromSets is the packet labels of every pack of every tenant's set (A1573), each read through the set's verified member, never from a second read of the file, and merged by kind and
// code. A code is namespaced by its pack, so two packs label one code only by error: the same text under one code twice is the same label, a different text is a refusal and never an override.
// A pack that gives no labels adds none. With no pack that gives any it returns nil, and the feed then emits no card.
func labelsFromSets(sets map[string]packset.Set) (packLabels, error) {
	tenants := make([]string, 0, len(sets))
	for tenant := range sets {
		tenants = append(tenants, tenant)
	}
	sort.Strings(tenants)
	var out packLabels
	for _, tenant := range tenants {
		for _, ref := range sets[tenant].Refs() {
			raw, ok := sets[tenant].Member(ref, packetLabelsMember)
			if !ok {
				continue
			}
			one, err := parsePackLabels(raw)
			if err != nil {
				return nil, err
			}
			if out == nil {
				out = packLabels{}
			}
			for kind, table := range one {
				if out[kind] == nil {
					out[kind] = map[string]string{}
				}
				for code, text := range table {
					if have, dup := out[kind][code]; dup && have != text {
						return nil, errEventLabels
					}
					out[kind][code] = text
				}
			}
		}
	}
	return out, nil
}

// mergeLabels adds the labels of b to a copy of a; a code both give with different text is the same refusal.
func mergeLabels(a, b packLabels) (packLabels, error) {
	if a == nil {
		return b, nil
	}
	if b == nil {
		return a, nil
	}
	out := packLabels{}
	for _, src := range []packLabels{a, b} {
		for kind, table := range src {
			if out[kind] == nil {
				out[kind] = map[string]string{}
			}
			for code, text := range table {
				if have, dup := out[kind][code]; dup && have != text {
					return nil, errEventLabels
				}
				out[kind][code] = text
			}
		}
	}
	return out, nil
}

// eventLabelsOf is the labels the events feed words a confirmation card with: the process's single verified pack's, when it gives any, and every pack of every tenant's set (A1573).
func eventLabelsOf(single []byte, sets map[string]packset.Set) (packLabels, error) {
	var one packLabels
	if len(single) > 0 {
		var err error
		if one, err = parsePackLabels(single); err != nil {
			return nil, err
		}
	}
	many, err := labelsFromSets(sets)
	if err != nil {
		return nil, err
	}
	return mergeLabels(one, many)
}
