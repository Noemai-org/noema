package connector_test

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// EXE-15 (REQ-EXE-010, REQ-OPS-006; INV-34, INV-03; A1041; SYNTHETIC): an expired attestation drops the command to tier C, checked when the command is evaluated. The gate's expiry is the earliest
// of the record's valid_until and the expiry of every attestation it carries, so the gate never dispatches on a vouching that has lapsed.

func attested(validUntil string, expiries ...string) *contracts.ConnectorQualificationRecordV1 {
	r := rec(contracts.ConnectorQualificationRecordV1TierB, noPerOriginal)
	r.SchemaVersion = "1.1"
	r.ValidUntil = contracts.CommonV1Timestamp(validUntil)
	var items []contracts.ConnectorQualificationRecordV1AttestationsItem
	for _, e := range expiries {
		items = append(items, contracts.ConnectorQualificationRecordV1AttestationsItem{
			StandsFor: contracts.ConnectorQualificationRecordV1AttestationsItemStandsForNOPERORIGINALRULE, AttestedBy: "usr_synthA", AttestedAt: "2026-12-05T08:00:00Z", ExpiresAt: contracts.CommonV1Timestamp(e)})
	}
	r.Attestations = &items
	return r
}

func TestAnAttestationThatExpiresBeforeTheWindowEndsEndsTheQualificationThere(t *testing.T) { // A1041
	r := attested("2026-12-05T10:00:00Z", "2026-12-05T09:00:00Z")
	q, err := connector.FromRecord(r, "x.conn", "x.cmd")
	if err != nil || q.Tier != connector.TierB {
		t.Fatalf("got %+v %v", q, err)
	}
	if want := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC); !q.ExpiresAt.Equal(want) {
		t.Fatalf("expires at %v, want the attestation's %v", q.ExpiresAt, want)
	}
	if v := connector.Gate(connector.NeedApproved, q, q.ExpiresAt.Add(-time.Second)); v.Action != connector.ActionDispatch {
		t.Errorf("before the attestation lapses: %+v", v)
	}
	if v := connector.Gate(connector.NeedApproved, q, q.ExpiresAt); v.Action != connector.ActionWorkOrder {
		t.Errorf("a lapsed attestation must hand off, got %+v", v)
	}
}

func TestTheEarliestOfTwoAttestationsEndsTheQualification(t *testing.T) { // A1041
	r := attested("2026-12-05T10:00:00Z", "2026-12-05T09:30:00Z", "2026-12-05T09:10:00Z")
	q, err := connector.FromRecord(r, "x.conn", "x.cmd")
	if want := time.Date(2026, 12, 5, 9, 10, 0, 0, time.UTC); err != nil || !q.ExpiresAt.Equal(want) {
		t.Fatalf("got %+v %v, want an expiry of %v", q, err, want)
	}
}

func TestAnAttestationThatOutlivesTheWindowDoesNotExtendIt(t *testing.T) { // A884: valid_until still ends the record
	r := attested("2026-12-05T10:00:00Z", "2026-12-06T10:00:00Z")
	q, err := connector.FromRecord(r, "x.conn", "x.cmd")
	if want := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC); err != nil || !q.ExpiresAt.Equal(want) {
		t.Fatalf("got %+v %v, want an expiry of %v", q, err, want)
	}
}

func TestAnAttestationWhoseExpiryCannotBeReadIsARecordTheGateRefuses(t *testing.T) { // INV-03: fail closed
	if q, err := connector.FromRecord(attested("2026-12-05T10:00:00Z", "soon"), "x.conn", "x.cmd"); err == nil {
		t.Fatalf("accepted %+v", q)
	}
}
