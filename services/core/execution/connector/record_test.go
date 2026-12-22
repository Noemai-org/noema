package connector_test

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// EXE-15 (REQ-EXE-010; A864, A884; SYNTHETIC): the gate's input comes from the signed qualification record.

type g = contracts.ConnectorQualificationRecordV1MissingGuaranteesItem

const (
	noPerOriginal = contracts.ConnectorQualificationRecordV1MissingGuaranteesItemNOPERORIGINALRULE
	unfenced      = contracts.ConnectorQualificationRecordV1MissingGuaranteesItemUNFENCEDOTHERWRITERS
	noDedup       = contracts.ConnectorQualificationRecordV1MissingGuaranteesItemNODEDUPWINDOW
)

func rec(tier contracts.ConnectorQualificationRecordV1Tier, missing ...g) *contracts.ConnectorQualificationRecordV1 {
	return &contracts.ConnectorQualificationRecordV1{
		ConnectorId: "x.conn", Command: "x.cmd", Tier: tier, QualifiedAt: "2026-12-05T08:00:00Z", ValidUntil: "2026-12-05T10:00:00Z", MissingGuarantees: missing,
	}
}

func TestTheRecordDecidesTheTierTheGateSees(t *testing.T) { // A884
	cases := []struct {
		name string
		r    *contracts.ConnectorQualificationRecordV1
		want connector.Tier
	}{
		{"A with nothing missing", rec(contracts.ConnectorQualificationRecordV1TierA), connector.TierA},
		{"A with a missing guarantee drops to C", rec(contracts.ConnectorQualificationRecordV1TierA, noPerOriginal), connector.TierC},
		{"B with the two allowed gaps", rec(contracts.ConnectorQualificationRecordV1TierB, noPerOriginal, unfenced), connector.TierB},
		{"B with one allowed gap", rec(contracts.ConnectorQualificationRecordV1TierB, unfenced), connector.TierB},
		{"B with any other gap drops to C", rec(contracts.ConnectorQualificationRecordV1TierB, noPerOriginal, noDedup), connector.TierC},
		{"C stays C", rec(contracts.ConnectorQualificationRecordV1TierC), connector.TierC},
	}
	for _, c := range cases {
		q, err := connector.FromRecord(c.r, "x.conn", "x.cmd")
		if err != nil || q.Tier != c.want {
			t.Errorf("%s: got %+v %v, want %v", c.name, q, err, c.want)
		}
	}
}

func TestTheRecordsValidUntilIsTheExpiry(t *testing.T) { // REQ-EXE-010, A884: an expired record means C
	q, err := connector.FromRecord(rec(contracts.ConnectorQualificationRecordV1TierA), "x.conn", "x.cmd")
	if err != nil || !q.ExpiresAt.Equal(time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("%+v %v", q, err)
	}
	if v := connector.Gate(connector.NeedAutonomous, q, q.ExpiresAt); v.Action == connector.ActionDispatch {
		t.Fatalf("dispatched on an expired record: %+v", v)
	}
}

func TestARecordTheGateCannotReadIsRefused(t *testing.T) { // INV-03: fail closed
	for name, r := range map[string]*contracts.ConnectorQualificationRecordV1{
		"nil":          nil,
		"no tier":      rec(""),
		"bad validity": {ConnectorId: "x.conn", Command: "x.cmd", Tier: contracts.ConnectorQualificationRecordV1TierA, ValidUntil: "tomorrow"},
	} {
		if q, err := connector.FromRecord(r, "x.conn", "x.cmd"); err == nil {
			t.Errorf("%s: accepted %+v", name, q)
		}
	}
}

func TestAValidRecordForAnotherConnectorOrCommandIsRefused(t *testing.T) { // A953: the record must be the one for this connector and this command
	r := rec(contracts.ConnectorQualificationRecordV1TierA)
	if _, err := connector.FromRecord(r, "other.conn", "x.cmd"); err == nil {
		t.Error("a record for another connector was accepted")
	}
	if _, err := connector.FromRecord(r, "x.conn", "other.cmd"); err == nil {
		t.Error("a record for another command was accepted")
	}
	if _, err := connector.FromRecord(r, "", ""); err == nil {
		t.Error("an empty wanted connector and command was accepted")
	}
	if _, err := connector.FromRecord(r, "x.conn", ""); err == nil {
		t.Error("an empty wanted command was accepted")
	}
	if _, err := connector.FromRecord(r, "", "x.cmd"); err == nil {
		t.Error("an empty wanted connector was accepted")
	}
}
