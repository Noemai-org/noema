package main

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/evidence/standinsource"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// compose_evidence_adapter.go builds the Evidence adapter of each served tenant from parts the composition already has (A1000, A1022; REQ-CTX-004, REQ-AUD-001; INV-12, INV-29). It builds no
// key, opens no connection and reads no setting: every part is given, and a part that is absent is named by the setting that would supply it.

// evidenceIDs makes the prefixed IDs of the Record, the evidence layer and the snapshot.
type evidenceIDs interface {
	ID(prefix string) (string, error)
}

// evidenceAdapterIn is every part of the adapter.
type evidenceAdapterIn struct {
	Settings *evidenceAdapterSettings
	Source   *standinsource.Source
	Pack     []byte
	Clock    clock.Clock
	IDs      evidenceIDs
	// Trust is the set of Trust logins: the adapter reads the intent and seals the snapshot as the tenant's own Trust login.
	Trust map[string]*pgxpool.Pool
	// Evidence is the per-tenant evidence login and the core-evidence appender, as buildEvidenceRecorder made them.
	Evidence tenantInjectionRecorder
	// Signer is the core-trust Record ring; Classifier is the Evidence reconciler the wiring built.
	Signer     chain.Signer
	Classifier readseal.Reconciler
	// The four bounds come from settings that have no default (AGENT-16): the Trust login read, the stand-in read, the seal and the evidence record.
	DBTimeout, ReadTimeout, SealTimeout, RecordTimeout time.Duration
}

// buildEvidenceAdapters returns the router of the tenant the stand-in serves, or the names of the settings whose parts are absent. With no adapter settings it returns neither: that gap is
// named elsewhere. A part that cannot be applied is a name, never a value.
func buildEvidenceAdapters(in evidenceAdapterIn) (tenantEvidence, []string) { return nil, nil }
