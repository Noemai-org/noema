package finality

// ParseLimits reads the fin pack's governed-write limits file (PCK-08; A873, A893; REQ-TRU-014, REQ-TRU-015; INV-32, AGENT-16): the verified bytes packload returns for the `limits` entry the
// manifest pins. The file is the Founder's data with an owner and a version; this reader holds no value and fills no gap. It refuses the whole file, and returns the zero set, which admits nothing,
// for any member that is missing, repeated, unknown or spelled in another letter case, a number that is not a plain integer, a duration that is not whole seconds, and a set of more than one
// currency. The pack's own name is not read here (INV-14); the manifest has pinned the file to its pack.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"time"
)

// GovernedLimits is what the file says, in the units the checks use: money in integer minor units of one currency, durations in whole seconds.
type GovernedLimits struct {
	Limits                    Limits
	EnvelopeMinor             int64 // the residual-risk envelope: the most open exposure one tenant may carry
	RevocabilityWindowSeconds int64
	LateArrivalWatchSeconds   int64
	ContactCoolingOffSeconds  int64
	ValuesVersion             int64
}

type moneyDoc struct {
	AmountMinor json.RawMessage `json:"amount_minor"`
	Currency    *string         `json:"currency"`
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
		MaxValue *moneyDoc       `json:"max_value"`
	} `json:"remedies_per_principal_per_day"`
	ValuePerTenant *moneyDoc       `json:"value_per_tenant_per_day"`
	Revocability   json.RawMessage `json:"revocability_window_ms"`
	LateWatch      json.RawMessage `json:"late_arrival_watch_ms"`
	StepUp         json.RawMessage `json:"step_up_max_age_ms"`
	CoolingOff     json.RawMessage `json:"contact_cooling_off_ms"`
	Approval       *struct {
		ConfirmAbove *moneyDoc       `json:"confirm_strictly_above"`
		ValidMs      json.RawMessage `json:"confirmation_valid_ms"`
	} `json:"approval"`
	Envelope *struct {
		OpenExposure *moneyDoc `json:"open_exposure_per_tenant"`
	} `json:"residual_risk_envelope"`
}

// limitsMembers are the member names of the file, byte for byte. encoding/json matches a field without regard to letter case, so every key must be one of these exactly.
var limitsMembers = map[string]bool{
	"schema_version": true, "pack_id": true, "label": true, "owner": true, "values_version": true, "source": true,
	"remedies_per_principal_per_day": true, "max_count": true, "max_value": true, "amount_minor": true, "currency": true,
	"value_per_tenant_per_day": true, "revocability_window_ms": true, "late_arrival_watch_ms": true, "step_up_max_age_ms": true, "contact_cooling_off_ms": true,
	"approval": true, "confirm_strictly_above": true, "confirmation_valid_ms": true, "residual_risk_envelope": true, "open_exposure_per_tenant": true,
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
	currency = regexp.MustCompile(`\A[A-Z]{3}\z`)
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
	perPrincipal, ccy, ok1 := d.RemediesPerPrincipal.MaxValue.minor()
	perTenant, ccy2, ok2 := d.ValuePerTenant.minor()
	above, ccy3, ok3 := d.Approval.ConfirmAbove.minor()
	envelope, ccy4, ok4 := d.Envelope.OpenExposure.minor()
	if !ok1 || !ok2 || !ok3 || !ok4 || ccy != ccy2 || ccy != ccy3 || ccy != ccy4 {
		return GovernedLimits{}, false
	}
	return GovernedLimits{
		Limits: Limits{Currency: ccy, ApprovalAboveMinor: above, ApprovalValiditySeconds: valid, StepUpMaxAgeSeconds: stepUp,
			PrincipalRemediesPerDay: count, PrincipalValuePerDayMinor: perPrincipal, TenantValuePerDayMinor: perTenant},
		EnvelopeMinor: envelope, RevocabilityWindowSeconds: revocability, LateArrivalWatchSeconds: watch, ContactCoolingOffSeconds: cooling, ValuesVersion: version,
	}, true
}

// minor is the amount in minor units and its currency; both are needed, the amount is at least one and the currency is three capitals.
func (m *moneyDoc) minor() (int64, string, bool) {
	if m == nil || m.Currency == nil || !currency.MatchString(*m.Currency) {
		return 0, "", false
	}
	n, ok := integer(m.AmountMinor, 1)
	return n, *m.Currency, ok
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
