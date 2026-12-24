package snapshot

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// ErrDocument is returned for a sealed document this core cannot read or may not write: a version it does not know, or a document that breaks the contract of the version it names.
var ErrDocument = errors.New("snapshot: not a sealed snapshot document this core reads")

var versionRe = regexp.MustCompile(`\A([12])\.[0-9]+\z`)

// ParseSealed reads a sealed snapshot document (the payload of CONTEXT_SNAPSHOT_SEALED) under the contract version the document names: context-snapshot.v1, which a history from before NEU-10
// holds and which is never rewritten, or context-snapshot.v2, which the sealer writes. The classification is returned as written (platform/classname gives its other name). A version of any other
// major is refused, never read as the nearest one (INV-16, INV-21).
func ParseSealed(raw []byte) (Sealed, error) {
	var head struct {
		SchemaVersion string `json:"schema_version"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return Sealed{}, fmt.Errorf("%w: %w", ErrDocument, err)
	}
	major := versionRe.FindStringSubmatch(head.SchemaVersion)
	if major == nil {
		return Sealed{}, fmt.Errorf("%w: its schema_version is not one of context-snapshot.v1 or context-snapshot.v2", ErrDocument)
	}
	var err error
	if major[1] == "1" {
		err = json.Unmarshal(raw, new(contracts.ContextSnapshotV1))
	} else {
		err = json.Unmarshal(raw, new(contracts.ContextSnapshotV2))
	}
	if err != nil {
		return Sealed{}, fmt.Errorf("%w: %w", ErrDocument, err)
	}
	var out Sealed // the members of the two versions are the same; the contract above has refused any other
	if err := json.Unmarshal(raw, &out); err != nil {
		return Sealed{}, fmt.Errorf("%w: %w", ErrDocument, err)
	}
	return out, nil
}

// writable refuses a document the reader would refuse, before anything is appended: a classification outside the closed twelve, or one under its old name (enums.v3, A1067).
func (d Sealed) writable() error {
	raw, err := json.Marshal(d)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrDocument, err)
	}
	_, err = ParseSealed(raw)
	return err
}
