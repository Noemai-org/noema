package exposuree2e_test

// TRU-17, A1138, A1113 (REQ-TRU-014, REQ-SEC-004; INV-11, INV-12, INV-38; BD-05): what makes the Record the only hand-off. Outcome's login cannot read or call Trust's tables and functions, Trust's login cannot
// read or call Outcome's, neither can append the other's events, and another tenant's logins and Trust's Driver see nothing of this tenant's. These are the database's own refusals, observed.

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/exposure"
)

func TestA1138TheTwoPowersMeetOnlyInTheRecord(t *testing.T) {
	w := newWorld(t)
	r := w.remedy(t, 7, false)
	w.mustReserve(t, r.dec, 300)
	opened := w.open(t, r)

	// Trust's login reads and calls nothing of Outcome's
	for _, q := range []string{`SELECT count(*) FROM post_remedy_watch`, `SELECT count(*) FROM incident`, `SELECT * FROM post_remedy_watch_read('` + opened.WatchID + `')`, `SELECT * FROM incident_read('inc_x')`,
		`SELECT post_remedy_watch_list_open(10)`} {
		if _, err := w.trust.Exec(ctx(t), q); err == nil {
			t.Errorf("Trust's login ran %q", q)
		} else if pe, ok := refusedBy(err, "42"); !ok || pe.Code != "42501" {
			t.Errorf("Trust's login on %q: %v, want insufficient_privilege", q, err)
		}
	}
	// Outcome's login reads and calls nothing of Trust's
	for _, q := range []string{`SELECT count(*) FROM exposure_entry`, `SELECT count(*) FROM exposure_release`, `SELECT count(*) FROM exposure_excess`, `SELECT * FROM exposure_read('` + unit + `')`,
		`SELECT * FROM exposure_reserve('` + unit + `', 1, '` + r.dec + `')`, `SELECT * FROM exposure_release('` + r.dec + `', 'WATCH_CLOSED')`} {
		if _, err := w.out.Exec(ctx(t), q); err == nil {
			t.Errorf("Outcome's login ran %q", q)
		} else if pe, ok := refusedBy(err, "42"); !ok || pe.Code != "42501" {
			t.Errorf("Outcome's login on %q: %v, want insufficient_privilege", q, err)
		}
	}

	// neither appends the other's events: the database binds each login to its own emitter (INV-11), whoever holds a key
	before := len(w.record(t))
	forged := []struct {
		name string
		pool interface {
			BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error)
		}
		emitter, eventType string
		payload            any
	}{
		{"Outcome's login appends as core-trust", w.out, emitterTru, "EXPOSURE_RELEASED", contracts.RecordEventV4ExposureReleasedPayload{DecisionId: contracts.CommonV1DecisionId(r.dec), Unit: unit, Magnitude: 300,
			Reason: contracts.RecordEventV4ExposureReleasedPayloadReasonWATCHCLOSED, UsedMagnitude: 0, LimitMagnitude: envelope}},
		{"Trust's login appends as core-outcome", w.trust, emitterOut, "POST_REMEDY_WATCH_CLOSED", contracts.RecordEventV4PostRemedyWatchClosedPayload{PostRemedyWatchId: contracts.RecordEventV4PostRemedyWatchId(opened.WatchID),
			DecisionId: contracts.CommonV1DecisionId(r.dec), SlotKey: contracts.CommonV2SlotKey(r.slot), ClosedAt: contracts.CommonV1Timestamp(w.clk.Now().Format("2006-01-02T15:04:05.000Z")),
			Result: contracts.RecordEventV4PostRemedyWatchClosedPayloadResultNOLATESUCCESS}},
	}
	for _, f := range forged {
		t.Run(f.name, func(t *testing.T) {
			version, _ := contracts.EventMinor(f.eventType)
			both := &chain.Appender{Clock: clock.System{}, IDs: w.gen, Signers: map[string]chain.Signer{emitterTru: w.signers[emitterTru], emitterOut: w.signers[emitterOut]}}
			tx, err := f.pool.BeginTx(ctx(t), pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx(t)) }()
			if _, err := both.Append(ctx(t), tx, chain.Event{TenantID: tenantA, CorrelationID: corr, WrittenBy: f.emitter, Actor: f.emitter, EventType: f.eventType, ObjectRef: r.dec, SchemaVersion: version,
				Payload: f.payload}); err == nil {
				t.Fatal("the database let a login append another power's event")
			}
		})
	}
	if after := len(w.record(t)); after != before {
		t.Fatalf("the Record holds %d events, %d before the forged appends", after, before)
	}

	// another tenant: its Outcome login sees no watch of this tenant, and Trust's Driver, handed this tenant's Record login for another tenant, refuses to read it as that tenant's
	if err := w.other.QueryRow(ctx(t), `SELECT state FROM post_remedy_watch_read($1)`, opened.WatchID).Scan(new(string)); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("tenant B's Outcome login reads tenant A's watch: %v, want no row", err)
	}
	if _, err := (exposure.Driver{Rows: exposure.PoolRows{Pool: w.trustRead}, Meter: w.meter()}).ProcessWatchClosed(ctx(t), tenantB); !errors.Is(err, exposure.ErrUnreadableRecord) {
		t.Fatalf("the Driver reading tenant A's Record as tenant B's: %v, want ErrUnreadableRecord", err)
	}
}
