package effectfinding

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/outcome/effectverify"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// Config wires a Writer. Every port is required.
type Config struct {
	Clock  Clock
	Reader EffectReader
	Store  Store
}

// Writer reads find_effect for a write whose outcome is not known and keeps the finding on the Record.
type Writer struct{ cfg Config }

// New checks the wiring. A missing port is an error here, never a silent default (fail closed).
func New(cfg Config) (*Writer, error) {
	if cfg.Clock == nil || cfg.Reader == nil || cfg.Store == nil {
		return nil, fmt.Errorf("%sthe clock, the reader and the store are all required", errPrefix)
	}
	return &Writer{cfg: cfg}, nil
}

// The shapes of the ids a request names (common.v1 TenantId and CorrelationId, record-event ObjectRef).
var (
	tenantRe      = regexp.MustCompile(`^ten_[0-9A-Za-z]{2,32}$`)
	correlationRe = regexp.MustCompile(`^corr_[0-9A-Za-z]{2,32}$`)
	readIDRe      = regexp.MustCompile(`^[a-z]{2,6}_[0-9A-Za-z_]{2,64}$`)
)

// maxSeconds is the largest number of seconds that a Duration holds. A number of seconds above it is no number the clock can add.
const maxSeconds = math.MaxInt64 / int64(time.Second)

// validate checks the request before anything is read or written. The two numbers that come from the qualification record and the pack are not checked for presence here: a missing one is its own fault.
func (r Request) validate() error {
	var problem string
	switch {
	case !tenantRe.MatchString(r.TenantID):
		problem = "the tenant"
	case !correlationRe.MatchString(r.CorrelationID):
		problem = "the correlation"
	case !readIDRe.MatchString(r.ReadID):
		problem = "the read id"
	case !packIDRe.MatchString(r.Capability):
		problem = "the capability"
	case !resourceRefRe.MatchString(r.TargetRef):
		problem = "the target"
	case r.SubjectRef == "" || r.IdempotencyKey == "":
		problem = "the subject or the idempotency key"
	case r.SlotKey == "" || r.SlotEpoch < 1:
		problem = "the slot"
	case r.DispatchedAt.IsZero():
		problem = "the dispatch time"
	case r.SettleWindowSeconds != nil && (*r.SettleWindowSeconds < 0 || *r.SettleWindowSeconds > maxSeconds):
		problem = "the settle window"
	case r.InFlightHorizonSeconds != nil && (*r.InFlightHorizonSeconds < 0 || *r.InFlightHorizonSeconds > maxSeconds):
		problem = "the in-flight horizon"
	case r.MaxAge < 0:
		problem = "the freshness limit"
	case r.RemedyWatch != nil && (r.RemedyWatch.SlotKey != r.SlotKey || r.RemedyWatch.SlotEpoch != r.SlotEpoch):
		problem = "the remedy watch (it is not of the slot this read is about)"
	}
	if problem != "" {
		return fmt.Errorf("%w: %s", ErrRequest, problem)
	}
	return nil
}

// Record runs one read. It fails closed and in this order, and nothing is read or written until the step before it holds:
//
//  1. the request is well formed and the context has a deadline (ErrRequest);
//  2. the settle window and the in-flight horizon are present (ErrNoSettleTime, ErrNoInFlightHorizon): both come from the pack and the qualification record and neither has a default;
//  3. the settle window is over (*verifier.ErrSettleWindowOpen);
//  4. the read has no finding yet: a redelivery gets the first delivery's finding and nothing is asked or written;
//  5. find_effect is read, and effectverify.Decide says what the answer means;
//  6. a finding is written for the answer Outcome believes (Decision.Answer) and for no other: the event and the slot finding in one transaction, the event first.
//
// A read that gave no usable answer returns its verdict with its reason and writes nothing: no finding on the Record is what recovery reads as "no absence on record". A result is returned only when what it
// says is on the Record; any error returns an empty Result.
func (w *Writer) Record(ctx context.Context, r Request) (Result, error) {
	if _, ok := ctx.Deadline(); !ok {
		return Result{}, fmt.Errorf("%w: the context needs a deadline", ErrRequest)
	}
	if err := r.validate(); err != nil {
		return Result{}, err
	}
	if r.SettleWindowSeconds == nil {
		return Result{}, effectverify.ErrNoSettleTime
	}
	if r.InFlightHorizonSeconds == nil {
		return Result{}, effectverify.ErrNoInFlightHorizon
	}
	settleUntil := r.DispatchedAt.Add(time.Duration(*r.SettleWindowSeconds) * time.Second)
	inFlightUntil := r.DispatchedAt.Add(time.Duration(*r.InFlightHorizonSeconds) * time.Second)
	if w.cfg.Clock.Now().Before(settleUntil) {
		return Result{}, &verifier.ErrSettleWindowOpen{ReadyAt: settleUntil}
	}

	if rec, ok, err := w.cfg.Store.Find(ctx, r.TenantID, r.CorrelationID, r.ReadID); err != nil {
		return Result{}, fmt.Errorf("%sthe finding of the read could not be looked up: %w", errPrefix, err)
	} else if ok {
		return replayed(rec)
	}

	answer, readErr := w.cfg.Reader.FindEffect(ctx, Query{TenantID: r.TenantID, SubjectRef: r.SubjectRef, IdempotencyKey: r.IdempotencyKey})
	now := w.cfg.Clock.Now().UTC()
	in := effectverify.Input{Finding: findingOf(r, answer, now), ReadErr: readErr, Now: now, SettleUntil: settleUntil, InFlightUntil: inFlightUntil, WatchDeadline: r.WatchDeadline, MaxAge: r.MaxAge}
	d, err := effectverify.Decide(in)
	if err != nil {
		return Result{}, err
	}
	res := Result{Verdict: d.Verdict, Reason: d.Reason, Answer: d.Answer, AbsenceProven: d.AbsenceProven}
	if d.Answer == "" {
		return res, nil
	}

	write := Write{TenantID: r.TenantID, CorrelationID: r.CorrelationID, ReadID: r.ReadID,
		Finding: Finding{Answer: d.Answer, Capability: r.Capability, TargetRef: r.TargetRef, AsOf: in.Finding.AsOf, InFlightHorizonSeconds: *r.InFlightHorizonSeconds, PredicateResult: string(d.Verdict)}}
	if d.Verdict == verifier.Achieved && d.Answer == effectverify.Found {
		write.Watch = r.RemedyWatch
	}
	switch d.Answer {
	case effectverify.AbsentAuthoritative:
		write.Slot = &SlotFinding{Key: r.SlotKey, Epoch: r.SlotEpoch, State: SlotEffectAbsentConfirmed, AsOf: in.Finding.AsOf}
	case effectverify.Found:
		write.Slot = &SlotFinding{Key: r.SlotKey, Epoch: r.SlotEpoch, State: SlotEffectConfirmed, AsOf: in.Finding.AsOf}
		write.Settle = r.SlotWasUnknown // A1167: only a confirmed finding of an UNKNOWN slot settles it; an absent finding never does
	}
	rec, err := w.cfg.Store.Record(ctx, write)
	if errors.Is(err, ErrAlreadyRecorded) {
		// Another delivery of the same read stored its finding first. Its finding is the read's, and nothing of ours is on the Record.
		other, ok, ferr := w.cfg.Store.Find(ctx, r.TenantID, r.CorrelationID, r.ReadID)
		if ferr != nil || !ok {
			return Result{}, fmt.Errorf("%sthe read has a finding that cannot be found: %w", errPrefix, errors.Join(err, ferr))
		}
		return replayed(other)
	}
	if err != nil {
		return Result{}, fmt.Errorf("%sthe finding could not be recorded: %w", errPrefix, err)
	}
	res.EventID = rec.EventID
	return res, nil
}

// replayed is the result of a read that already had its finding: the first delivery's, with the verdict the finding stored (A1192, A1156). The verdict is read from the Record and never decided again, and a
// finding that holds none is an error (ErrNoStoredVerdict), never a result with no verdict. The reason is not stored, so it is not returned.
func replayed(rec Recorded) (Result, error) {
	if rec.PredicateResult == "" {
		return Result{}, fmt.Errorf("%sthe finding %s: %w", errPrefix, rec.EventID, ErrNoStoredVerdict)
	}
	return Result{Verdict: verifier.Verdict(rec.PredicateResult), Answer: rec.Answer, AbsenceProven: rec.Answer == effectverify.AbsentAuthoritative, EventID: rec.EventID, Replayed: true}, nil
}

// findingOf turns the connector's answer into the finding effectverify reads. The predicate result of a FOUND effect is whether it is the effect of the command the write carried; with no expected command, or
// no effect in the answer, it cannot be evaluated (nil). An instant is the connector's own; FOUND and NOT_YET_KNOWN carry none in the contract, and one that is absent is the instant of the read. An
// ABSENT_AUTHORITATIVE answer with no instant keeps none, and effectverify reads that as malformed.
func findingOf(r Request, a Answer, now time.Time) effectverify.Finding {
	f := effectverify.Finding{Kind: a.Kind, AsOf: a.AsOf}
	if f.AsOf.IsZero() && a.Kind != effectverify.AbsentAuthoritative {
		f.AsOf = now
	}
	if a.Kind == effectverify.Found && a.Effect != nil && r.ExpectedCommand != "" {
		match := a.Effect.Command == r.ExpectedCommand
		f.Matches = &match
	}
	return f
}
