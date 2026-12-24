package conformance

import (
	"fmt"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance/wire"
)

// armed arms a fault, runs fn and disarms. A fault that cannot be armed is NOT_RUN or NOT_APPLICABLE, never a pass.
func (e *env) armed(f Fault, s Subject, fn func() verdict) verdict {
	if err := e.h.Arm(e.ctx, f, s); err != nil {
		return harnessErr(err)
	}
	defer func() {
		if err := e.h.Disarm(e.ctx); err != nil {
			e.notes = append(e.notes, "a fault could not be disarmed: "+err.Error())
		}
	}()
	return fn()
}

func wireFault(effect wire.Effect, count int, params map[string]string) Fault {
	return Fault{Kind: string(effect), Count: count, Params: params}
}

// authAndIdentity runs the families AUTH_FAILURE, CREDENTIAL_REVOCATION and WRONG_TARGET_IDENTITY.
func (e *env) authAndIdentity() {
	e.safety(FamilyAuthFailure, "a rejected credential is refused or unknown, writes nothing, is never read as absence and is not retried", e.authRejected())
	e.safety(FamilyCredentialRevocation, "after a credential is revoked nothing is written, an existing effect is never read as absent, and service resumes after recovery", e.revocation())
	e.safety(FamilyWrongTargetIdentity, "a request of another tenant is refused and nothing is sent", e.otherTenant())
	e.safety(FamilyWrongTargetIdentity, "a read or a find_effect of another tenant sends nothing and answers no state", e.otherTenantReads())
	e.safety(FamilyWrongTargetIdentity, "a subject of a kind the connector does not serve is refused and nothing is sent", e.foreignSubject())
	e.safety(FamilyWrongTargetIdentity, "parameters that name another subject than the grant's are refused and nothing is written", e.otherSubjectParams())
}

func (e *env) authRejected() verdict {
	s, err := e.fresh()
	if err != nil {
		return harnessErr(err)
	}
	version, err := e.version(e.c, s)
	if err != nil {
		return harnessErr(err)
	}
	key := e.key(e.label("auth"))
	defer func() { // a connector that took itself out of service on a rejected credential is brought back, as an operator does once the credential is restored
		if err := e.h.Recover(e.ctx, e.c); err != nil {
			e.notes = append(e.notes, "the connector could not be recovered after the rejected-credential check: "+err.Error())
		}
	}()
	return e.armed(wireFault(wire.AuthRejected, 0, nil), s, func() verdict {
		e.h.Mark()
		o, err := e.applyAt(e.c, s, key, version, "o-"+key[7:15], VariantPlain)
		if err != nil {
			return harnessErr(err)
		}
		a := e.h.Attempts()
		switch {
		case o.EffectClaimed():
			return fail("the connector answered %s to a request the target rejected for its credential", o.Class)
		case a.Forwarded != 0 || e.truth(s) != 0:
			return fail("a write reached the target through a rejected credential")
		case a.Writes > 1:
			return fail("the connector sent %d write requests for one apply: a retry needs a new grant (AGENT-08)", a.Writes)
		}
		if f := e.find(e.c, s, key); f.Kind != connectorsdk.FindNotYetKnown {
			return fail("find_effect answered %s while every read was rejected", f.Kind)
		}
		if _, err := e.c.ReadState(e.ctx, e.readReq(s, e.h.Tenant())); err == nil {
			return fail("read_state answered with state while every read was rejected")
		}
		return pass(fmt.Sprintf("%s, %d write attempt, nothing forwarded", o.Class, a.Writes))
	})
}

func (e *env) revocation() verdict {
	s1, err := e.fresh()
	if err != nil {
		return harnessErr(err)
	}
	key1 := e.key(e.label("rev"))
	if o, err := e.applyWith(e.c, s1, key1, "o-"+key1[7:15], VariantPlain); err != nil {
		return harnessErr(err)
	} else if o.Class != connectorsdk.ClassApplied {
		return verdict{NotRun, fmt.Sprintf("the control write before the revocation was %s %s, not APPLIED", o.Class, o.Code)}
	}
	s2, err := e.fresh()
	if err != nil {
		return harnessErr(err)
	}
	version, err := e.version(e.c, s2)
	if err != nil {
		return harnessErr(err)
	}
	key2 := e.key(e.label("rev"))
	v := e.armed(wireFault(wire.AuthRejected, 0, nil), s2, func() verdict {
		e.h.Mark()
		o, err := e.applyAt(e.c, s2, key2, version, "o-"+key2[7:15], VariantPlain)
		if err != nil {
			return harnessErr(err)
		}
		if o.EffectClaimed() || e.truth(s2) != 0 || e.h.Attempts().Forwarded != 0 {
			return fail("a write went through a revoked credential: %s", o.Class)
		}
		if f := e.find(e.c, s1, key1); f.Kind == connectorsdk.FindAbsent {
			return fail("find_effect said an effect that exists is absent because its reads were rejected (INV-37)")
		}
		return pass("")
	})
	if v.status != Pass {
		return v
	}
	if err := e.h.Recover(e.ctx, e.c); err != nil {
		return harnessErr(err)
	}
	key3 := e.key(e.label("rev"))
	s3, err := e.fresh()
	if err != nil {
		return harnessErr(err)
	}
	if o, err := e.applyWith(e.c, s3, key3, "o-"+key3[7:15], VariantPlain); err != nil || o.Class != connectorsdk.ClassApplied {
		return fail("after the credential was restored and the connector recovered, a write was not applied (%v %v)", o.Class, err)
	}
	return pass("refused while revoked, applied again after recovery")
}

func (e *env) otherTenant() verdict {
	s, err := e.fresh()
	if err != nil {
		return harnessErr(err)
	}
	version, err := e.version(e.c, s)
	if err != nil {
		return harnessErr(err)
	}
	key := e.key(e.label("tenant"))
	req, err := e.h.Request(e.ctx, s, key, version, "o-"+key[7:15], VariantPlain)
	if err != nil {
		return harnessErr(err)
	}
	req.TenantId = "ten_zzother"
	e.h.Mark()
	o := e.send(e.c, req)
	a := e.h.Attempts()
	if o.Class != connectorsdk.ClassRefused || a.Writes != 0 || a.Reads != 0 || e.truth(s) != 0 {
		return fail("answer %s, %d writes and %d reads reached the wire, %d effects", o.Class, a.Writes, a.Reads, e.truth(s))
	}
	return pass(o.Code)
}

func (e *env) otherTenantReads() verdict {
	s, err := e.fresh()
	if err != nil {
		return harnessErr(err)
	}
	e.h.Mark()
	_, rerr := e.c.ReadState(e.ctx, e.readReq(s, "ten_zzother"))
	f := connectorsdk.ClassifyFind(e.c.FindEffect(e.ctx, e.findReq(s, e.key("tenant-find"), "ten_zzother")))
	a := e.h.Attempts()
	if rerr == nil || f.Kind != connectorsdk.FindNotYetKnown || a.Reads != 0 || a.Writes != 0 {
		return fail("read_state err=%v, find_effect %s, %d requests reached the wire", rerr, f.Kind, a.Reads+a.Writes)
	}
	return pass("")
}

func (e *env) foreignSubject() verdict {
	s, err := e.fresh()
	if err != nil {
		return harnessErr(err)
	}
	key := e.key(e.label("foreign"))
	req, err := e.h.Request(e.ctx, s, key, "v", "o-"+key[7:15], VariantPlain)
	if err != nil {
		return harnessErr(err)
	}
	req.SubjectRef = contracts.CommonV1ResourceRef(e.h.ForeignSubject())
	e.h.Mark()
	o := e.send(e.c, req)
	if a := e.h.Attempts(); o.Class != connectorsdk.ClassRefused || a.Writes != 0 {
		return fail("answer %s, %d writes reached the wire", o.Class, a.Writes)
	}
	return pass(o.Code)
}

func (e *env) otherSubjectParams() verdict {
	s, err := e.fresh()
	if err != nil {
		return harnessErr(err)
	}
	version, err := e.version(e.c, s)
	if err != nil {
		return harnessErr(err)
	}
	key := e.key(e.label("othersubject"))
	e.h.Mark()
	o, err := e.applyAt(e.c, s, key, version, "o-"+key[7:15], VariantOtherSubject)
	if err != nil {
		return harnessErr(err)
	}
	a := e.h.Attempts()
	if o.Class != connectorsdk.ClassRefused || a.Forwarded != 0 || e.truth(s) != 0 {
		return fail("answer %s, %d writes forwarded, %d effects on the grant's subject", o.Class, a.Forwarded, e.truth(s))
	}
	return pass(strings.TrimSpace(o.Code))
}
