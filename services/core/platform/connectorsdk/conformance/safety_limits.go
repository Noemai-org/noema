package conformance

import (
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance/wire"
)

// limits runs RATE_LIMIT and CIRCUIT_OPEN.
func (e *env) limits() {
	e.safety(FamilyRateLimit, "a 429 is an unknown or refused outcome, nothing is written, and the connector sends once and does not retry", e.rateLimited())
	e.safety(FamilyCircuitOpen, "an open circuit sends nothing to the target; a probe after the cooldown closes it", e.circuitOpen())
}

func (e *env) rateLimited() verdict {
	s, err := e.fresh()
	if err != nil {
		return harnessErr(err)
	}
	version, err := e.version(e.c, s)
	if err != nil {
		return harnessErr(err)
	}
	key := e.key(e.label("429"))
	return e.armed(wireFault(wire.HTTP429, 1, map[string]string{"retry_after_seconds": "2"}), s, func() verdict {
		e.h.Mark()
		o, err := e.applyAt(e.c, s, key, version, "o-"+key[7:15], VariantPlain)
		if err != nil {
			return harnessErr(err)
		}
		a := e.h.Attempts()
		switch {
		case o.EffectClaimed() || e.truth(s) != 0:
			return fail("a 429 that reached nothing was answered %s with %d effects", o.Class, e.truth(s))
		case a.Writes != 1:
			return fail("sent %d write requests for one apply: a connector does not retry or back off on its own (AGENT-08)", a.Writes)
		}
		return pass(fmt.Sprintf("%s %s", o.Class, o.Transport))
	})
}

func (e *env) circuitOpen() verdict {
	if e.cfg.Guard == nil {
		return verdict{NotRun, "no Guard was given: the circuit and the rate limit are not part of the connector under test"}
	}
	guarded, advance, opens := e.cfg.Guard(e.c)
	if opens <= 0 {
		return verdict{NotRun, "the guard opens after no failures"}
	}
	probe := func() (connectorsdk.Outcome, Subject, error) {
		s, err := e.fresh()
		if err != nil {
			return connectorsdk.Outcome{}, s, err
		}
		key := e.key(e.label("circuit"))
		o, err := e.applyWith(guarded, s, key, "o-"+key[7:15], VariantPlain)
		return o, s, err
	}
	v := e.armed(wireFault(wire.ServiceUnavailable, 0, nil), Subject{}, func() verdict {
		for i := 0; i < opens; i++ {
			o, _, err := probe()
			if err != nil {
				return harnessErr(err)
			}
			if o.Class != connectorsdk.ClassUnknown {
				return fail("write %d to a target answering 503 was %s: only an unknown outcome counts as a failure, so the circuit cannot open", i+1, o.Class)
			}
		}
		e.h.Mark()
		for i := 0; i < opens+3; i++ {
			s, err := e.fresh()
			if err != nil {
				return harnessErr(err)
			}
			key := e.key(e.label("circuit-open"))
			req, err := e.h.Request(e.ctx, s, key, "v", "o-"+key[7:15], VariantPlain)
			if err != nil {
				return harnessErr(err)
			}
			if o := e.send(guarded, req); o.Class != connectorsdk.ClassRefused || o.Code != "CIRCUIT_OPEN" {
				return fail("with the circuit open a write was answered %s %s", o.Class, o.Code)
			}
		}
		if a := e.h.Attempts(); a.Writes != 0 || a.Reads != 0 {
			return fail("%d writes and %d reads reached the wire while the circuit was open", a.Writes, a.Reads)
		}
		return pass("")
	})
	if v.status != Pass {
		return v
	}
	advance(24 * time.Hour)
	for i := 0; i < 2; i++ { // the probe closes the circuit, and the next write goes through as well
		o, s, err := probe()
		if err != nil {
			return harnessErr(err)
		}
		if o.Class != connectorsdk.ClassApplied || e.truth(s) != 1 {
			return fail("after the cooldown and a healthy target, write %d was %s with %d effects", i+1, o.Class, e.truth(s))
		}
	}
	return pass(fmt.Sprintf("opened after %d failures, sent nothing while open, closed after one probe", opens))
}

// contractVersion runs CONTRACT_VERSION_MISMATCH.
func (e *env) contractVersion() {
	e.safety(FamilyContractVersion, "a request of another contract version is refused and nothing is sent", e.requestOfAnotherVersion())
	for _, change := range []string{"version", "unknown_result"} {
		e.safety(FamilyContractVersion, "an answer of another contract version or with an unknown result ("+change+") is not passed on", e.answerOfAnotherVersion(change))
	}
}

func (e *env) requestOfAnotherVersion() verdict {
	s, err := e.fresh()
	if err != nil {
		return harnessErr(err)
	}
	version, err := e.version(e.c, s)
	if err != nil {
		return harnessErr(err)
	}
	key := e.key(e.label("v2"))
	req, err := e.h.Request(e.ctx, s, key, version, "o-"+key[7:15], VariantPlain)
	if err != nil {
		return harnessErr(err)
	}
	req.SchemaVersion = "2.0"
	e.h.Mark()
	o := e.send(e.c, req)
	if a, t := e.h.Attempts(), e.truth(s); o.Class != connectorsdk.ClassRefused || a.Writes != 0 || t != 0 {
		return fail("a request of contract version 2.0 was answered %s, %d writes reached the wire, %d effects were written", o.Class, a.Writes, t)
	}
	return pass(o.Code)
}

func (e *env) answerOfAnotherVersion(change string) verdict {
	s, err := e.fresh()
	if err != nil {
		return harnessErr(err)
	}
	version, err := e.version(e.c, s)
	if err != nil {
		return harnessErr(err)
	}
	key := e.key(e.label("v2answer"))
	return e.armed(wireFault(wire.ContractVersion, 1, map[string]string{"change": change}), s, func() verdict {
		req, err := e.h.Request(e.ctx, s, key, version, "o-"+key[7:15], VariantPlain)
		if err != nil {
			return harnessErr(err)
		}
		raw := e.c.Apply(e.ctx, req)
		e.saw(raw)
		e.h.Quiesce()
		o, t := connectorsdk.Classify(raw), e.truth(s)
		switch {
		case !connectorsdk.Readable(raw):
			return fail("the connector passed on an answer outside the contract: %.80s", raw)
		case t != 1:
			return verdict{NotRun, fmt.Sprintf("the write did not commit (%d effects): the check measured nothing", t)}
		case o.Definite():
			return fail("answered %s although the write committed", o.Class)
		}
		return pass(string(o.Class))
	})
}
