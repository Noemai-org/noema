package main

import (
	"encoding/json"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/evidence/caseread"
	"github.com/Noemai-org/noema/services/core/evidence/injection"
	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/evidence/snapshot"
	"github.com/Noemai-org/noema/services/core/evidence/standinsource"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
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
	// MoreSources are the stand-ins of the other tenants of a deployment with one per tenant (A1402); each tenant is served by its own adapter over its own source.
	MoreSources []*standinsource.Source
	// Cases is the case adapter's client, made from the read token only (A1252); nil leaves the case settings named as a gap.
	Cases caseread.Lists
	Pack  []byte
	Clock clock.Clock
	IDs   evidenceIDs
	// Trust is the set of Trust logins: the adapter reads the intent and seals the snapshot as the tenant's own Trust login.
	Trust map[string]*pgxpool.Pool
	// Evidence is the per-tenant evidence login and the core-evidence appender, as buildEvidenceRecorder made them.
	Evidence tenantInjectionRecorder
	// Signer is the core-trust Record ring; Classifier is the Evidence reconciler the wiring built.
	Signer     chain.Signer
	Classifier readseal.Reconciler
	// The four bounds come from settings that have no default (AGENT-16): the Trust login read, the stand-in read, the seal and the evidence record.
	DBTimeout, ReadTimeout, SealTimeout, RecordTimeout time.Duration
	// Versions is the target's own version token of a governed write's subject (A1425); nil when no governed settings are given.
	Versions sourceread.Versions
	// Circuits are the limits of the pack's circuits (CAP-01, A1580). With them and the three read capability settings, each role's read is guarded by its read capability's circuit for
	// the session's tenant, and each change is recorded as core-evidence over the tenant's evidence login.
	Circuits *circuitLimits
	// Log takes the start-up line that says the reads have no circuit; nil writes none.
	Log *slog.Logger
}

// buildEvidenceAdapters returns the router of the tenant the stand-in serves, or the names of the settings whose parts are absent. With no adapter settings it returns neither: that gap is
// named elsewhere. A part that cannot be applied is a name, never a value. Only the stand-in's tenant gets an adapter: any other tenant is refused by the router (INV-12).
func buildEvidenceAdapters(in evidenceAdapterIn) (tenantEvidence, []string) {
	if in.Settings == nil {
		return nil, nil
	}
	var gaps []string
	need := func(ok bool, name string) {
		if !ok && !slices.Contains(gaps, name) {
			gaps = append(gaps, name)
		}
	}
	haveSource := in.Source != nil && in.Source.Client != nil && in.Source.TenantID != ""
	need(haveSource, standinsource.EnvURL)
	need(!isNilValue(in.Cases), caseread.EnvReadTokenFile)
	need(len(in.Pack) > 0, EnvPackManifest)
	need(!isNilValue(in.Signer), EnvTrustKeyDir)
	need(!isNilValue(in.Classifier), EnvPackManifest)
	need(in.DBTimeout > 0, EnvTrustDBTimeout)
	need(in.ReadTimeout > 0, EnvReadTimeoutMS)
	need(in.SealTimeout > 0, EnvSealTimeoutMS)
	need(in.RecordTimeout > 0, EnvEvidenceRecordTimeout)
	sources := append([]*standinsource.Source{in.Source}, in.MoreSources...)
	if haveSource {
		for _, src := range sources {
			if src == nil || src.Client == nil || src.TenantID == "" {
				need(false, standinsource.EnvURL)
				continue
			}
			trust := in.Trust[src.TenantID]
			login, _ := in.Evidence.Login(src.TenantID)
			need(trust != nil, EnvTrustDSNDir)
			need(login != nil && in.Evidence.Appender() != nil, EnvEvidenceDSNDir)
		}
	}
	if len(gaps) > 0 {
		return nil, gaps
	}
	circuits, reads, readGaps := in.readCircuits()
	if len(readGaps) > 0 {
		return nil, readGaps
	}
	if circuits == nil { // the pack names no read capability: the reads are made, and the process says that nothing guards them (SR2 on noema#1548)
		warnNoCircuit(in.Log, circuitSideReads, circuitPartReads)
	}
	trustRec := &chain.Appender{Clock: in.Clock, IDs: in.IDs, Signers: map[string]chain.Signer{trustRecordIdentity: in.Signer}}
	out := tenantEvidence{}
	for _, src := range sources {
		trust := in.Trust[src.TenantID]
		login, _ := in.Evidence.Login(src.TenantID)
		adapter, err := src.Adapter(standinsource.Parts{
			Roles: standinsource.Roles{TransactionSlot: in.Settings.TransactionSlot, ResourceKind: in.Settings.ResourceKind, Primary: in.Settings.PrimarySource, Switch: in.Settings.SwitchSource, Destination: in.Settings.DestinationSource,
				Finality: in.Settings.FinalitySource, Case: in.Settings.CaseSource, Complaint: in.Settings.ComplaintSource, CaseKind: in.Settings.CaseKind, ComplaintKind: in.Settings.ComplaintKind,
				PrimaryRead: reads.Primary, SwitchRead: reads.Switch, DestinationRead: reads.Destination},
			Circuits: circuits,
			Cases:    in.Cases, MaxListBytes: in.Settings.MaxListBytes,
			Pack: in.Pack, Intents: &intentstore.Reader{Pool: trust, Timeout: in.DBTimeout}, Reconciler: in.Classifier,
			Sealer: &snapshot.Sealer{Rec: trustRec, Clock: in.Clock, IDs: in.IDs}, Tx: trust,
			Rec:   &layer.Builder{Pool: login, Clock: in.Clock, IDs: in.IDs, Rec: in.Evidence.Appender(), RollbackTimeout: in.RecordTimeout},
			Clock: in.Clock, ReadTimeout: in.ReadTimeout, SealTimeout: in.SealTimeout, Versions: in.Versions,
		})
		if err != nil { // the pack does not give a source the settings name: the five role settings are at fault, and no text of the pack is repeated
			return nil, []string{EnvEvidenceSourcePrimary, EnvEvidenceSourceSwitch, EnvEvidenceSourceDestination, EnvEvidenceSourceFinality, EnvEvidenceSourceCase, EnvEvidenceSourceComplaint}
		}
		out[src.TenantID] = adapter
	}
	return out, nil
}

// gapReadCapability names, on /readyz, the pack member that says which read capability's circuit guards an evidence source.
const gapReadCapability = "the pack's evidence_sources read_capability"

// roleReads is the read capability of each of the three roles whose reads a circuit guards; all empty when the pack names none.
type roleReads struct{ Primary, Switch, Destination string }

// packReads reads, from the pack's `evidence_sources`, the read capability each source names (CAP-01, A1580; A1949: the pack says it, never a setting). ok is false when the member cannot be read
// or a source is listed twice.
func packReads(pack []byte, s *evidenceAdapterSettings) (reads roleReads, ok bool) {
	var doc struct {
		Sources []struct {
			ID   string `json:"source_id"`
			Read string `json:"read_capability"`
		} `json:"evidence_sources"`
	}
	if json.Unmarshal(pack, &doc) != nil {
		return roleReads{}, false
	}
	of := map[string]string{}
	for _, src := range doc.Sources {
		if _, twice := of[src.ID]; twice {
			return roleReads{}, false
		}
		of[src.ID] = src.Read
	}
	return roleReads{Primary: of[s.PrimarySource], Switch: of[s.SwitchSource], Destination: of[s.DestinationSource]}, true
}

// readCircuits is the circuits of the three roles' reads, or nil when the pack names no read capability for them. A capability the pack gives no circuit limits for, or a role with none beside a
// role with one, is a gap naming the pack's member: a read is never guarded by a default circuit (AGENT-16).
func (in evidenceAdapterIn) readCircuits() (portread.Circuits, roleReads, []string) {
	reads, ok := packReads(in.Pack, in.Settings)
	if ok && reads == (roleReads{}) {
		return nil, reads, nil
	}
	if !ok || !in.Circuits.has(reads.Primary) || !in.Circuits.has(reads.Switch) || !in.Circuits.has(reads.Destination) {
		return nil, roleReads{}, []string{gapReadCapability}
	}
	set, err := newCircuitSet(in.Clock, in.Circuits, circuitRecorder{login: in.Evidence.Login, app: in.Evidence.Appender(), writer: evidenceIdentity, timeout: in.RecordTimeout})
	if err != nil {
		return nil, roleReads{}, []string{gapReadCapability}
	}
	return readCircuits{set: set}, reads, nil
}

// evidenceFromTrust is what the Trust wiring leaves for the Evidence adapter: the core-trust ring, the Evidence reconciler, the one set of Trust logins and the verified pack's bytes.
type evidenceFromTrust struct {
	Signer     chain.Signer
	Classifier readseal.Reconciler
	Logins     map[string]*pgxpool.Pool
	Pack       []byte
	// Circuits are the limits of the verified pack's circuits (CAP-01, A1580); nil when the pack gives none.
	Circuits *circuitLimits
	// Held is what the read of a held node needs (A1396): the connector, the pack router and registry, and the classifier of each pack. Its Src is nil when there is no held node to read.
	Held heldEvidenceIn
	// Gate is the ports Trust itself refuses a request with (UND-07); empty while Trust is not built, and it then changes nothing.
	Gate evidenceGate
}

// composeEvidenceAdapters builds Ports.Evidence from the settings and the parts above. With no adapter settings it does nothing (A1000 names that gap). A bound that is given but invalid stops
// the process and names the setting; an absent one is a named gap and leaves Ports.Evidence nil, so the orchestrator's own Evidence stays the one that refuses.
func composeEvidenceAdapters(env Env, clk clock.Clock, gen evidenceIDs, evRec injection.Recorder, ev evidenceFromTrust, c *Components) error {
	defer func() { c.Ports.Evidence = ev.Gate.before(c.Ports.Evidence) }() // UND-07: whichever reads are built, the gate stands in front of them
	if c.EvidenceSettings == nil && isNilValue(ev.Held.Src) {
		return nil
	}
	if c.EvidenceSettings == nil { // only the held read is wanted: no stand-in source is built or named as a gap
		return composeHeldEvidence(env, clk, gen, evRec, ev, nil, c)
	}
	srcs, srcGaps, err := standInReads(env, clk)
	if err != nil {
		return err
	}
	src := firstRead(srcs)
	bound := func(name string) (time.Duration, error) {
		if env.Getenv(name) == "" {
			return 0, nil
		}
		return recorderSettingMS(env, name)
	}
	caseClient, caseGaps, err := caseread.Client(env.Getenv)
	if err != nil {
		return err
	}
	in := evidenceAdapterIn{Settings: c.EvidenceSettings, Source: src, MoreSources: moreReads(srcs), Pack: ev.Pack, Clock: clk, IDs: gen, Trust: ev.Logins, Signer: ev.Signer, Classifier: ev.Classifier, SealTimeout: c.Understanding.SealTimeout, Circuits: ev.Circuits, Log: c.AccessLog}
	if caseClient != nil {
		in.Cases = caseClient
	}
	if in.Versions, err = versionsFrom(env.Getenv, c.AccessLog); err != nil {
		return err
	}
	in.Evidence, _ = evRec.(tenantInjectionRecorder)
	for _, b := range []struct {
		name string
		dst  *time.Duration
	}{{EnvTrustDBTimeout, &in.DBTimeout}, {EnvReadTimeoutMS, &in.ReadTimeout}, {EnvEvidenceRecordTimeout, &in.RecordTimeout}} {
		if *b.dst, err = bound(b.name); err != nil {
			return err
		}
	}
	router, gaps := buildEvidenceAdapters(in)
	if len(srcGaps) > 0 { // some but not all of the stand-in settings: name the missing ones, not the URL as well
		gaps = append(srcGaps, slices.DeleteFunc(gaps, func(g string) bool { return g == standinsource.EnvURL })...)
	}
	if len(caseGaps) > 0 { // one of the two case settings is given: name the other, not the read token as well
		gaps = append(caseGaps, slices.DeleteFunc(gaps, func(g string) bool { return g == caseread.EnvReadTokenFile })...)
	}
	c.EvidenceUnbuilt = append(c.EvidenceUnbuilt, gaps...)
	var base orchestrator.Evidence
	if router != nil {
		base = router
		c.Ports.Evidence = router
	}
	if isNilValue(ev.Held.Src) {
		return nil
	}
	return composeHeldEvidence(env, clk, gen, evRec, ev, base, c)
}

// composeHeldEvidence puts the held reads in front of the process's own Evidence (A1396), with the same four bounds as the stand-in's. A bound that is given but invalid stops the process and
// names the setting; an absent one is a named gap.
func composeHeldEvidence(env Env, clk clock.Clock, gen evidenceIDs, evRec injection.Recorder, ev evidenceFromTrust, base orchestrator.Evidence, c *Components) error {
	in := ev.Held
	in.Clock, in.IDs, in.Trust, in.Signer, in.SealTimeout = clk, gen, ev.Logins, ev.Signer, c.Understanding.SealTimeout
	in.Evidence, _ = evRec.(tenantInjectionRecorder)
	var gaps []string
	for _, b := range []struct {
		name string
		dst  *time.Duration
	}{{EnvTrustDBTimeout, &in.DBTimeout}, {EnvReadTimeoutMS, &in.ReadTimeout}, {EnvEvidenceRecordTimeout, &in.RecordTimeout}} {
		if env.Getenv(b.name) == "" {
			gaps = append(gaps, b.name)
			continue
		}
		d, err := recorderSettingMS(env, b.name)
		if err != nil {
			return err
		}
		*b.dst = d
	}
	if in.SealTimeout <= 0 {
		gaps = append(gaps, EnvSealTimeoutMS)
	}
	if len(gaps) > 0 {
		c.EvidenceUnbuilt = append(c.EvidenceUnbuilt, gaps...)
		return nil
	}
	held, err := buildHeldEvidence(in)
	if err != nil {
		return err
	}
	if len(held) == 0 {
		return nil
	}
	c.Ports.Evidence = routedEvidence{base: base, nodes: poolIntentNodes{pools: ev.Logins}, byNode: held}
	return nil
}
