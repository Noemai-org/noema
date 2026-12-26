package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Noemai-org/noema/services/core/trust/intakeadapters"
)

// compose_policyversions.go gives the core the documents of other versions of a loaded pack's policy (TRU-08, US-08; REQ-TRU-004, INV-16, INV-26; D8, A297). A tenant's policy changes by a publication,
// and Trust evaluates the version in force and the one in force at admission; it holds only the loaded pack's version, so a publication of any other stopped every decision of the tenant until a
// restart. A file here publishes nothing and changes no rule by itself: a document is evaluated only when the tenant's operator has published that version with that document's hash (A413).

// EnvPolicyPackFiles names the pack files that carry other versions of a loaded pack's policy: absolute paths, separated by spaces. Optional, with no default; each is read up to NOEMA_PACK_MAX_BYTES.
const EnvPolicyPackFiles = "NOEMA_POLICY_PACK_FILES"

// policyVersions reads the files. All are read or none: a file that is missing, too large, given twice or without a policy is an error, which names the setting and never a path (AGENT-13).
func policyVersions(env Env) ([][]byte, error) {
	if env.Getenv == nil || env.Getenv(EnvPolicyPackFiles) == "" {
		return nil, nil
	}
	paths := strings.Fields(env.Getenv(EnvPolicyPackFiles))
	bound, err := wholeNumber(env, EnvPackMaxBytes, " of bytes")
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 || env.ReadFile == nil {
		return nil, fmt.Errorf("cmd/core: %s names no file", EnvPolicyPackFiles)
	}
	out := make([][]byte, 0, len(paths))
	for i, path := range paths {
		if !filepath.IsAbs(path) || slices.Contains(paths[:i], path) {
			return nil, fmt.Errorf("cmd/core: entry %d of %s is not an absolute path given once", i, EnvPolicyPackFiles)
		}
		raw, err := env.ReadFile(path)
		if err != nil || int64(len(raw)) > bound || policyOfPack(raw) == "" {
			return nil, fmt.Errorf("cmd/core: entry %d of %s cannot be read as a pack within %s", i, EnvPolicyPackFiles, EnvPackMaxBytes)
		}
		out = append(out, raw)
	}
	return out, nil
}

// policyOfPack is the policy_id a pack file declares, or empty.
func policyOfPack(pack []byte) string {
	var p struct {
		Policy struct {
			ID string `json:"policy_id"`
		} `json:"policy"`
	}
	if json.Unmarshal(pack, &p) != nil {
		return ""
	}
	return p.Policy.ID
}

// policyBook is the policy of one pack with the other versions of the same policy. The book itself refuses a version given twice and a document with another vocabulary.
func policyBook(own []byte, others [][]byte) (*intakeadapters.PolicyBook, error) {
	packs, id := [][]byte{own}, policyOfPack(own)
	for _, o := range others {
		if policyOfPack(o) == id {
			packs = append(packs, o)
		}
	}
	return intakeadapters.LoadPolicyBook(packs...)
}

// servesAPolicy refuses a document of a policy that no loaded pack has: it would be held for nothing, and the setting is wrong.
func servesAPolicy(versions, loaded [][]byte) error {
	for _, v := range versions {
		if !slices.ContainsFunc(loaded, func(p []byte) bool { return policyOfPack(p) == policyOfPack(v) }) {
			return errors.New("cmd/core: " + EnvPolicyPackFiles + " names a pack whose policy no loaded pack has")
		}
	}
	return nil
}
