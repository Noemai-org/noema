package packload

import (
	"errors"
	"io/fs"
	"regexp"
	"strings"
)

// ErrManifests is a malformed list of a pack set's manifests. It carries no value (AGENT-13).
var ErrManifests = errors.New("packload: each entry is `<ref>=<path inside the pack's mount>`, a ref at most once")

var plainRef = regexp.MustCompile(`\A[a-z][a-z0-9_]*@[1-9][0-9]{0,8}\z`)

// PlainRef reports whether ref has the one form a pack ref may have before a path is formed from it: no separator, no dot and no control character (the same form as the database's check).
func PlainRef(ref string) bool { return plainRef.MatchString(ref) }

// ParseManifests reads the setting that locates the manifest of each pack of a set (A1180, A1187 (2)): `<ref>=<path>` entries with a space between them. A path must be a plain relative path (io/fs.ValidPath: no `..`,
// no leading or trailing slash, no empty or `.` component), so it cannot leave the pack's mount; Load opens the mount as a root, which refuses a link that points out of it. It only locates: whether a pack is the
// bound one is its manifest's hash, which the caller compares.
func ParseManifests(raw string) (map[string]string, error) {
	out := map[string]string{}
	for _, entry := range strings.Fields(raw) {
		ref, path, ok := strings.Cut(entry, "=")
		if !ok || !PlainRef(ref) || path == "." || !fs.ValidPath(path) {
			return nil, ErrManifests
		}
		if _, dup := out[ref]; dup {
			return nil, ErrManifests
		}
		out[ref] = path
	}
	if len(out) == 0 {
		return nil, ErrManifests
	}
	return out, nil
}
