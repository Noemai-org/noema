package main

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/ledger"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/grants"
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
	Keys       KeyLoader     // the grant key loader (INV-29); nil is a gap
	QualKeys   QualKeyLoader // the connector qualification key loader (A1024): the verifying ring; nil is a gap
	Pack       PackSource    // the one source of the verified pack (A548)
	Seams      writePathSeams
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
	s := executionSeams{Dispatcher: in.Seams.Dispatcher, Revalidator: in.Seams.Revalidator, Intents: in.Seams.Intents, Plans: in.Seams.Plans, Verifier: in.Seams.Verifier}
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
		s.Keys = grantKeyVerifier{keys: keys}
	}
	qv, err := writePathQualKeys(in)
	if err != nil {
		return nil, err
	}
	if qv != nil {
		s.QualKeys = qv
	}
	pack, err := writePathPack(in)
	if err != nil {
		return nil, err
	}
	if pack != nil {
		if s.StepParams, err = stepParamPolicyFromPack(pack.PackBytes()); err != nil {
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
	if s.Dispatcher, err = writePathDispatcher(s.Dispatcher, pack); err != nil {
		return nil, err
	}
	side, err := buildExecutionSide(in.Env, in.Parts, s)
	if err != nil {
		return nil, err
	}
	_, gaps := side.WritePorts(placeholderJournal{})
	return &writePath{side: side, gaps: gaps}, nil
}

// writePathKeys loads the grant keys through the loader when both settings are given; an absent one is a gap, and a present one that is invalid is the error (A469, A486).
func writePathKeys(in writePathIn) (*grants.Keys, error) {
	dir, overlap := in.Env.Getenv(EnvGrantKeyDir), in.Env.Getenv(EnvGrantKeyMaxActive)
	if dir == "" || overlap == "" || in.Keys == nil {
		return nil, nil
	}
	n, err := parseKeyOverlap(EnvGrantKeyMaxActive, overlap)
	if err != nil {
		return nil, err
	}
	k, err := in.Keys(dir, n)
	if err != nil {
		return nil, errors.New("cmd/core: " + EnvGrantKeyDir + ": the grant keys cannot be loaded")
	}
	return k, nil
}

// QualKeyLoader loads the connector qualification key ring from a directory and returns its verifying half (qualsig.Load). Its errors never hold key material.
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
	dir, overlap := in.Env.Getenv(qualsig.EnvKeyDir), in.Env.Getenv(qualsig.EnvKeyMaxActive)
	if dir == "" || overlap == "" || in.QualKeys == nil {
		return nil, nil
	}
	n, err := parseKeyOverlap(qualsig.EnvKeyMaxActive, overlap)
	if err != nil {
		return nil, err
	}
	v, err := in.QualKeys(dir, n)
	if err != nil || v == nil {
		return nil, errors.New("cmd/core: " + qualsig.EnvKeyDir + ": the qualification keys cannot be loaded")
	}
	return v, nil
}

// writePathPack is the verified pack (A548). No pack is a gap (nil); a pack that cannot be read is the error.
func writePathPack(in writePathIn) (*trustpack.Pack, error) {
	if in.Pack == nil {
		return nil, nil
	}
	pack, err := in.Pack(in.Env)
	if errors.Is(err, errPackNotConfigured) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return pack, nil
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

// writePathDispatcher gates the dispatcher by the binding table of the verified pack's descriptors at v3 (A1047, REQ-EXE-011): a capability whose descriptor has no adapter binding is not
// dispatched, whatever the dispatcher below can do. A pack with no descriptors at v3 (a pack.v1), no pack and no dispatcher leave the dispatcher as it is (the dispatcher gap stays named).
func writePathDispatcher(next controller.Dispatcher, pack *trustpack.Pack) (controller.Dispatcher, error) {
	if absent(next) || pack == nil {
		return next, nil
	}
	ds, ok := pack.DescriptorsV3()
	if !ok {
		return next, nil
	}
	var bound []binding.Descriptor
	for i := range ds {
		if ds[i].AdapterBinding == nil {
			continue
		}
		d, err := binding.FromDescriptor(&ds[i])
		if err != nil {
			return nil, fmt.Errorf("cmd/core: the binding of a capability descriptor: %w", err)
		}
		bound = append(bound, d)
	}
	table, err := binding.New(bound)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the binding table: %w", err)
	}
	return bridge.BoundDispatcher{Table: table, Next: next}, nil
}
