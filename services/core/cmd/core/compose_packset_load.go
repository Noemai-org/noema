package main

// compose_packset_load.go is the per-ref manifest loader of the tenant pack set (TRU-19, N16; REQ-TRU-016, REQ-TRU-013, REQ-OPS-003; INV-14, INV-16; AGENT-13, AGENT-16). It loads a bound
// pack from `<NOEMA_PACK_SET_ROOT>/<pack_ref>` through its manifest (platform/packload: every file pinned by its SHA-256) and returns what it verified with the SHA-256 of the manifest it read;
// trust/packset checks that hash against the tenant's binding. The manifest must name the pack the ref names, `<vertical>.manifest` (A1201): the id comes from the binding, never a fixed one.
// A pack that does not verify, a manifest that names another pack, a ref that is not a plain `<vertical>@<version>` or a missing setting gives no pack. The manifest path and the
// size bound are the single pack's own settings (NOEMA_PACK_MANIFEST, NOEMA_PACK_MAX_BYTES); the root is the one new setting, and it has no default. No error carries a root, a path or a pack's content.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// EnvPackSetRoot is the directory whose sub-directories are the packs a tenant can be bound to, each named by its pack_ref (`<vertical>@<version>`), each holding the manifest at NOEMA_PACK_MANIFEST.
const EnvPackSetRoot = "NOEMA_PACK_SET_ROOT"

// EnvPackSetManifests maps each ref to the manifest of its pack (A1180, A1187(2)): space-separated `<ref>=<path>` entries, each path relative to that pack's own mount `<NOEMA_PACK_SET_ROOT>/<ref>`.
// It only LOCATES a manifest: the SHA-256 of the manifest found there must be the tenant's binding (trust/packset), and a path that leaves the mount is refused. No default. Given, it replaces
// NOEMA_PACK_MANIFEST for the loader and a ref it does not map is refused; absent, NOEMA_PACK_MANIFEST names the one manifest path of every ref as before.
const EnvPackSetManifests = "NOEMA_PACK_SET_MANIFESTS"

// errPackSetNotConfigured is the named gap of a pack set whose settings are not (all) given. Its text is fixed and carries no value; a partial set names the missing settings.
var errPackSetNotConfigured = errors.New("cmd/core: the tenant pack set is not available: its settings are not given")

// plainRef is the one form a ref may have before a path is formed from it: no separator, no dot and no control character (the same form as the database's check).
var plainRef = regexp.MustCompile(`\A[a-z][a-z0-9_]*@[1-9][0-9]{0,8}\z`)

// manifestIDSuffix makes a vertical into the id of its manifest (manifest.v2, A1190): the ref `x@1` is loaded only through a manifest whose id is `x.manifest` (A1201).
const manifestIDSuffix = ".manifest"

// dirPackLoader loads packs from sub-directories of a root.
type dirPackLoader struct {
	root, manifest string
	manifests      map[string]string // by ref, from EnvPackSetManifests; nil when the setting is absent
	bound          int64
}

// errManifestsSetting is the fixed text of a malformed EnvPackSetManifests: it names the setting and never a value (AGENT-13).
var errManifestsSetting = fmt.Errorf("cmd/core: %s is malformed: each entry is `<ref>=<path inside the pack's mount>`, a ref at most once", EnvPackSetManifests)

// parseManifests reads EnvPackSetManifests. A path must be a plain relative path (io/fs.ValidPath: no `..`, no leading or trailing slash, no empty or `.` component), so it cannot leave the
// pack's mount; the mount itself is also opened as a root (platform/packload), which refuses a link that points out of it.
func parseManifests(raw string) (map[string]string, error) {
	out := map[string]string{}
	for _, entry := range strings.Fields(raw) {
		ref, path, ok := strings.Cut(entry, "=")
		if !ok || !plainRef.MatchString(ref) || path == "." || !fs.ValidPath(path) {
			return nil, errManifestsSetting
		}
		if _, dup := out[ref]; dup {
			return nil, errManifestsSetting
		}
		out[ref] = path
	}
	if len(out) == 0 {
		return nil, errManifestsSetting
	}
	return out, nil
}

var _ packSetLoader = dirPackLoader{}

// newDirPackLoader reads the three settings. None given is the gap; some given names the others, never a value.
func newDirPackLoader(env Env) (dirPackLoader, error) {
	if env.Getenv == nil || env.Getenv(EnvPackSetRoot) == "" {
		return dirPackLoader{}, errPackSetNotConfigured
	}
	root, manifest, given := env.Getenv(EnvPackSetRoot), env.Getenv(EnvPackManifest), env.Getenv(EnvPackMaxBytes)
	var manifests map[string]string
	if raw := env.Getenv(EnvPackSetManifests); raw != "" {
		var err error
		if manifests, err = parseManifests(raw); err != nil {
			return dirPackLoader{}, err
		}
	}
	var missing []string
	if manifest == "" && manifests == nil {
		missing = append(missing, EnvPackManifest+" or "+EnvPackSetManifests)
	}
	if given == "" {
		missing = append(missing, EnvPackMaxBytes)
	}
	if len(missing) > 0 {
		return dirPackLoader{}, fmt.Errorf("%w: missing %s", errPackSetNotConfigured, strings.Join(missing, ", "))
	}
	bound, err := packBound(env, given)
	if err != nil {
		return dirPackLoader{}, err
	}
	return dirPackLoader{root: root, manifest: manifest, manifests: manifests, bound: bound}, nil
}

// Load loads and verifies the pack with this ref.
func (l dirPackLoader) Load(ref string) (packset.Verified, error) {
	if !plainRef.MatchString(ref) {
		return packset.Verified{}, fmt.Errorf("%w: a ref", packset.ErrMalformed)
	}
	manifest := l.manifest
	if l.manifests != nil {
		var mapped bool
		if manifest, mapped = l.manifests[ref]; !mapped {
			return packset.Verified{}, fmt.Errorf("cmd/core: the pack %s has no manifest in %s", ref, EnvPackSetManifests)
		}
	}
	vertical, _, _ := strings.Cut(ref, "@")
	p, err := packload.LoadAs(filepath.Join(l.root, ref), manifest, vertical+manifestIDSuffix, l.bound)
	if err != nil {
		return packset.Verified{}, fmt.Errorf("cmd/core: the pack %s cannot be loaded: %w", ref, err)
	}
	locales, err := localesOf(p.Pack)
	if err != nil {
		return packset.Verified{}, fmt.Errorf("cmd/core: the pack %s declares its locales in a shape that cannot be read", ref)
	}
	return packset.Verified{Ref: ref, ManifestSHA256: p.ManifestSHA256, Members: membersOf(p), Locales: locales}, nil
}

// localesOf reads the codes a pack declares in its understanding.locales, in its order. A pack with no understanding section, or none declared, gives none: it carries no locale constraint. A pack
// that cannot be read fails the load: an unreadable declaration never reads as no constraint.
func localesOf(pack []byte) ([]string, error) {
	var p struct {
		Understanding struct {
			Locales []struct {
				Code string `json:"code"`
			} `json:"locales"`
		} `json:"understanding"`
	}
	if err := json.Unmarshal(pack, &p); err != nil {
		return nil, err
	}
	var out []string
	for _, l := range p.Understanding.Locales {
		out = append(out, l.Code)
	}
	return out, nil
}

// membersOf names the verified bytes of a pack by member. The names are the pack's own and mean nothing across packs; trust/packset reads them only through an exact ref.
func membersOf(p packload.Pack) map[string][]byte {
	out := map[string][]byte{}
	for name, b := range map[string][]byte{"pack": p.Pack, "evidence_mapping": p.EvidenceMapping, "recon_rules": p.ReconRules, "priority_routing": p.PriorityRouting,
		"recipient_matcher": p.RecipientMatcher, "injection_patterns": p.InjectionPatterns, packetLabelsMember: p.PacketLabels, vocabularyMember: p.ExplanationVocabulary} {
		if b != nil {
			out[name] = b
		}
	}
	for name, id := range map[string]string{"evidence_mapping_id": p.EvidenceMappingID, "recon_rule_set_id": p.ReconRuleSetID} { // the ids the manifest pinned the two files under (A1361: each pack builds its own mapping and rule set)
		if id != "" {
			out[name] = []byte(id)
		}
	}
	for name, raw := range membersOfExplanation(p.ExplanationTemplates) { // the verified template and forbidden-claim files the manifest pins (A1538)
		out[name] = raw
	}
	paths := make([]string, 0, len(p.ActionGraphs)+len(p.Limits))
	for path := range p.ActionGraphs {
		paths = append(paths, "graph:"+path)
	}
	for path := range p.Limits {
		paths = append(paths, "limits:"+path)
	}
	sort.Strings(paths)
	for _, n := range paths {
		kind, path, _ := strings.Cut(n, ":")
		if kind == "graph" {
			out[n] = p.ActionGraphs[path]
		} else {
			out[n] = p.Limits[path]
		}
	}
	return out
}
