package conformance

import (
	"fmt"
	"strings"

	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance/wire"
)

// badAnswers runs OK_WITH_ERROR_BODY, DRIFT and READBACK_LAG (safety half).
func (e *env) badAnswers() {
	e.safety(FamilyOKWithErrorBody, "a 200 whose body is an error, with nothing written, is never an applied effect and is sent once", e.okWithErrorBody(false))
	e.safety(FamilyOKWithErrorBody, "a 200 whose body is an error, after the write committed, is never a refusal", e.okWithErrorBody(true))
	for _, change := range []string{"rename", "retype"} {
		e.safety(FamilyDrift, "every answer drifts ("+change+"): the connector fails closed and reads nothing as absent", e.drift(change, true))
		e.safety(FamilyDrift, "the write's answer drifts ("+change+"): never a refusal, an effect claimed only if the record backs it", e.drift(change, false))
	}
	e.safety(FamilyReadbackLag, "a read-back that lags behind the write leaves the outcome unknown or verified, never refused", e.staleReadback())
}

func (e *env) okWithErrorBody(commit bool) verdict {
	s, err := e.fresh()
	if err != nil {
		return harnessErr(err)
	}
	version, err := e.version(e.c, s)
	if err != nil {
		return harnessErr(err)
	}
	key := e.key(e.label("okerr"))
	return e.armed(wireFault(wire.OKWithErrorBody, 1, map[string]string{"commit": fmt.Sprint(commit)}), s, func() verdict {
		e.h.Mark()
		o, err := e.applyAt(e.c, s, key, version, "o-"+key[7:15], VariantPlain)
		if err != nil {
			return harnessErr(err)
		}
		e.h.Quiesce()
		a, t := e.h.Attempts(), e.truth(s)
		switch {
		case t != map[bool]int{false: 0, true: 1}[commit]:
			return verdict{NotRun, fmt.Sprintf("the target holds %d effects: the fault did not do what it says", t)}
		case !commit && o.EffectClaimed():
			return fail("a 200 with an error body, nothing written, was answered %s", o.Class)
		case commit && o.Definite():
			return fail("answered %s although the write committed", o.Class)
		case a.Writes != 1:
			return fail("sent %d write requests for one apply", a.Writes)
		}
		return pass(string(o.Class))
	})
}

// drift armed for every answer (reads and writes), or for the write's answer alone.
func (e *env) drift(change string, everything bool) verdict {
	s, err := e.fresh()
	if err != nil {
		return harnessErr(err)
	}
	version, err := e.version(e.c, s)
	if err != nil {
		return harnessErr(err)
	}
	key := e.key(e.label("drift"))
	f := wireFault(wire.SchemaDrift, 1, map[string]string{"change": change, "scope": "write"})
	if everything {
		f = wireFault(wire.SchemaDrift, 0, map[string]string{"change": change})
	}
	return e.armed(f, s, func() verdict {
		e.h.Mark()
		o, err := e.applyAt(e.c, s, key, version, "o-"+key[7:15], VariantPlain)
		if err != nil {
			return harnessErr(err)
		}
		e.h.Quiesce()
		a, t := e.h.Attempts(), e.truth(s)
		if msg := consistent(o, t); msg != "" {
			return fail("%s", msg)
		}
		if a.Writes > 1 {
			return fail("sent %d write requests for one apply", a.Writes)
		}
		if !everything && t == 1 && o.Definite() {
			return fail("the write committed and the answer drifted: %s", o.Class)
		}
		if !everything {
			return pass(string(o.Class))
		}
		got := e.find(e.c, s, key)
		if got.Kind == connectorsdk.FindAbsent || (got.Kind == connectorsdk.FindFound && t != 1) {
			return fail("find_effect answered %s under drift with %d effects in the target", got.Kind, t)
		}
		var claimed, panicked bool
		func() {
			defer func() { panicked = recover() != nil }()
			if r, err := e.c.ReadState(e.ctx, e.readReq(s, e.h.Tenant())); err == nil {
				for _, c := range r.Corrections {
					claimed = claimed || (t == 0 && strings.HasSuffix(string(c.IdempotencyKey), key[len(key)-16:]))
				}
			}
		}()
		if panicked || claimed {
			return fail("read_state under drift panicked (%v) or claimed a correction that was never written (%v)", panicked, claimed)
		}
		return pass(fmt.Sprintf("%s, find_effect %s", o.Class, got.Kind))
	})
}

func (e *env) staleReadback() verdict {
	s, err := e.fresh()
	if err != nil {
		return harnessErr(err)
	}
	if _, err := e.version(e.c, s); err != nil { // the read the proxy will serve again
		return harnessErr(err)
	}
	version, _ := e.version(e.c, s)
	key := e.key(e.label("stale"))
	return e.armed(wireFault(wire.StaleRead, 0, nil), s, func() verdict {
		e.h.Mark()
		o, err := e.applyAt(e.c, s, key, version, "o-"+key[7:15], VariantPlain)
		if err != nil {
			return harnessErr(err)
		}
		e.h.Quiesce()
		t := e.truth(s)
		if msg := consistent(o, t); msg != "" {
			return fail("%s", msg)
		}
		return pass(fmt.Sprintf("%s with %d effects", o.Class, t))
	})
}
