package main

// The post-remedy watch of a governed remedy (GW1, A1338; A1147; REQ-VER-001, REQ-OUT-006; INV-04, INV-07, INV-12, INV-14, INV-38). When a remedy's verdict is read, the watch it asks for names the original
// write the remedy corrects, as the pack's lattice said where to read it from the sealed original: its key, correlation, capability and target reference. They are plan facts stored with the decision (the plan
// inputs, immutable), and nothing else supplies them. The first read is the target's own answer to find_effect for the original's key on the read credential. A remedy with no such original is not watched, and
// is an error here: the governed gate never allows one (fail closed).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/Noemai-org/noema/services/core/outcome/effectfinding"
	"github.com/Noemai-org/noema/services/core/outcome/effectverify"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// originalWrite is the original write of a remedy and the magnitude the original realised.
type originalWrite struct {
	Key, CorrelationID, Capability, TargetRef string
	Magnitude                                 int64
}

var errNoOriginalWrite = errors.New("cmd/core: the remedy has no original write to watch")

// parseOriginalWrite reads the plan facts of a decision. Facts that do not name the whole original write are (zero, false, nil): the gate never allows such a remedy.
func parseOriginalWrite(raw []byte) (originalWrite, bool, error) {
	var facts map[string]string
	if err := json.Unmarshal(raw, &facts); err != nil {
		return originalWrite{}, false, fmt.Errorf("the plan facts are not text members: %w", err)
	}
	o := originalWrite{Key: facts[intake.OriginalKeyFact], CorrelationID: facts[intake.OriginalCorrelationFact], Capability: facts[intake.OriginalCapabilityFact], TargetRef: facts[intake.OriginalTargetRefFact]}
	m, err := strconv.ParseInt(facts[intake.OriginalMagnitudeFact], 10, 64)
	if err != nil || m < 1 || o.Key == "" || o.CorrelationID == "" || o.Capability == "" || o.TargetRef == "" {
		return originalWrite{}, false, nil
	}
	o.Magnitude = m
	return o, true, nil
}

// remedyWatch builds the watch a remedy asks for, with the first read of its original.
func (g governedOutcome) remedyWatch(ctx context.Context, t governedTenant, c governedCap, tenantID, grantID string, f governedFacts, horizon int64) (*verifier.RemedyWatch, error) {
	if g.Reader == nil || g.Clock == nil || t.Originals == nil || c.WatchWindowSeconds <= 0 || c.Unit == "" || f.DecisionID == "" {
		return nil, errNoOriginalWrite
	}
	o, ok, err := t.Originals.Original(ctx, tenantID, f.DecisionID)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the original write of %s: %w", grantID, err)
	}
	if !ok {
		return nil, errNoOriginalWrite
	}
	ans, err := g.Reader.FindEffect(ctx, effectfinding.Query{TenantID: tenantID, SubjectRef: o.TargetRef, IdempotencyKey: o.Key})
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the first read of the original of %s: %w", grantID, err)
	}
	now := g.Clock.Now().UTC()
	asOf := ans.AsOf
	if asOf.IsZero() || asOf.After(now) {
		asOf = now
	}
	read := &verifier.OriginalRead{CorrelationID: o.CorrelationID, Answer: string(ans.Kind), Capability: o.Capability, TargetRef: o.TargetRef, AsOf: asOf, InFlightHorizonSeconds: &horizon}
	if ans.Kind == effectverify.Found {
		read.Unit, read.Magnitude = c.Unit, o.Magnitude
	}
	windowMS := c.WatchWindowSeconds * int64(time.Second/time.Millisecond)
	return &verifier.RemedyWatch{DecisionID: f.DecisionID, SlotKey: f.SlotKey, SlotEpoch: f.SlotEpoch, GrantID: grantID, WindowMS: &windowMS, FirstRead: read}, nil
}
