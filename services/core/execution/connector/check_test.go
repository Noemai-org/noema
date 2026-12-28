package connector_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// EXE-15 (REQ-OPS-006, REQ-EXE-010; INV-34; A884, A1020, A1041; SYNTHETIC): what the ops route checks before it signs a record. The signer is the root of every tier, so a record the evidence does not
// support is refused before it is signed: a tier is never raised by a request, and the claimed tier may be lower than the evidence supports, never higher.

var checkNow = time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)

func checkRec(tier contracts.ConnectorQualificationRecordV1Tier, missing ...g) *contracts.ConnectorQualificationRecordV1 {
	lag := int64(120)
	return &contracts.ConnectorQualificationRecordV1{
		SchemaVersion: "1.0", ConnectorId: "x-conn", Command: "x.cmd", Tier: tier, QualifiedAt: "2026-12-05T08:00:00Z", ValidUntil: "2026-12-05T10:00:00Z",
		AbsenceConditions: contracts.ConnectorQualificationRecordV1AbsenceConditions{InFlightHorizonSeconds: 30, RetryHorizonSeconds: 3600, DedupWindowSeconds: 86400, LagBoundSeconds: &lag},
		MissingGuarantees: append([]g{}, missing...),
		KitRunSha256:      contracts.CommonV1Hash("sha256:" + strings.Repeat("c", 64)),
	}
}

// checkAttested is attested() with the members of a record the contract's patterns accept (attested() uses a dotted connector id for the gate's tests).
func checkAttested(validUntil string, expiries ...string) *contracts.ConnectorQualificationRecordV1 {
	r, base := attested(validUntil, expiries...), checkRec(contracts.ConnectorQualificationRecordV1TierB, noPerOriginal)
	r.ConnectorId, r.Command, r.AbsenceConditions, r.KitRunSha256 = base.ConnectorId, base.Command, base.AbsenceConditions, base.KitRunSha256
	return r
}

func TestARecordTheEvidenceSupportsMayBeSigned(t *testing.T) { // A884
	ryw := checkRec(contracts.ConnectorQualificationRecordV1TierA)
	ryw.AbsenceConditions.LagBoundSeconds, ryw.AbsenceConditions.ReadYourWrites = nil, true
	for name, r := range map[string]*contracts.ConnectorQualificationRecordV1{
		"A with a lag bound":               checkRec(contracts.ConnectorQualificationRecordV1TierA),
		"A with read-your-writes":          ryw,
		"B with the two allowed gaps":      checkRec(contracts.ConnectorQualificationRecordV1TierB, noPerOriginal, unfenced),
		"C with anything missing":          checkRec(contracts.ConnectorQualificationRecordV1TierC, noDedup),
		"C where the evidence supports A":  checkRec(contracts.ConnectorQualificationRecordV1TierC),
		"B where the evidence supports A":  checkRec(contracts.ConnectorQualificationRecordV1TierB),
		"B on an attestation (schema 1.1)": checkAttested("2026-12-05T10:00:00Z", "2026-12-05T09:30:00Z"),
	} {
		if err := connector.Check(r, checkNow); err != nil {
			t.Errorf("%s: refused: %v", name, err)
		}
	}
}

func TestARecordThatClaimsMoreThanTheEvidenceSupportsIsRefused(t *testing.T) { // INV-34: a tier is never raised
	noRead := checkRec(contracts.ConnectorQualificationRecordV1TierA)
	noRead.AbsenceConditions.LagBoundSeconds = nil
	shortDedup := checkRec(contracts.ConnectorQualificationRecordV1TierA)
	shortDedup.AbsenceConditions.DedupWindowSeconds = shortDedup.AbsenceConditions.RetryHorizonSeconds
	attA := checkAttested("2026-12-05T10:00:00Z", "2026-12-05T09:30:00Z")
	attA.Tier, attA.MissingGuarantees = contracts.ConnectorQualificationRecordV1TierA, []g{}
	oldSchemaAtt := checkAttested("2026-12-05T10:00:00Z", "2026-12-05T09:30:00Z")
	oldSchemaAtt.SchemaVersion = "1.0"
	for name, r := range map[string]*contracts.ConnectorQualificationRecordV1{
		"A with a missing guarantee":                             checkRec(contracts.ConnectorQualificationRecordV1TierA, noPerOriginal),
		"A with neither read-your-writes nor a lag bound":        noRead,
		"B with a gap beyond the two":                            checkRec(contracts.ConnectorQualificationRecordV1TierB, noPerOriginal, noDedup),
		"A whose dedup window does not exceed the retry horizon": shortDedup,
		"A on an attestation":                                    attA,
		"an attestation in a 1.0 record":                         oldSchemaAtt,
		"a tier that is not A, B or C":                           checkRec("D"),
	} {
		err := connector.Check(r, checkNow)
		if !errors.Is(err, connector.ErrInconsistent) {
			t.Errorf("%s: %v, want ErrInconsistent", name, err)
		}
	}
}

func TestARecordWithAWindowThatIsNotNowIsRefused(t *testing.T) { // A884: a window is dated; the clock is the injected one
	mk := func(f func(*contracts.ConnectorQualificationRecordV1)) *contracts.ConnectorQualificationRecordV1 {
		r := checkRec(contracts.ConnectorQualificationRecordV1TierA)
		f(r)
		return r
	}
	for name, r := range map[string]*contracts.ConnectorQualificationRecordV1{
		"valid_until not after qualified_at": mk(func(r *contracts.ConnectorQualificationRecordV1) { r.ValidUntil = r.QualifiedAt }),
		"qualified in the future": mk(func(r *contracts.ConnectorQualificationRecordV1) {
			r.QualifiedAt, r.ValidUntil = "2026-12-05T09:00:01Z", "2026-12-06T09:00:00Z"
		}),
		"already expired":              mk(func(r *contracts.ConnectorQualificationRecordV1) { r.ValidUntil = "2026-12-05T09:00:00Z" }),
		"a time with an offset, not Z": mk(func(r *contracts.ConnectorQualificationRecordV1) { r.QualifiedAt = "2026-12-05T09:00:00+01:00" }),
		"a time with no zone":          mk(func(r *contracts.ConnectorQualificationRecordV1) { r.QualifiedAt = "2026-12-05T08:00:00" }),
	} {
		if err := connector.Check(r, checkNow); !errors.Is(err, connector.ErrInconsistent) {
			t.Errorf("%s: %v, want ErrInconsistent", name, err)
		}
	}
}

func TestARecordWithAShapeTheContractRefusesIsRefused(t *testing.T) { // the Go types do not check patterns (internal/contracts README): the route does
	mk := func(f func(*contracts.ConnectorQualificationRecordV1)) *contracts.ConnectorQualificationRecordV1 {
		r := checkRec(contracts.ConnectorQualificationRecordV1TierA)
		f(r)
		return r
	}
	for name, r := range map[string]*contracts.ConnectorQualificationRecordV1{
		"a connector id with a capital":  mk(func(r *contracts.ConnectorQualificationRecordV1) { r.ConnectorId = "X-conn" }),
		"a command with a hyphen":        mk(func(r *contracts.ConnectorQualificationRecordV1) { r.Command = "x-cmd" }),
		"a kit run that is not a digest": mk(func(r *contracts.ConnectorQualificationRecordV1) { r.KitRunSha256 = "sha256:abc" }),
		"an unknown schema version":      mk(func(r *contracts.ConnectorQualificationRecordV1) { r.SchemaVersion = "2.0" }),
		"a nil record":                   nil,
	} {
		if err := connector.Check(r, checkNow); !errors.Is(err, connector.ErrInconsistent) {
			t.Errorf("%s: %v, want ErrInconsistent", name, err)
		}
	}
}
