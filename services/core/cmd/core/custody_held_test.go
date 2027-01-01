package main

// A held key custody for the worlds whose tests are about something else (SEC-24; A2017, A2131). The facts are the new composition's own (custodyFactsOf): the settings, a managed-backed signer of the identity,
// the creation of the newest active key read from signing_key on the caller's transaction, and REC-07's anchoring status read from the tenant's own rows. Only the managed signer is a stand-in, because a
// real managed key service is not in these worlds; the anchors are planted as the verification login would store them. SYNTHETIC (AGENT-25). The real clock reads the keys: signing_key records the
// database's clock at registration, and a manual clock of a test sits before it.

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer"
)

// noLapseAlerts fails a test that raises the alert of a lapse: a world whose custody is held has none.
type noLapseAlerts struct{ t *testing.T }

func (a noLapseAlerts) CustodyLapsed(_ context.Context, tenantID, capabilityID string, part error) {
	a.t.Errorf("a key-custody lapse was alerted for %s/%s (%v) in a world whose custody is held", tenantID, capabilityID, part)
}

// plantAnchors stores a verification of each tenant's chain whose newest anchor is a minute before at, as the verification login would.
func plantAnchors(t *testing.T, admin *pgxpool.Pool, at time.Time, tenants ...string) {
	t.Helper()
	for _, tenant := range tenants {
		if _, err := admin.Exec(tiDeadline(t), `INSERT INTO record_verification_result (tenant_id, verified_at, chain_outcome, events_checked, anchor_outcome, anchors_checked, anchor_findings, newest_anchor_seq, newest_anchor_at)
			VALUES ($1, $2, 'OK', 5, 'OK', 1, 0, 5, $2)`, tenant, at.Add(-time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
}

// heldCustody plants a current anchor for each tenant and composes the facts over core-trust, whose key every world registers.
func heldCustody(t *testing.T, admin *pgxpool.Pool, tenants ...string) *custodyWiring {
	t.Helper()
	plantAnchors(t, admin, clock.System{}.Now(), tenants...)
	f, err := custodyFactsOf(custodyIn{Env: custodyEnv(map[string]string{EnvCustodyIdentities: "core-trust"}), Clock: clock.System{}, Signers: map[string]signer.Signer{"core-trust": managedDouble{"core-trust.ed25519.1"}}})
	if err != nil {
		t.Fatal(err)
	}
	var facts modegate.CustodyFacts = f
	return &custodyWiring{Facts: facts, Alerts: noLapseAlerts{t}}
}
