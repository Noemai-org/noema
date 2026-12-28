package confirm

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

// The pack's approval-evidence policy (TRU-15; A1774, A1755; REQ-TRU-009, AGENT-16). It lives in the pack's own optional document (`limits/approval_evidence.json`, schema
// `packs/schemas/approval_evidence.v1.json`) and has no default in code: with no document the policy is empty, and an empty policy refuses every approval (CheckEvidence, ErrEvidencePolicy).

// ErrPolicyFile is returned for a document that is present and cannot be read as the policy. The reason names the member, never a value.
var ErrPolicyFile = errors.New("confirm: the approval-evidence document cannot be read")

type policyFile struct {
	SchemaVersion string   `json:"schema_version"`
	PackID        string   `json:"pack_id"`
	Label         string   `json:"label"`
	Owner         string   `json:"owner"`
	ValuesVersion *int64   `json:"values_version"`
	Source        string   `json:"source"`
	MaxAgeSeconds *int64   `json:"max_age_seconds"`
	AllowedAMR    []string `json:"allowed_amr"`
	PossessionAMR []string `json:"possession_amr"`
	Channel       *string  `json:"channel"`
}

func policyRefuse(why string) error { return fmt.Errorf("%w: %s", ErrPolicyFile, why) }

// LoadEvidencePolicy reads the policy from the verified pack's files (the bytes the manifest pinned, by pinned path). No path, or a path the manifest does not pin, is no document: the policy
// is empty and every approval is refused. A document that is present but is not valid for wantPackID is an error: the core must not start with a half-read policy.
//
// schemaMaxAgeSeconds is the maximum that `packs/schemas/approval_evidence.v1.json` states for max_age_seconds, handed in by the composition (cmd/core), because a decision package holds no number
// (lint: threshold-literal; AGENT-16). It is the schema's own bound, not a limit set here. The loader holds the document to it, so a value the schema refuses is never read. A bound that is not positive
// refuses every document (fail closed).
func LoadEvidencePolicy(files map[string][]byte, path, wantPackID string, schemaMaxAgeSeconds int64) (EvidencePolicy, error) {
	if path == "" {
		return EvidencePolicy{}, nil
	}
	raw, ok := files[path]
	if !ok {
		return EvidencePolicy{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var f policyFile
	if err := dec.Decode(&f); err != nil {
		return EvidencePolicy{}, policyRefuse("not one JSON document of the schema's members")
	}
	if _, err := dec.Token(); err != io.EOF {
		return EvidencePolicy{}, policyRefuse("more than one JSON document")
	}
	switch {
	case f.SchemaVersion != "1.0":
		return EvidencePolicy{}, policyRefuse("schema_version")
	case f.PackID != wantPackID:
		return EvidencePolicy{}, policyRefuse("pack_id is not this pack's")
	case f.Owner != "Founder" || (f.Label != "SYNTHETIC" && f.Label != "VALIDATED") || f.Source == "" || f.ValuesVersion == nil || *f.ValuesVersion < 1:
		return EvidencePolicy{}, policyRefuse("header")
	case f.MaxAgeSeconds == nil || *f.MaxAgeSeconds < 1 || *f.MaxAgeSeconds > schemaMaxAgeSeconds:
		return EvidencePolicy{}, policyRefuse("max_age_seconds")
	}
	pol := EvidencePolicy{MaxAge: time.Duration(*f.MaxAgeSeconds) * time.Second, AllowedAMR: f.AllowedAMR, PossessionAMR: f.PossessionAMR}
	if !pol.valid() {
		return EvidencePolicy{}, policyRefuse("factors")
	}
	if f.Channel != nil {
		if !channelRe.MatchString(*f.Channel) {
			return EvidencePolicy{}, policyRefuse("channel")
		}
		pol.Channel = *f.Channel
	}
	return pol, nil
}
