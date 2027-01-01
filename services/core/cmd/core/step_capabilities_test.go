package main

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// The ids of the four work-item writes. The shipped pack has none of them (A2309): the frozen SYNTHETIC pack with work items does (workitems_fixture_test.go).
var (
	tstCreate    = firstPackID("cap.create_escalation_case")
	tstRoute     = firstPackID("cap.route_to_internal_owner")
	tstEvidence  = firstPackID("cap.record_investigation_evidence")
	tstComplaint = firstPackID("cap.log_complaint_reference")
)

// noDeliverers is a deployment whose packs hand nothing over by a step.
func noDeliverers() ([]string, error) { return nil, nil }

// tierA records, through the control plane's own function, a SYNTHETIC tier A qualification of the connector command behind a governed write of the shipped pack. Without one the mode gate holds the write at SHADOW, whatever
// the tenant set.
func tierA(t *testing.T, adm *pgxpool.Pool, tenant, capability string) {
	t.Helper()
	descs, ok := decPack(t).DescriptorsV3()
	if !ok {
		t.Fatal("the shipped pack has no descriptors")
	}
	for _, d := range descs {
		if string(d.CapabilityId) != capability || d.GovernedWrite == nil || d.AdapterBinding == nil {
			continue
		}
		lag := int64(120)
		signer, _ := rcvQualKeys(t)
		raw, err := signer.Seal(deadline(t), tenant, contracts.ConnectorQualificationRecordV1{SchemaVersion: "1.0", ConnectorId: string(d.AdapterBinding.ConnectorRef), Command: string(d.AdapterBinding.Command), Tier: contracts.ConnectorQualificationRecordV1TierA,
			QualifiedAt: contracts.CommonV1Timestamp(apiEpoch.Add(-time.Hour).UTC().Format(time.RFC3339)), ValidUntil: contracts.CommonV1Timestamp("2099-01-01T00:00:00Z"),
			AbsenceConditions: contracts.ConnectorQualificationRecordV1AbsenceConditions{InFlightHorizonSeconds: 30, RetryHorizonSeconds: 3600, DedupWindowSeconds: 86400, LagBoundSeconds: &lag},
			MissingGuarantees: []contracts.ConnectorQualificationRecordV1MissingGuaranteesItem{}, KitRunSha256: contracts.CommonV1Hash("sha256:" + strings.Repeat("c", 64))})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := adm.Exec(deadline(t), `SELECT connector_qualification_provision($1)`, raw); err != nil {
			t.Fatalf("the qualification of %s: %v", capability, err)
		}
		return
	}
	t.Fatalf("%s is no governed write of the shipped pack", capability)
}
