package main

// EXE-18 (A1858, A2035, A2036; REQ-EXE-002, REQ-EXE-003, REQ-STM-001; INV-14, INV-19): the composition hands each reader of a case status the finished statuses of the pack it serves. They are the
// words of the deployment's case list (NOEMA_EVIDENCE_SOURCE_CASE) and of no other system; every other word counts as open. This file names no status.

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/intakesources"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// errFinishedConflict stops the build: two served packs give one capability different finished statuses, and nobody can say which are right (INV-19).
var errFinishedConflict = errors.New("cmd/core: two served packs declare one capability with different finished statuses")

// statusField is the field of a pack's entity, and the member of the core's own list payload, that holds a status.
const statusField = "status"

// listEntitiesFor is the list entities of one pack, and for the case list the pack's status words. Both the one pack of the build and each pack of a tenant's set go through it.
func listEntitiesFor(pack []byte, m intakesources.ListMapper, caseSource string) (map[string]intakesources.ListSpec, error) {
	lists, err := listEntitiesFromDescriptors(pack, m)
	if err != nil {
		return nil, err
	}
	return withStatusWords(lists, pack, m, caseSource)
}

// withStatusWords gives the lists read from the case source, and that have a status with declared values, the pack's words. Every other list is as it was: "not finished" says nothing about the
// status of a hold or an account.
func withStatusWords(lists map[string]intakesources.ListSpec, pack []byte, m intakesources.ListMapper, caseSource string) (map[string]intakesources.ListSpec, error) {
	if caseSource == "" {
		return lists, nil // no case list is read from anywhere
	}
	finished, err := packdoc.FinishedOf(pack, caseSource)
	if err != nil {
		return nil, inputsFail("the pack's finished statuses cannot be read", nil)
	}
	var f struct {
		Descriptors []struct {
			Entity string `json:"entity"`
			Fields map[string]struct {
				Values []string `json:"values"`
			} `json:"fields"`
		} `json:"evidence_descriptors"`
	}
	if err := json.Unmarshal(pack, &f); err != nil {
		return nil, inputsFail("the pack's evidence descriptors cannot be read", err)
	}
	out := maps.Clone(lists)
	for _, d := range f.Descriptors {
		spec, isList := out[d.Entity]
		values := d.Fields[statusField].Values
		if !isList || spec.Source != caseSource || len(values) == 0 {
			continue
		}
		over, err := finishedValues(m, spec.Source, d.Entity, finished)
		if err != nil {
			return nil, err
		}
		open := slices.DeleteFunc(slices.Clone(values), func(v string) bool { return finished.Has(v) || over[v] })
		spec.Status = &intakesources.StatusWords{Finished: finished, Open: open}
		out[d.Entity] = spec
	}
	return out, nil
}

// finishedValues is the pack's own values that its mapping reads a finished word of the target as. The mapping itself is asked, so no second reading of it can differ.
func finishedValues(m intakesources.ListMapper, source, entity string, finished packdoc.FinishedStatuses) (map[string]bool, error) {
	out := map[string]bool{}
	for _, word := range finished.Declared() {
		rows, err := m.ListRows(source, entity, map[string]any{"items": []any{map[string]any{statusField: word}}, "complete": true})
		if err != nil || len(rows) != 1 {
			return nil, inputsFail("the evidence mapping cannot be read for a finished status", nil)
		}
		if v := rows[0][statusField]; !v.IsNull() {
			out[v.S] = true
		}
	}
	return out, nil
}

// finishedByCapability is the finished statuses of the case source for each capability of the served packs, by the pack that declares it.
func finishedByCapability(packs [][]byte, caseSource string) (func(capabilityID string) packdoc.FinishedStatuses, error) {
	words := map[string]packdoc.FinishedStatuses{}
	for _, raw := range packs {
		finished, err := packdoc.FinishedOf(raw, caseSource)
		if err != nil {
			return nil, err
		}
		var f struct {
			Capabilities []struct {
				ID string `json:"capability_id"`
			} `json:"capabilities"`
		}
		if err := json.Unmarshal(raw, &f); err != nil {
			return nil, errors.New("cmd/core: a served pack's capabilities cannot be read")
		}
		for _, c := range f.Capabilities {
			if have, twice := words[c.ID]; twice && !sameWords(have, finished) {
				return nil, errFinishedConflict
			}
			words[c.ID] = finished
		}
	}
	return func(id string) packdoc.FinishedStatuses { return words[id] }, nil
}

func sameWords(a, b packdoc.FinishedStatuses) bool {
	x, y := a.Declared(), b.Declared()
	slices.Sort(x)
	slices.Sort(y)
	return (x == nil) == (y == nil) && slices.Equal(x, y)
}

// withFinishedWords gives the case revalidator the words. Any other revalidator reads no case status and is kept as it is.
func withFinishedWords(r controller.Revalidator, words func(string) packdoc.FinishedStatuses) controller.Revalidator {
	if c, ok := r.(bridge.CaseRevalidator); ok {
		return c.WithFinished(words)
	}
	return r
}

// completeCaseSeamsFor is completeCaseSeams with the finished statuses of every served pack (A1397). It runs before the governed route is put in front of the case revalidator.
func completeCaseSeamsFor(env Env, src PackSource, sets map[string]packset.Set, s writePathSeams) (writePathSeams, []string, error) {
	s, gaps, err := completeCaseSeams(env, s)
	if _, ok := s.Revalidator.(bridge.CaseRevalidator); err != nil || !ok {
		return s, gaps, err
	}
	packs, err := servedPacks(env, src, sets)
	if err != nil {
		return s, gaps, err
	}
	raws := make([][]byte, len(packs))
	for i, p := range packs {
		raws[i] = p.PackBytes()
	}
	words, err := finishedByCapability(raws, env.Getenv(EnvEvidenceSourceCase))
	if err != nil {
		return s, gaps, err
	}
	s.Revalidator = withFinishedWords(s.Revalidator, words)
	return s, gaps, nil
}
