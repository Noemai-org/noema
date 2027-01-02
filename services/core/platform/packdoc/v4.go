package packdoc

import (
	"encoding/json"
	"slices"
	"strings"
)

// pack.v4 is pack.v3 plus a required `channels` (R43, AGENT-15; contracts/README.md). Every read of a pack.v4 document gives what the pack.v3 it extends gives, so a reader learns one more fact, the
// channels, and no other reader changes: asV3 turns a pack of major 4 into that pack.v3 before any other read.

// readMinors4 are the minors of pack.v4 the core reads, each with the minor of pack.v3 it extends. Any other minor is refused, as for pack.v3.
var readMinors4 = map[string]string{"4.0": "3.0", "4.1": "3.1"}

// channelNames are the channels a pack may name (Poppy 3.1).
var channelNames = []string{"agent", "apis", "web"}

// majorFour reports whether the raw document is of major version 4.
func majorFour(raw []byte) bool {
	var head struct {
		SchemaVersion string `json:"schema_version"`
	}
	if strict(raw, &head) != nil {
		return false
	}
	return strings.HasPrefix(head.SchemaVersion, "4.")
}

// Channels returns the channels a pack.v4 names: at least one of agent, apis and web, each once. A pack of any other version, or one that names none, has no channels to give, and is refused.
func Channels(raw []byte) ([]string, error) {
	if !majorFour(raw) {
		return nil, errVersion
	}
	var doc struct {
		SchemaVersion string   `json:"schema_version"`
		Channels      []string `json:"channels"`
	}
	if err := strict(raw, &doc); err != nil {
		return nil, err
	}
	if _, ok := readMinors4[doc.SchemaVersion]; !ok {
		return nil, errVersion
	}
	if len(doc.Channels) == 0 {
		return nil, refusal{"the pack names no channel"}
	}
	seen := map[string]bool{}
	for _, c := range doc.Channels {
		if !slices.Contains(channelNames, c) || seen[c] {
			return nil, refusal{"the pack names a channel twice, or one that is not offered"}
		}
		seen[c] = true
	}
	return slices.Clone(doc.Channels), nil
}

// asV3 returns the pack.v3 a pack.v4 extends: the same members, no `channels`, and the schema_version of the pack.v3 minor. A document of another major is returned as it is. A pack.v4 whose
// channels or minor the core does not read is refused here, so no read of it goes on.
func asV3(raw []byte) ([]byte, error) {
	if !majorFour(raw) {
		return raw, nil
	}
	if _, err := Channels(raw); err != nil {
		return nil, err
	}
	var top object
	if err := strict(raw, &top); err != nil {
		return nil, err
	}
	var version string
	if err := json.Unmarshal(top["schema_version"], &version); err != nil {
		return nil, errVersion
	}
	delete(top, "channels")
	top["schema_version"], _ = json.Marshal(readMinors4[version])
	return json.Marshal(top)
}
