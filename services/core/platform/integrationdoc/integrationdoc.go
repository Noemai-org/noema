// Package integrationdoc reads an integration contract of major 3 and answers one question for a capability id: what is its consequence class, and has it a callable path (PCK-07, finding D7;
// REQ-CAP-002, REQ-CAP-007; INV-05, INV-14; BD-08; A1073, A2384). The class table is the contract's `capability_classes`; the core holds no table of its own.
//
// The JSON Schema cannot say that a capability id appears once, nor that every capability a WRITE credential names has a class, nor that none of them originates a value transfer. Load refuses
// each of those. A capability with no class is prohibited, and one of class ORIGINATES_VALUE_TRANSFER has no adapter and no callable path: Callable is false for both.
package integrationdoc

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// Class is the consequence class of a capability (A1073, with NO_VALUE_TRANSFER as the third class: OD-P-183 item 3).
type Class string

const (
	TransfersValue          Class = Class(contracts.IntegrationContractV3CapabilityClassesItemConsequenceClassTRANSFERSVALUE)
	OriginatesValueTransfer Class = Class(contracts.IntegrationContractV3CapabilityClassesItemConsequenceClassORIGINATESVALUETRANSFER)
	NoValueTransfer         Class = Class(contracts.IntegrationContractV3CapabilityClassesItemConsequenceClassNOVALUETRANSFER)
)

var (
	// ErrVersion is returned for a document that is not of major 3.
	ErrVersion = errors.New("integrationdoc: the document is not an integration contract of major 3")
	// ErrNoClasses is returned for a document with no capability class table.
	ErrNoClasses = errors.New("integrationdoc: the document has no capability classes")
	// ErrDuplicateClass is returned when a capability id is listed twice.
	ErrDuplicateClass = errors.New("integrationdoc: a capability is listed twice in the capability classes")
	// ErrWriteHasNoClass is returned when a WRITE credential names a capability that has no class.
	ErrWriteHasNoClass = errors.New("integrationdoc: a WRITE credential names a capability that has no class")
	// ErrWriteOriginatesValueTransfer is returned when a WRITE credential names a capability of class ORIGINATES_VALUE_TRANSFER (BD-08, INV-05).
	ErrWriteOriginatesValueTransfer = errors.New("integrationdoc: a WRITE credential names a capability that originates a value transfer")
)

// Document is a loaded integration contract: its capability classes.
type Document struct {
	classes map[string]Class
}

// Load reads and checks a document. It refuses what ErrVersion, ErrNoClasses, ErrDuplicateClass, ErrWriteHasNoClass and ErrWriteOriginatesValueTransfer name, and any document the generated
// type refuses (an unknown member, an unknown class).
func Load(raw []byte) (*Document, error) {
	var doc contracts.IntegrationContractV3
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("integrationdoc: %w", err)
	}
	if !strings.HasPrefix(doc.SchemaVersion, "3.") {
		return nil, ErrVersion
	}
	if len(doc.CapabilityClasses) == 0 {
		return nil, ErrNoClasses
	}
	d := &Document{classes: make(map[string]Class, len(doc.CapabilityClasses))}
	for _, c := range doc.CapabilityClasses {
		id := string(c.CapabilityId)
		if _, dup := d.classes[id]; dup {
			return nil, fmt.Errorf("%w: %s", ErrDuplicateClass, id)
		}
		d.classes[id] = Class(c.ConsequenceClass)
	}
	for _, cred := range doc.Credentials {
		var w struct {
			Kind                string   `json:"kind"`
			AllowedCapabilities []string `json:"allowed_capabilities"`
		}
		if err := json.Unmarshal(cred, &w); err != nil {
			return nil, fmt.Errorf("integrationdoc: a credential: %w", err)
		}
		if w.Kind != "WRITE" {
			continue
		}
		for _, id := range w.AllowedCapabilities {
			switch c, ok := d.classes[id]; {
			case !ok:
				return nil, fmt.Errorf("%w: %s", ErrWriteHasNoClass, id)
			case c == OriginatesValueTransfer:
				return nil, fmt.Errorf("%w: %s", ErrWriteOriginatesValueTransfer, id)
			}
		}
	}
	return d, nil
}

// ClassOf returns the class of a capability, and false when the contract does not list it.
func (d *Document) ClassOf(capabilityID string) (Class, bool) {
	if d == nil {
		return "", false
	}
	c, ok := d.classes[capabilityID]
	return c, ok
}

// Callable says whether a capability has a callable path at all: it is listed, and it does not originate a value transfer. It is no grant, and no permission to write: Trust and the grant decide
// that. A capability that is not listed, and one of class ORIGINATES_VALUE_TRANSFER, are prohibited (BD-08).
func (d *Document) Callable(capabilityID string) bool {
	c, ok := d.ClassOf(capabilityID)
	return ok && c != OriginatesValueTransfer
}
