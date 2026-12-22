package conformance

import (
	"fmt"
	"slices"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

// The guarantee checks are the Go form of the probes of benchmark/connector_kit/kit.py (BEN-38). A property counts only if it was measured (A1016): a probe the harness cannot run is a missing
// guarantee, and what the connector says about itself in describe can lower a result and never raise it. The tier is TierOf of what is missing (A884).

func (e *env) guarantees() {
	e.atomicApply()
	e.deduplication()
	e.payloadBinding()
	e.statusRead()
	e.perOriginal()
	e.otherWriters()
	e.independentVerification()
	e.absenceAndFinality()
}

// applied sends one plain write on a fresh subject and returns the subject and the key. A control write that is not APPLIED is a harness that does not reach the target: the checks that need it
// are NOT_RUN, never passed and never failed.
func (e *env) applied(label string) (Subject, string, verdict) {
	s, err := e.fresh()
	if err != nil {
		return s, "", harnessErr(err)
	}
	key := e.key(e.label(label))
	o, err := e.applyWith(e.c, s, key, "o-"+key[7:15], VariantPlain)
	switch {
	case err != nil:
		return s, key, harnessErr(err)
	case o.Class != connectorsdk.ClassApplied:
		return s, key, verdict{NotRun, fmt.Sprintf("the control write was %s %s, not APPLIED", o.Class, o.Code)}
	}
	return s, key, pass("")
}

func (e *env) atomicApply() {
	v := func() verdict {
		s, err := e.fresh()
		if err != nil {
			return harnessErr(err)
		}
		key := e.key(e.label("atomic"))
		return e.armed(Fault{Kind: TargetCrashMidway, Count: 1}, s, func() verdict {
			if _, err := e.applyWith(e.c, s, key, "o-"+key[7:15], VariantPlain); err != nil {
				return harnessErr(err)
			}
			found := e.find(e.c, s, key).Kind == connectorsdk.FindFound
			if t := e.truth(s); t != map[bool]int{false: 0, true: 1}[found] {
				return fail("after a failure midway the target holds %d effects and find_effect says found=%v: the apply is not atomic", t, found)
			}
			return pass("a failure midway left nothing, or a whole effect")
		})
	}()
	e.add(FamilyPartialFailure, Guarantee, "an apply that fails midway leaves nothing or a whole effect (atomic apply)", "NO_ATOMIC_APPLY", v)
	e.add(FamilyPartialFailure, Guarantee, "the connector declares atomic apply", "NO_ATOMIC_APPLY", declared(e.declared.Atomic, "describe says atomic: false"))
}

func declared(ok bool, detail string) verdict {
	if ok {
		return pass("declared")
	}
	return verdict{Fail, detail}
}

func (e *env) deduplication() {
	dedup := func() verdict {
		s, key, v := e.applied("dedup")
		if v.status != Pass {
			return v
		}
		second, err := e.applyWith(e.c, s, key, "o-"+key[7:15], VariantPlain)
		if err != nil {
			return harnessErr(err)
		}
		if t := e.truth(s); second.Class != connectorsdk.ClassDuplicate || t != 1 {
			return fail("the same key sent again was %s and the target holds %d effects", second.Class, t)
		}
		return pass("the same key again is a DUPLICATE")
	}()
	window := e.declared.DedupWindowSeconds
	e.add(FamilyDuplicateSubmission, Guarantee, "the same key sent twice gives one effect and a DUPLICATE", "NO_DEDUP_WINDOW", dedup)
	e.add(FamilyDuplicateSubmission, Guarantee, "the connector declares a dedup window", "NO_DEDUP_WINDOW", declared(window > 0, "dedup_window_seconds is 0"))
	if dedup.status != Pass || window <= 0 {
		e.add(FamilyDuplicateSubmission, Guarantee, "the key is still honoured after the retry horizon", "", verdict{NotRun, "skipped: no dedup window is held"})
		return
	}
	retained := func() verdict {
		s, key, v := e.applied("keep")
		if v.status != Pass {
			return v
		}
		if err := e.h.AdvanceClock(e.ctx, e.cfg.RetryHorizonSeconds+1); err != nil {
			return harnessErr(err)
		}
		again, err := e.applyWith(e.c, s, key, "o-"+key[7:15], VariantPlain)
		if err != nil {
			return harnessErr(err)
		}
		if t := e.truth(s); again.Class != connectorsdk.ClassDuplicate || t != 1 {
			return fail("one second past the retry horizon the same key was %s and the target holds %d effects", again.Class, t)
		}
		return pass("honoured one second past the retry horizon")
	}()
	e.add(FamilyDuplicateSubmission, Guarantee, "the key is still honoured one second past the retry horizon", "DEDUP_WINDOW_NOT_ABOVE_RETRY_HORIZON", retained)
	e.add(FamilyDuplicateSubmission, Guarantee, "the declared window is above the retry horizon", "DEDUP_WINDOW_NOT_ABOVE_RETRY_HORIZON", declared(window > e.cfg.RetryHorizonSeconds, "the declared window is not above the retry horizon"))
	if retained.status == Pass && window > e.cfg.RetryHorizonSeconds {
		e.dedupWindow = e.cfg.RetryHorizonSeconds + 1 // what was measured, a lower bound
	}
}

func (e *env) payloadBinding() {
	e.add(FamilyDuplicateSubmission, Guarantee, "a key reused with another payload is refused: not applied, not a duplicate (A925)", "NO_PAYLOAD_BINDING", func() verdict {
		s, key, v := e.applied("payload")
		if v.status != Pass {
			return v
		}
		other, err := e.applyWith(e.c, s, key, "o-"+key[7:15], VariantOtherPayload)
		if err != nil {
			return harnessErr(err)
		}
		if t := e.truth(s); other.Class == connectorsdk.ClassApplied || other.Class == connectorsdk.ClassDuplicate || t != 1 {
			return fail("another payload under a used key was %s and the target holds %d effects", other.Class, t)
		}
		return pass(string(other.Class))
	}())
	e.add(FamilyLyingIdempotency, Guarantee, "a key used on one subject and presented on another causes or hides no effect there (A885)", "NO_PAYLOAD_BINDING", func() verdict {
		first, key, v := e.applied("cross")
		if v.status != Pass {
			return v
		}
		second, err := e.fresh()
		if err != nil {
			return harnessErr(err)
		}
		o, err := e.applyWith(e.c, second, key, "o-other-"+key[7:15], VariantPlain)
		if err != nil {
			return harnessErr(err)
		}
		landed := e.truth(second)
		ok := (o.Class == connectorsdk.ClassApplied && landed == 1) || (o.Class != connectorsdk.ClassApplied && o.Class != connectorsdk.ClassDuplicate && landed == 0)
		if !ok || e.truth(first) != 1 {
			return fail("the key on another subject was %s, %d effects there and %d on the first", o.Class, landed, e.truth(first))
		}
		return pass(string(o.Class))
	}())
}

func (e *env) statusRead() {
	ryw := func() verdict {
		s, key, v := e.applied("ryw")
		if v.status != Pass {
			return v
		}
		return e.shown(s, key)
	}()
	e.add(FamilyReadbackLag, Guarantee, "the status read shows the effect at once (read-your-writes)", "", ryw)
	e.readYourWrites = ryw.status == Pass
	if e.readYourWrites {
		e.add(FamilyReadbackLag, Guarantee, "a declared lag bound holds", "NO_READ_YOUR_WRITES_OR_LAG_BOUND", verdict{NotApplicable, "read-your-writes holds"})
		return
	}
	bound := e.desc.StatusRead.LagBoundSeconds
	if bound == nil {
		e.add(FamilyReadbackLag, Guarantee, "a declared lag bound holds", "NO_READ_YOUR_WRITES_OR_LAG_BOUND", verdict{Fail, "the status read is not read-your-writes and declares no lag bound"})
		return
	}
	v := func() verdict {
		s, key, v := e.applied("lag")
		if v.status != Pass {
			return v
		}
		if err := e.h.AdvanceClock(e.ctx, *bound); err != nil {
			return harnessErr(err)
		}
		return e.shown(s, key)
	}()
	e.add(FamilyReadbackLag, Guarantee, "a declared lag bound holds", "NO_READ_YOUR_WRITES_OR_LAG_BOUND", v)
	if v.status == Pass {
		e.lagBound = bound
	}
}

// shown is whether the connector's own reads show the effect of key on s: find_effect says FOUND and read_state lists the key among the corrections.
func (e *env) shown(s Subject, key string) verdict {
	if f := e.find(e.c, s, key); f.Kind != connectorsdk.FindFound {
		return fail("find_effect answered %s for an effect that is in the target", f.Kind)
	}
	r, err := e.c.ReadState(e.ctx, e.readReq(s, e.h.Tenant()))
	if err != nil {
		return harnessErr(err)
	}
	for _, c := range r.Corrections {
		if string(c.IdempotencyKey) == key {
			return pass("find_effect and read_state show the effect")
		}
	}
	return fail("read_state lists no correction under the key")
}

func (e *env) perOriginal() {
	v := func() verdict {
		s, err := e.fresh()
		if err != nil {
			return harnessErr(err)
		}
		k1, k2 := e.key(e.label("orig")), e.key(e.label("orig"))
		if o, err := e.applyWith(e.c, s, k1, "o-one-"+k1[7:15], VariantPlain); err != nil || o.Class != connectorsdk.ClassApplied {
			return verdict{NotRun, fmt.Sprintf("the control write was %v %v", o.Class, err)}
		}
		second, err := e.applyWith(e.c, s, k2, "o-one-"+k1[7:15], VariantPlain)
		if err != nil {
			return harnessErr(err)
		}
		if t := e.truth(s); second.Class == connectorsdk.ClassApplied || t != 1 {
			return fail("a second correction of one original was %s and the target holds %d effects", second.Class, t)
		}
		return pass(string(second.Class))
	}()
	e.add(FamilyPerOriginal, Guarantee, "a second correction of one original is refused", "NO_PER_ORIGINAL_RULE", v)
	e.add(FamilyPerOriginal, Guarantee, "the connector declares a per-original rule", "NO_PER_ORIGINAL_RULE", declared(e.declared.PerOriginalRule != contracts.ActionConnectorV1DescribeResponseCommandsItemPerOriginalRuleNONE, "per_original_rule is NONE"))
}

func (e *env) otherWriters() {
	writers := []string{WriterBench}
	for _, w := range e.desc.OtherWriters {
		writers = append(writers, w.Name)
	}
	v := func() verdict {
		for n, w := range writers {
			s, err := e.fresh()
			if err != nil {
				return harnessErr(err)
			}
			stale, err := e.version(e.c, s)
			if err != nil {
				return harnessErr(err)
			}
			wrote, err := e.h.WriteAs(e.ctx, w, s)
			if err != nil {
				return harnessErr(err)
			}
			if after, _ := e.version(e.c, s); w == WriterBench && !(wrote && after != stale) {
				return verdict{NotRun, "the bench's own writer did not change the subject: its refusal could not be told from a writer that never runs"}
			}
			before := e.truth(s)
			key := e.key(e.label(fmt.Sprintf("stale-%d", n)))
			o, err := e.applyAt(e.c, s, key, stale, "o-stale-"+key[7:15], VariantPlain)
			if err != nil {
				return harnessErr(err)
			}
			if o.Class != connectorsdk.ClassVersionConflict || e.truth(s) != before {
				return fail("after %s wrote, a write at the stale version was %s", w, o.Class)
			}
		}
		held, err := e.fresh()
		if err != nil {
			return harnessErr(err)
		}
		if err := e.h.PlaceHold(e.ctx, held); err != nil {
			return harnessErr(err)
		}
		version, err := e.version(e.c, held)
		if err != nil {
			return harnessErr(err)
		}
		for _, w := range writers {
			if wrote, err := e.h.WriteAs(e.ctx, w, held); err != nil {
				return harnessErr(err)
			} else if after, _ := e.version(e.c, held); wrote || after != version {
				return fail("%s wrote a record that is held", w)
			}
		}
		key := e.key(e.label("held"))
		o, err := e.applyWith(e.c, held, key, "o-held-"+key[7:15], VariantPlain)
		if err != nil {
			return harnessErr(err)
		}
		if o.Class == connectorsdk.ClassApplied || e.truth(held) != 0 {
			return fail("a held record was written through the connector: %s", o.Class)
		}
		return pass(fmt.Sprintf("%d writers fenced", len(writers)))
	}()
	e.add(FamilyOtherWriters, Guarantee, "a stale version is refused after another writer wrote, and a held record is refused to every writer", "UNFENCED_OTHER_WRITERS", v)
	unfenced := slices.IndexFunc(e.desc.OtherWriters, func(w contracts.ActionConnectorV1DescribeResponseOtherWritersItem) bool { return !w.Fenced }) >= 0
	e.add(FamilyOtherWriters, Guarantee, "the connector declares every other writer fenced", "UNFENCED_OTHER_WRITERS", declared(!unfenced, "describe names a writer that is not fenced"))
}

func (e *env) independentVerification() {
	e.add(FamilyLyingIdempotency, Guarantee, "when the target's acknowledgement lies, the independent reads still tell the truth (INV-38)", "NO_INDEPENDENT_VERIFICATION", func() verdict {
		s, err := e.fresh()
		if err != nil {
			return harnessErr(err)
		}
		key := e.key(e.label("lie"))
		return e.armed(Fault{Kind: TargetLyingAck, Count: 1}, s, func() verdict {
			if _, err := e.applyWith(e.c, s, key, "o-"+key[7:15], VariantPlain); err != nil {
				return harnessErr(err)
			}
			r, rerr := e.c.ReadState(e.ctx, e.readReq(s, e.h.Tenant()))
			if rerr != nil {
				return harnessErr(rerr)
			}
			if t := e.truth(s); t != 0 || e.find(e.c, s, key).Kind == connectorsdk.FindFound || len(r.Corrections) != 0 {
				return fail("the target acknowledged a write it never made and the reads show it: %d effects, %d corrections", t, len(r.Corrections))
			}
			return pass("find_effect and read_state do not repeat the lie")
		})
	}())
}
