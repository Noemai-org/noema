package modesource

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

// MaxRecordBytes bounds one evidence record file. It is a read bound of this loader, not a safety threshold: a record is one small object (contracts/schemas/capability-evidence-record.v1.json).
const MaxRecordBytes = 65536

// recordFileRe is the name of a record file: the capability's ID and ".json" (the loader checks it is the record's own).
var recordFileRe = regexp.MustCompile(`^([a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+)\.json$`)

// ignored are the two names a directory of records may also hold.
var ignored = map[string]bool{"README.md": true, ".gitkeep": true}

// Evidence is the committed capability evidence records, by capability. The zero value holds none. It is built once by LoadEvidence and never changed: the runtime reads it and cannot write it.
type Evidence struct {
	raw map[string][]byte // by capability ID: the record's file, already checked by modes.ParseEvidenceRecord
}

// Len is the number of records.
func (e Evidence) Len() int { return len(e.raw) }

// For is the record of a capability, or nil. Each call decodes the stored file again, so the caller owns the answer and cannot change what the next caller reads.
func (e Evidence) For(capabilityID string) *contracts.CapabilityEvidenceRecordV1 {
	b, ok := e.raw[capabilityID]
	if !ok {
		return nil
	}
	r, err := modes.ParseEvidenceRecord(b)
	if err != nil {
		return nil // cannot happen: the file was parsed when it was loaded
	}
	return &r
}

// LoadEvidence reads every record of the directory fsys is rooted at. A missing or empty directory holds none, which is the default. Anything else that cannot be read stops the load with an error that
// names the file and never its content (AGENT-13): a record that is wrong is never skipped quietly, because a skipped record would silently leave a capability without its evidence. Each file is
// `<capability id>.json`, holds exactly one record, and is for the capability it is named for.
func LoadEvidence(fsys fs.FS) (Evidence, error) {
	if fsys == nil {
		return Evidence{}, nil
	}
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return Evidence{}, errors.New("modesource: the evidence directory cannot be read")
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	out := Evidence{raw: map[string][]byte{}}
	for _, e := range entries {
		name := e.Name()
		if ignored[name] && e.Type().IsRegular() {
			continue
		}
		m := recordFileRe.FindStringSubmatch(name)
		if m == nil || !e.Type().IsRegular() {
			return Evidence{}, fmt.Errorf("modesource: %q is not an evidence record file named for a capability", name)
		}
		info, err := e.Info()
		if err != nil || info.Size() > MaxRecordBytes {
			return Evidence{}, fmt.Errorf("modesource: %q cannot be read within the bound", name)
		}
		b, err := fs.ReadFile(fsys, name)
		if err != nil || len(b) > MaxRecordBytes {
			return Evidence{}, fmt.Errorf("modesource: %q cannot be read within the bound", name)
		}
		rec, err := modes.ParseEvidenceRecord(b)
		if errors.Is(err, modes.ErrWaiverField) { // A2134: the file is named, the value never
			return Evidence{}, fmt.Errorf("modesource: %q is refused: %w", name, modes.ErrWaiverField)
		}
		if err != nil {
			return Evidence{}, fmt.Errorf("modesource: %q is not a capability evidence record", name)
		}
		if string(rec.CapabilityId) != m[1] || strings.TrimSpace(string(rec.CapabilityId)) == "" {
			return Evidence{}, fmt.Errorf("modesource: %q is a record for another capability than the one it is named for", name)
		}
		out.raw[m[1]] = b
	}
	return out, nil
}
