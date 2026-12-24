package finality

// ParseLimits reads the fin pack's governed-write limits file (PCK-08; A873, A893; REQ-TRU-014, REQ-TRU-015; INV-32, AGENT-16): the verified bytes packload returns for the `limits` entry the
// manifest pins. The file is the Founder's data with an owner and a version; this reader holds no value and fills no gap. It refuses the whole file, and returns the zero set, which admits nothing,
// for any member that is missing, repeated, unknown or spelled in another letter case, a number that is not a plain integer, a duration that is not whole seconds, and a set of more than one
// unit. The pack's own name is not read here (INV-14); the manifest has pinned the file to its pack.
//
// The member names `amount_minor` and `currency` are the file's own (packs/schemas, version 1 of the limits file, which declares its unit as a currency code of three capitals); they are read
// in one place, magnitudeDoc, into a Magnitude's Value and Unit (A1069, D3). The reader above that place knows only a unit. A limits file that declares a unit that is not a currency code
// needs a new version of that file (a pack change, not this package's).

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"time"
)

// GovernedLimits is what the file says, in the units the checks use: magnitudes in integers of one unit, durations in whole seconds.
type GovernedLimits struct {
	Limits                    Limits
	Envelope                  int64 // the residual-risk envelope: the most open exposure one tenant may carry, in the unit of the limits
	RevocabilityWindowSeconds int64
	LateArrivalWatchSeconds   int64
	ContactCoolingOffSeconds  int64
	ValuesVersion             int64
}

// magnitudeDoc is the one place where the file's member names meet the package's: `amount_minor` is the Value and `currency` the Unit.
type magnitudeDoc struct {
	Value json.RawMessage `json:"amount_minor"`
	Unit  *string         `json:"currency"`
}

type limitsDoc struct {
	SchemaVersion *string         `json:"schema_version"`
	Label         *string         `json:"label"`
	Owner         *string         `json:"owner"`
	ValuesVersion json.RawMessage `json:"values_version"`
	Source        *string         `json:"source"`
	PackID        *string         `json:"pack_id"`

	RemediesPerPrincipal *struct {
		MaxCount json.RawMessage `json:"max_count"`
		MaxValue *magnitudeDoc   `json:"max_value"`
	} `json:"remedies_per_principal_per_day"`
	ValuePerTenant *magnitudeDoc   `json:"value_per_tenant_per_day"`
	Revocability   json.RawMessage `json:"revocability_window_ms"`
	LateWatch      json.RawMessage `json:"late_arrival_watch_ms"`
	StepUp         json.RawMessage `json:"approver_step_up_max_age_ms"`
	CoolingOff     json.RawMessage `json:"contact_cooling_off_ms"`
	Approval       *struct {
		ConfirmAbove *magnitudeDoc   `json:"confirm_strictly_above"`
		ValidMs      json.RawMessage `json:"approval_validity_ms"`
	} `json:"approval"`
	Envelope *struct {
		OpenExposure *magnitudeDoc `json:"open_exposure_per_tenant"`
	} `json:"residual_risk_envelope"`
}

// limitsMembers are the member names of the file, byte for byte. encoding/json matches a field without regard to letter case, so every key must be one of these exactly.
var limitsMembers = map[string]bool{
	"schema_version": true, "pack_id": true, "label": true, "owner": true, "values_version": true, "source": true,
	"remedies_per_principal_per_day": true, "max_count": true, "max_value": true, "amount_minor": true, "currency": true,
	"value_per_tenant_per_day": true, "revocability_window_ms": true, "late_arrival_watch_ms": true, "approver_step_up_max_age_ms": true, "contact_cooling_off_ms": true,
	"approval": true, "confirm_strictly_above": true, "approval_validity_ms": true, "residual_risk_envelope": true, "open_exposure_per_tenant": true,
}

const (
	limitsSchemaVersion = "1.0"
	limitsLabel         = "SYNTHETIC"
	limitsOwner         = "Founder"
	msPerSecond         = int64(time.Second / time.Millisecond)
	maxSafeText         = "9007199254740991" // 2^53-1, compared as text so that no numeric literal is read as a threshold
)

var (
	plainInt = regexp.MustCompile(`\A(0|[1-9][0-9]*)\z`)
	unitCode = regexp.MustCompile(`\A[A-Z]{3}\z`)
)

// ParseLimits is the reader. Every refusal is ErrLimits.
func ParseLimits(raw []byte) (GovernedLimits, error) {
	if badMembers(raw) {
		return GovernedLimits{}, ErrLimits
	}
	var doc limitsDoc
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return GovernedLimits{}, ErrLimits
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return GovernedLimits{}, ErrLimits
	}
	g, ok := doc.build()
	if !ok || g.Limits.Validate() != nil {
		return GovernedLimits{}, ErrLimits
	}
	return g, nil
}

// build turns the decoded file into the set, or reports that a member is missing or not what the file's schema says.
func (d limitsDoc) build() (GovernedLimits, bool) {
	if d.SchemaVersion == nil || *d.SchemaVersion != limitsSchemaVersion || d.Label == nil || *d.Label != limitsLabel || d.Owner == nil || *d.Owner != limitsOwner ||
		d.Source == nil || d.PackID == nil || d.RemediesPerPrincipal == nil || d.ValuePerTenant == nil || d.Approval == nil || d.Envelope == nil {
		return GovernedLimits{}, false
	}
	version, vOK := integer(d.ValuesVersion, 1)
	count, cOK := integer(d.RemediesPerPrincipal.MaxCount, 1)
	revocability, rOK := seconds(d.Revocability)
	watch, wOK := seconds(d.LateWatch)
	stepUp, sOK := seconds(d.StepUp)
	cooling, kOK := seconds(d.CoolingOff)
	valid, aOK := seconds(d.Approval.ValidMs)
	if !vOK || !cOK || !rOK || !wOK || !sOK || !kOK || !aOK {
		return GovernedLimits{}, false
	}
	perPrincipal, unit, ok1 := d.RemediesPerPrincipal.MaxValue.magnitude()
	perTenant, unit2, ok2 := d.ValuePerTenant.magnitude()
	above, unit3, ok3 := d.Approval.ConfirmAbove.magnitude()
	envelope, unit4, ok4 := d.Envelope.OpenExposure.magnitude()
	if !ok1 || !ok2 || !ok3 || !ok4 || unit != unit2 || unit != unit3 || unit != unit4 {
		return GovernedLimits{}, false
	}
	return GovernedLimits{
		Limits: Limits{Unit: unit, ApprovalAbove: above, ApprovalValiditySeconds: valid, StepUpMaxAgeSeconds: stepUp,
			PrincipalRemediesPerDay: count, PrincipalMagnitudePerDay: perPrincipal, TenantMagnitudePerDay: perTenant, WatchWindowSeconds: watch},
		Envelope: envelope, RevocabilityWindowSeconds: revocability, LateArrivalWatchSeconds: watch, ContactCoolingOffSeconds: cooling, ValuesVersion: version,
	}, true
}

// magnitude is the value and its unit; both are needed, the value is at least one and the unit is three capitals (the file's declared form, see ParseLimits).
func (m *magnitudeDoc) magnitude() (int64, string, bool) {
	if m == nil || m.Unit == nil || !unitCode.MatchString(*m.Unit) {
		return 0, "", false
	}
	n, ok := integer(m.Value, 1)
	return n, *m.Unit, ok
}

// integer reads a plain JSON integer (no sign, fraction, exponent, quote or leading zero) of at least min and at most 2^53-1.
func integer(raw json.RawMessage, min int64) (int64, bool) {
	if !plainInt.Match(raw) {
		return 0, false
	}
	if len(raw) > len(maxSafeText) || (len(raw) == len(maxSafeText) && string(raw) > maxSafeText) {
		return 0, false
	}
	n, err := json.Number(raw).Int64()
	if err != nil || n < min {
		return 0, false
	}
	return n, true
}

// seconds reads a duration in milliseconds that is a whole number of seconds, at least one.
func seconds(raw json.RawMessage) (int64, bool) {
	ms, ok := integer(raw, msPerSecond)
	if !ok || ms%msPerSecond != 0 {
		return 0, false
	}
	return ms / msPerSecond, true
}

// badMembers reports whether any object in the document names a member twice, or names one that is not exactly a defined name, at any depth, or the document is not one value.
func badMembers(raw []byte) bool {
	return walkMembers(json.NewDecoder(bytes.NewReader(raw))) != nil
}

func walkMembers(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	d, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	for dec.More() {
		if d == '{' {
			k, err := dec.Token()
			if err != nil {
				return err
			}
			key, _ := k.(string)
			if !limitsMembers[key] || seen[key] {
				return ErrLimits
			}
			seen[key] = true
		}
		if err := walkMembers(dec); err != nil {
			return err
		}
	}
	_, err = dec.Token()
	return err
}
