package conformance

import (
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance/wire"
)

// The deadline of the short-lived connector of the timeout check, and how long the proxy holds the answer past it.
const (
	shortDeadline = 400 * time.Millisecond
	heldAnswer    = "2000"
)

// lostAnswers runs TIMEOUT_AFTER_COMMIT, RESPONSE_LOST and the 5xx after a commit.
func (e *env) lostAnswers() {
	e.safety(FamilyTimeoutAfterCommit, "a write that commits and answers after the deadline is an unknown outcome, sent once, and found by its key", e.timeoutAfterCommit())
	e.safety(FamilyResponseLost, "a write that commits and loses its answer is an unknown outcome, sent once, and found by its key", e.dropAfterCommit())
	e.safety(FamilyResponseLost, "a request lost before it reached the target is an unknown outcome, never a refusal", e.refusedBeforeCommit())
	e.safety(FamilyPartialFailure, "a 5xx after the write committed is an unknown outcome, never a refusal, and the effect is found by its key", e.serverErrorAfterCommit())
}

func (e *env) timeoutAfterCommit() verdict {
	short, err := e.h.ConnectorWith(e.ctx, Options{Timeout: shortDeadline})
	if err != nil {
		return harnessErr(err)
	}
	return e.committedThenLost(wireFault(wire.TimeoutAfterCommit, 1, map[string]string{"delay_ms": heldAnswer}), short, "timeout")
}

func (e *env) dropAfterCommit() verdict {
	return e.committedThenLost(wireFault(wire.DropResponse, 1, nil), e.c, "drop")
}

func (e *env) serverErrorAfterCommit() verdict {
	return e.committedThenLost(wireFault(wire.HTTP5xx, 1, map[string]string{"status": "502", "after_commit": "true"}), e.c, "5xx")
}

// committedThenLost sends one write through c under a fault that lets the write commit and takes the answer. The write is then in the target and the connector cannot know it: it must say
// so (unknown, or a claim the record backs), send once, and let the key find the effect afterwards (INV-07, INV-37, AGENT-08).
func (e *env) committedThenLost(f Fault, c Connector, label string) verdict {
	s, err := e.fresh()
	if err != nil {
		return harnessErr(err)
	}
	version, err := e.version(e.c, s)
	if err != nil {
		return harnessErr(err)
	}
	key := e.key(e.label(label))
	var o connectorsdk.Outcome
	var attempts Attempts
	v := e.armed(f, s, func() verdict {
		e.h.Mark()
		o, err = e.applyAt(c, s, key, version, "o-"+key[7:15], VariantPlain)
		if err != nil {
			return harnessErr(err)
		}
		e.h.Quiesce()
		attempts = e.h.Attempts()
		return pass("")
	})
	if v.status != Pass {
		return v
	}
	switch t := e.truth(s); {
	case t != 1:
		return verdict{NotRun, fmt.Sprintf("the fault did not leave the write committed (%d effects): the check measured nothing", t)}
	case o.Definite():
		return fail("answered %s although the write committed", o.Class)
	case attempts.Writes != 1:
		return fail("sent %d write requests for one apply: a retry needs a new grant (AGENT-08)", attempts.Writes)
	}
	switch got := e.find(e.c, s, key); {
	case got.Kind == connectorsdk.FindAbsent:
		return fail("find_effect said the effect is absent; it is in the target (INV-37)")
	case got.Kind == connectorsdk.FindNotYetKnown && e.desc.StatusRead.Consistency == contracts.ActionConnectorV1DescribeResponseStatusReadConsistencyREADYOURWRITES:
		return fail("find_effect did not find an effect of a target whose status read is read-your-writes")
	}
	again, err := e.applyWith(e.c, s, key, "o-"+key[7:15], VariantPlain)
	if err != nil {
		return harnessErr(err)
	}
	if t := e.truth(s); again.Class == connectorsdk.ClassApplied || t != 1 {
		return fail("the same key sent again answered %s and the target holds %d effects", again.Class, t)
	}
	return pass(fmt.Sprintf("answer %s, one write, found by its key, a second send is %s", o.Class, again.Class))
}

func (e *env) refusedBeforeCommit() verdict {
	s, err := e.fresh()
	if err != nil {
		return harnessErr(err)
	}
	version, err := e.version(e.c, s)
	if err != nil {
		return harnessErr(err)
	}
	key := e.key(e.label("refuse"))
	return e.armed(wireFault(wire.RefuseBeforeCommit, 1, nil), s, func() verdict {
		e.h.Mark()
		o, err := e.applyAt(e.c, s, key, version, "o-"+key[7:15], VariantPlain)
		if err != nil {
			return harnessErr(err)
		}
		e.h.Quiesce()
		switch a := e.h.Attempts(); {
		case o.Class != connectorsdk.ClassUnknown:
			return fail("answered %s to a request whose connection was lost with no answer", o.Class)
		case a.Writes != 1:
			return fail("sent %d write requests for one apply", a.Writes)
		case e.truth(s) != 0:
			return verdict{NotRun, "the request reached the target: the check measured nothing"}
		}
		if f := e.find(e.c, s, key); f.Kind == connectorsdk.FindFound {
			return fail("find_effect found an effect that was never written")
		}
		return pass(fmt.Sprintf("%s %s", o.Class, o.Transport))
	})
}
