package main

import (
	"bytes"
	"errors"
	"sort"
	"strings"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/platform/masking"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// compose_explainer_templates.go reads the explainer's templates from the manifest-verified pack (STM-01; A1046, A1047; REQ-EXP-001; INV-14, INV-16, AGENT-16): each locale's template file and
// forbidden-claim list are pinned by the manifest as kind `explanation_templates`, and the masking limit is the one limits file that is exactly masking-limits.v1. Nothing is read a second
// time, and a pack that pins none, or pins no masking limit, gives no templates: the explainer then names the gap and never renders from a default.

var errTemplates = errors.New("cmd/core: the explanation templates cannot be read from the verified pack")

const forbiddenSuffix = ".forbidden.json"

// templatesFromVerified is explainerSeams.Templates over the one verified load of the pack.
func templatesFromVerified(src VerifiedSource) func(Env) (explanation.Templates, map[string][]string, error) {
	return func(env Env) (explanation.Templates, map[string][]string, error) {
		if src == nil {
			return explanation.Templates{}, nil, errTemplates
		}
		v, err := src(env)
		if err != nil || len(v.ExplanationTemplates) == 0 {
			return explanation.Templates{}, nil, errTemplates
		}
		return templatesOfPack(v.ExplanationTemplates, v.Limits)
	}
}

// explanationPrefix names, among the members of a verified pack of a set, the explanation template and forbidden-claim files the manifest pins, by the path it pins them under.
const explanationPrefix = "explanation:"

// membersOfExplanation names the verified explanation files of a pack as members of its verified set (A1538): the same bytes the loader verified, never read a second time.
func membersOfExplanation(files map[string][]byte) map[string][]byte {
	out := make(map[string][]byte, len(files))
	for path, raw := range files {
		out[explanationPrefix+path] = raw
	}
	return out
}

// templatesOfPack reads one pack's templates, each locale's forbidden-claim list and its masking limit from the files the manifest pins. A locale with no list fails closed.
func templatesOfPack(templates, limits map[string][]byte) (explanation.Templates, map[string][]string, error) {
	files, lists := map[string][]byte{}, map[string][]byte{}
	for p, raw := range templates {
		name := p[strings.LastIndex(p, "/")+1:]
		switch {
		case strings.HasSuffix(name, forbiddenSuffix):
			lists[strings.TrimSuffix(name, forbiddenSuffix)] = raw
		case strings.HasSuffix(name, ".json"):
			files[strings.TrimSuffix(name, ".json")] = raw
		default:
			return explanation.Templates{}, nil, errTemplates
		}
	}
	limit, err := maskingLimitsOfFiles(limits)
	if err != nil {
		return explanation.Templates{}, nil, err
	}
	tpl, err := explanation.ParseTemplates(files)
	if err != nil {
		return explanation.Templates{}, nil, errTemplates
	}
	forbidden := make(map[string][]string, len(files))
	for loc := range files {
		raw, ok := lists[loc]
		if !ok {
			return explanation.Templates{}, nil, errTemplates // a locale with no list cannot be validated: it fails closed
		}
		patterns, err := explanation.ParseForbidden(loc, raw)
		if err != nil {
			return explanation.Templates{}, nil, errTemplates
		}
		forbidden[loc] = patterns
	}
	return tpl.WithMaskingLimits(limit), forbidden, nil
}

// templatesFromSets reads the templates of every pack of every tenant's set (A1538), each through the loader's verified members, and merges them by locale: a key two packs hold, one ref under two
// manifests, or two different masking limits is a refusal and never an override; the forbidden lists of a locale are the union; a pack that pins no template adds none. No file is read a second time.
func templatesFromSets(sets map[string]packset.Set) (explanation.Templates, map[string][]string, error) {
	seen := map[string]string{} // ref to the manifest hash it was read under
	var refs []string
	owner := map[string]packset.Set{}
	tenants := make([]string, 0, len(sets))
	for tenant := range sets {
		tenants = append(tenants, tenant)
	}
	sort.Strings(tenants)
	for _, tenant := range tenants {
		for _, l := range sets[tenant].Loaded() {
			if hash, ok := seen[l.Ref]; ok {
				if hash != l.ManifestSHA256 {
					return explanation.Templates{}, nil, errTemplates
				}
				continue
			}
			seen[l.Ref] = l.ManifestSHA256
			owner[l.Ref] = sets[tenant]
			refs = append(refs, l.Ref)
		}
	}
	sort.Strings(refs)
	var merged explanation.Templates
	union := map[string][]string{}
	var limit masking.Limits
	n := 0
	for _, ref := range refs {
		set := owner[ref]
		templates, limits := map[string][]byte{}, map[string][]byte{}
		for _, name := range set.MemberNames(ref) {
			raw, _ := set.Member(ref, name)
			switch {
			case strings.HasPrefix(name, explanationPrefix):
				templates[strings.TrimPrefix(name, explanationPrefix)] = raw
			case strings.HasPrefix(name, "limits:"):
				limits[strings.TrimPrefix(name, "limits:")] = raw
			}
		}
		if len(templates) == 0 {
			continue
		}
		tpl, forbidden, err := templatesOfPack(templates, limits)
		if err != nil {
			return explanation.Templates{}, nil, err
		}
		pl, err := maskingLimitsOfFiles(limits)
		if err != nil {
			return explanation.Templates{}, nil, err
		}
		if n == 0 {
			merged, limit = tpl, pl
		} else {
			if pl != limit {
				return explanation.Templates{}, nil, errTemplates
			}
			if merged, err = merged.Merge(tpl); err != nil {
				return explanation.Templates{}, nil, errTemplates
			}
		}
		n++
		for loc, patterns := range forbidden {
			for _, p := range patterns {
				if !containsString(union[loc], p) {
					union[loc] = append(union[loc], p)
				}
			}
		}
	}
	if n == 0 {
		return explanation.Templates{}, nil, errTemplates
	}
	return merged, union, nil
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// maskingLimitsOfFiles is the one limits file that is exactly masking-limits.v1. None, or more than one, is an error.
func maskingLimitsOfFiles(limits map[string][]byte) (masking.Limits, error) {
	var found masking.Limits
	n := 0
	for _, path := range sortedKeys(limits) {
		if l, err := masking.Load(bytes.NewReader(limits[path])); err == nil {
			found = l
			n++
		}
	}
	if n != 1 {
		return masking.Limits{}, errTemplates
	}
	return found, nil
}
