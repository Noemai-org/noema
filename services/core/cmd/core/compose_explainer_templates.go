package main

import (
	"bytes"
	"errors"
	"strings"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/platform/masking"
	"github.com/Noemai-org/noema/services/core/platform/packload"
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
		files, lists := map[string][]byte{}, map[string][]byte{}
		for p, raw := range v.ExplanationTemplates {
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
		limit, err := maskingLimitsOf(v)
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
}

// maskingLimitsOf is the one limits file of the pack that is exactly masking-limits.v1. None, or more than one, is an error.
func maskingLimitsOf(v packload.Pack) (masking.Limits, error) {
	var found masking.Limits
	n := 0
	for _, path := range sortedKeys(v.Limits) {
		if l, err := masking.Load(bytes.NewReader(v.Limits[path])); err == nil {
			found = l
			n++
		}
	}
	if n != 1 {
		return masking.Limits{}, errTemplates
	}
	return found, nil
}
