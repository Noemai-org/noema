package awskms

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"time"
)

const errPrefix = "awskms: "

const documentVersion = "1.0"

// MaxRotationInterval is the ceiling of the rotation interval: a quarter, the Founder's A2146 under SoT §47.4 "at least quarterly" (A1899). It is a ceiling, never a value: the interval in force is the
// setting the Founder chose, and a document that leaves it out is refused.
const MaxRotationInterval = 90 * 24 * time.Hour

// RotationPolicy is the rotation interval in force and where it came from. It has no default.
type RotationPolicy struct {
	// Label says where the values come from. "SYNTHETIC" marks bench values, which a real tenant refuses.
	Label string
	// Interval is the longest an active signing key may be in force.
	Interval time.Duration
	// Source says who chose it, for example the ruling that recorded the choice.
	Source string
}

type policyDocument struct {
	SchemaVersion *string `json:"schema_version"`
	Label         *string `json:"label"`
	Days          *int64  `json:"rotation_interval_days"`
	Source        *string `json:"source"`
}

// LoadRotationPolicy reads the policy from a document. Every member is required; an unknown member, a duplicate, trailing data, a value that is not a whole number of days above zero and at most the ceiling
// are refused.
func LoadRotationPolicy(data []byte) (RotationPolicy, error) {
	if hasDuplicateMember(data) {
		return RotationPolicy{}, errors.New(errPrefix + "the rotation policy document is not valid")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var d policyDocument
	if err := dec.Decode(&d); err != nil {
		return RotationPolicy{}, errors.New(errPrefix + "the rotation policy document is not valid")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return RotationPolicy{}, errors.New(errPrefix + "the rotation policy document has data after its end")
	}
	switch {
	case d.SchemaVersion == nil || *d.SchemaVersion != documentVersion:
		return RotationPolicy{}, errors.New(errPrefix + "the rotation policy has no supported schema_version")
	case d.Label == nil || *d.Label == "" || d.Source == nil || *d.Source == "":
		return RotationPolicy{}, errors.New(errPrefix + "the rotation policy needs a label and a source")
	case d.Days == nil:
		return RotationPolicy{}, errors.New(errPrefix + "the rotation interval is required and has no default")
	case *d.Days < 1 || *d.Days > int64(MaxRotationInterval/(24*time.Hour)):
		return RotationPolicy{}, errors.New(errPrefix + "the rotation interval is above zero and at most the ceiling")
	}
	return RotationPolicy{Label: *d.Label, Interval: time.Duration(*d.Days) * 24 * time.Hour, Source: *d.Source}, nil
}

// Check refuses a policy a real tenant may not run on: bench values labelled SYNTHETIC.
func (p RotationPolicy) Check(realTenant bool) error {
	if p.Interval <= 0 || p.Interval > MaxRotationInterval {
		return errors.New(errPrefix + "the rotation interval is not set")
	}
	if realTenant && p.Label == "SYNTHETIC" {
		return errors.New(errPrefix + "a real tenant does not run on a rotation policy labelled SYNTHETIC")
	}
	return nil
}

// hasDuplicateMember is true when a JSON object (at any depth) names a member twice: the standard decoder keeps the last one silently, which would let a second value override the first.
func hasDuplicateMember(data []byte) bool {
	dec := json.NewDecoder(bytes.NewReader(data))
	var walk func() bool
	walk = func() bool {
		tok, err := dec.Token()
		if err != nil {
			return false
		}
		d, ok := tok.(json.Delim)
		if !ok {
			return false
		}
		switch d {
		case '{':
			seen := map[string]bool{}
			for dec.More() {
				k, err := dec.Token()
				if err != nil {
					return false
				}
				name, _ := k.(string)
				if seen[name] {
					return true
				}
				seen[name] = true
				if walk() {
					return true
				}
			}
			_, _ = dec.Token()
		case '[':
			for dec.More() {
				if walk() {
					return true
				}
			}
			_, _ = dec.Token()
		}
		return false
	}
	return walk()
}
