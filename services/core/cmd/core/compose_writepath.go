package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/ledger"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// compose_writepath.go composes the write path of the Input Gateway (STM-01; A788, A696, A707, interim, relayed; REQ-STM-001, REQ-EXE-001; INV-03, INV-12, INV-14, INV-29, AGENT-16): one
// Execution Controller and Executor for each tenant over that tenant's own execution login (buildExecutionSide), the grant keys through the loader, the step param policy of the verified
// pack (A774), and the Trust adapter as the Bindings. Everything that another lane still builds is a NAMED GAP with fixed text and no value, never a stand-in: the Dispatcher and the
// Revalidator (A707's port in execution/bridge), the intent and plan sources and the Outcome verifier. With one gap there are no write ports at all, never a part-built set, so the
// gateway's runner stays unbuilt and says so.

// writePathSeams are the parts of the write path that other lanes still build. A nil one is a named gap.
type writePathSeams struct {
	Dispatcher  controller.Dispatcher
	Revalidator controller.Revalidator
	Intents     ledger.IntentSource
	Plans       ledger.PlanSource
	Verifier    orchestrator.Verifier
}

// writePathIn is what the composition gives the write path.
type writePathIn struct {
	Env        Env
	Clock      clock.Clock
	IDs        chain.IDSource
	Parts      *executionParts // nil: the Execution side is not configured
	Components Components
	Verifier   VerifierLoader // the loader of Trust's public keys (SEC-20; INV-29): all Execution holds of Trust's identity; nil is a gap
	QualKeys   QualKeyLoader  // the connector qualification key loader (A1024): the verifying ring; nil is a gap
	Pack       PackSource     // the one source of the verified pack (A548)
	Seams      writePathSeams
	Log        *slog.Logger         // optional; the redacted process logger: the Execution side's own and the Execute reports' lines (A1405)
	AgentKeys  controller.AgentKeys // the seeded agent key list the E8 spend reads (A1674, A1677); nil without Mode 2's settings
	Obs        *obsMetrics          // optional (OBS-06): the Execution side's timing, grant-reuse source and Record append observer
}

// writePath is the composed write path: the Execution side and the gaps of what is not built.
type writePath struct {
	side *executionSide
	gaps []string
}

// completeWriteSeams fills the seams that cmd/core itself can build from the Execution side (A841): today the intent source. A seam that was given is kept; the others stay nil and are named gaps.
func completeWriteSeams(s writePathSeams, parts *executionParts) writePathSeams {
	if s.Intents == nil && parts != nil {
		s.Intents = intentSourceOver(parts.ExecutionPools)
	}
	return s
}

// placeholderJournal stands in only to count the Journal out of the gaps here: the Surfaces build the Journal over the Record reader and name it themselves.
type placeholderJournal struct{ orchestrator.Journal }

func buildWritePath(ctx context.Context, in writePathIn) (*writePath, error) {
	s := executionSeams{AgentKeys: in.AgentKeys, Dispatcher: in.Seams.Dispatcher, Revalidator: in.Seams.Revalidator, Intents: in.Seams.Intents, Plans: in.Seams.Plans, Verifier: in.Seams.Verifier, Log: in.Log, Obs: in.Obs}
	if in.Clock != nil {
		s.Clock = in.Clock
	}
	if ids, ok := in.IDs.(executionIDs); ok && ids != nil {
		s.IDs = ids
	}
	if b, ok := in.Components.Ports.Trust.(orchestrator.Bindings); ok && b != nil {
		s.Bindings = b
	}
	keys, err := writePathKeys(in)
	if err != nil {
		return nil, err
	}
	if keys != nil {
		s.Keys = keys
	}
	qv, err := writePathQualKeys(in)
	if err != nil {
		return nil, err
	}
	if qv != nil {
		s.QualKeys = qv
	}
	packs, err := servedPacks(in.Env, in.Pack, in.Components.PackSets) // the pack source's pack and every pack of the tenants' sets (A1397)
	if err != nil {
		return nil, err
	}
	if len(packs) > 0 {
		raws := make([][]byte, len(packs))
		for i, p := range packs {
			raws[i] = p.PackBytes()
		}
		if s.StepParams, err = stepParamPolicyFromPacks(raws); err != nil {
			return nil, err
		}
	}
	if s.Plans == nil {
		plans, err := composePlanSource(in)
		if err != nil {
			return nil, err
		}
		if plans != nil {
			s.Plans = plans
		}
	}
	if s.Circuits, err = circuitLimitsOf(packs); err != nil { // CAP-01, A1580: the write circuits, from the served packs' descriptors and execution-limits files
		return nil, err
	}
	reportCircuitLimits(in.Log, circuitSideWrites, packs, s.Circuits)
	if s.Dispatcher, err = writePathDispatcherOf(s.Dispatcher, packs); err != nil {
		return nil, err
	}
	if s.Tripwires, err = composeTripwireRules(ctx, in); err != nil { // EXE-13
		return nil, err
	}
	if s.Revalidator, err = writePathRevalidatorOf(s.Revalidator, in.Components.Ports.Evidence, packs); err != nil { // RES-04: the compensation read, in front of E7's own reads
		return nil, err
	}
	side, err := buildExecutionSide(in.Env, in.Parts, s)
	if err != nil {
		return nil, err
	}
	_, gaps := side.WritePorts(placeholderJournal{})
	return &writePath{side: side, gaps: gaps}, nil
}

// grantKeysCeiling is the most of Trust's public keys Execution accepts at once: one, or two during a rotation. The worker's own loader held this bound; the worker now runs on the write path's Controllers.
const grantKeysCeiling = 2

// writePathKeys loads Trust's public keys through the loader when both settings are given; an absent one is a gap, and a present one that is invalid is the error (A469, A486). It reads the
// public key directory and never the signing directory: Execution is given no way to name a private key (SEC-20). The retired HMAC setting is refused whatever else is given.
func writePathKeys(in writePathIn) (controller.KeyVerifier, error) {
	if err := refuseRetiredGrantSetting(in.Env); err != nil {
		return nil, err
	}
	dir, overlap := in.Env.Getenv(EnvGrantPublicKeyDir), in.Env.Getenv(EnvGrantKeyMaxActive)
	if dir == "" || overlap == "" || in.Verifier == nil {
		return nil, nil
	}
	n, err := parseKeyOverlap(EnvGrantKeyMaxActive, overlap)
	if err != nil {
		return nil, err
	}
	if n > grantKeysCeiling {
		return nil, fmt.Errorf("cmd/core: %s must be 1 or %d", EnvGrantKeyMaxActive, grantKeysCeiling)
	}
	v, err := in.Verifier(dir, n)
	if err != nil || absent(v) {
		return nil, errors.New("cmd/core: " + EnvGrantPublicKeyDir + ": Trust's public keys cannot be loaded")
	}
	return v, nil
}

// envQualificationSigningDir is the directory of the ops process's qualification signing keys (A1024, A2010). The core never names it in a read: it is refused when it is given, so a stack that still
// hands the core the signing ring (the old shared HMAC secret, or the Ed25519 seeds) fails loudly and the core holds public keys only (SoT §47.4).
const envQualificationSigningDir = "NOEMA_QUALIFICATION_KEY_DIR"

// refuseQualificationSigningDirectory is the error of a process that is given envQualificationSigningDir. It names the setting and never a value.
func refuseQualificationSigningDirectory(env Env) error {
	if env.Getenv(envQualificationSigningDir) != "" {
		return errors.New("cmd/core: " + envQualificationSigningDir + " is not a core setting: the core verifies connector qualifications with public keys only (" + qualsig.EnvPublicKeyDir + "); the signing keys are the ops process's (A2010)")
	}
	return nil
}

// QualKeyLoader loads the connector qualification PUBLIC keys from a directory and returns the verifier over them (qualsig.Load, A2010). Its errors never hold key material.
type QualKeyLoader func(dir string, maxActive int) (connector.SignatureVerifier, error)

// loadQualificationKeys is the production QualKeyLoader (A1024, INV-29). A nil *qualsig.Verifier is never returned as a verifier: a failed load is an error and no ring.
func loadQualificationKeys(dir string, maxActive int) (connector.SignatureVerifier, error) {
	v, err := qualsig.Load(dir, maxActive)
	if err != nil {
		return nil, err
	}
	return v, nil
}

// writePathQualKeys loads the qualification ring through the loader when both settings are given; an absent one is a gap, and a present one that is invalid is the error (A1024; no default,
// AGENT-16). The error names the setting and never a value, a path or a key.
func writePathQualKeys(in writePathIn) (connector.SignatureVerifier, error) {
	if err := refuseQualificationSigningDirectory(in.Env); err != nil {
		return nil, err
	}
	dir, overlap := in.Env.Getenv(qualsig.EnvPublicKeyDir), in.Env.Getenv(qualsig.EnvKeyMaxActive)
	if dir == "" || overlap == "" || in.QualKeys == nil {
		return nil, nil
	}
	n, err := parseKeyOverlap(qualsig.EnvKeyMaxActive, overlap)
	if err != nil {
		return nil, err
	}
	v, err := in.QualKeys(dir, n)
	if err != nil || v == nil {
		return nil, errors.New("cmd/core: " + qualsig.EnvPublicKeyDir + ": the qualification keys cannot be loaded")
	}
	return v, nil
}

// Ports gives the write ports of the Surfaces seam: complete, or the zero WritePorts. The Journal is the Surfaces' own over the Record reader.
func (w *writePath) Ports(c Components) orchestrator.WritePorts {
	if w == nil || w.side == nil {
		return orchestrator.WritePorts{}
	}
	var journal orchestrator.Journal
	if c.Records != nil {
		journal = tenantJournal{dbs: c.Records}
	}
	wp, _ := w.side.WritePorts(journal)
	return wp
}

// Gaps are the lines /readyz names after the plain component names: fixed text, no value.
func (w *writePath) Gaps() []string {
	if w == nil {
		return nil
	}
	return append([]string(nil), w.gaps...)
}

// surfaceSeamsWith gives the Surfaces seams the write path's ports unless the seams already carry a Write of their own (a test's or another lane's).
func surfaceSeamsWith(s SurfaceSeams, w *writePath) SurfaceSeams {
	if s.Write == nil && w != nil {
		s.Write = w.Ports
	}
	return s
}

// closeBoth runs the first, then the second, once however often it is called.
func closeBoth(first, second func()) func() {
	var once sync.Once
	return func() { once.Do(func() { first(); second() }) }
}
