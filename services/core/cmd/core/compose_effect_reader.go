package main

import (
	"errors"
	"fmt"
	"sort"

	"github.com/Noemai-org/noema/services/core/evidence/effectread"
	outcomeverifier "github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// effectReaders is one reader for each entity a governed capability's bound outcome reads, served from the capability's own connector; capabilities that read one entity share one connector. A capability whose outcome reads no single entity, or
// that has no connector, is an error: no reader is picked for it (INV-14).
func (o *packOutcomes) effectReaders(sources map[string]effectread.Source) (map[string]outcomeverifier.TargetReader, error) {
	out := make(map[string]outcomeverifier.TargetReader, len(sources))
	for _, capability := range effectCapabilities(sources) {
		entity, err := o.targetEntityOf(capability)
		if err != nil {
			return nil, fmt.Errorf("cmd/core: the outcome of a governed capability reads no single entity: %w", err)
		}
		if prev, shared := out[entity]; shared {
			if prev.(effectread.Reader).Src != sources[capability] {
				return nil, errors.New("cmd/core: two governed capabilities read one entity through two connectors")
			}
			continue
		}
		out[entity] = effectread.Reader{Entity: entity, Src: sources[capability]}
	}
	return out, nil
}

func effectCapabilities(m map[string]effectread.Source) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
