package controlplane_test

// A2268 (REQ-EXE-008, REQ-OPS-002, REQ-AUD-001; INV-03, INV-11, INV-12, INV-17): the control plane itself asks for the person, so a caller inside the process cannot clear a stop without one, whatever its role. All data is
// SYNTHETIC.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controlplane"
)

// clears are the two acts that start Noema again.
func (w *world) clears() map[string]func(context.Context, controlplane.Caller) error {
	return map[string]func(context.Context, controlplane.Caller) error{
		"the tenant's switch": func(c context.Context, by controlplane.Caller) error { return w.sw.Clear(c, tenantA, corr, by) },
		"a scope": func(c context.Context, by controlplane.Caller) error {
			return w.sw.Disengage(c, tenantA, corr, principalScope, by)
		},
	}
}

func (w *world) spentTokens() int {
	w.t.Helper()
	var n int
	if err := w.admin.QueryRow(ctx(w.t), `SELECT count(*) FROM operator_token_spent`).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

func TestOnlyAPersonWhoMayAndSignedInFreshlyClearsAStop(t *testing.T) {
	by := func(change func(*controlplane.Caller)) controlplane.Caller {
		c := signedIn()
		change(&c)
		return c
	}
	for name, c := range map[string]struct {
		by     controlplane.Caller
		want   error
		reason string
	}{
		"a certificate alone":       {by(func(c *controlplane.Caller) { c.Person = nil }), controlplane.ErrPersonRequired, "PERSON_REQUIRED"},
		"a person with no right":    {by(func(c *controlplane.Caller) { c.Person.MayClear = false }), controlplane.ErrNotPermitted, "NOT_PERMITTED"},
		"a sign-in that is not new": {by(func(c *controlplane.Caller) { c.Person.FreshSignIn = false }), controlplane.ErrStepUpRequired, "STEP_UP_REQUIRED"},
		"the zero person":           {by(func(c *controlplane.Caller) { c.Person = &controlplane.Person{TokenID: "tok_zero"} }), controlplane.ErrNotPermitted, "NOT_PERMITTED"},
	} {
		w := newWorld(t)
		w.engageBoth()
		w.setAs(tenantA, true)
		before := len(w.events(tenantA))
		for act, clear := range w.clears() {
			if err := clear(ctx(t), c.by); !errors.Is(err, c.want) || !errors.Is(err, controlplane.ErrForbidden) {
				t.Errorf("%s, %s: %v; want %v", name, act, err, c.want)
			}
		}
		if !w.on(tenantA) || !w.engaged(tenantA, principalScope) || w.spentTokens() != 0 {
			t.Fatalf("%s: tenant on %v, scope engaged %v, %d tokens spent; want nothing changed", name, w.on(tenantA), w.engaged(tenantA, principalScope), w.spentTokens())
		}
		ev := w.events(tenantA)[before:]
		if got := kinds(ev); !equal(got, []string{"SECURITY_EVENT:KILL_SWITCH_CLEAR_REFUSED", "SECURITY_EVENT:KILL_SWITCH_CLEAR_REFUSED"}) {
			t.Fatalf("%s: events %v; want each refusal on the Record and nothing else", name, got)
		}
		for _, e := range ev {
			if e.Payload["reason"] != c.reason || e.Payload["requested"] != "clear" {
				t.Errorf("%s: payload %v; want the reason %s", name, e.Payload, c.reason)
			}
		}
	}
}

func TestAPersonsTokenClearsOneStopOnce(t *testing.T) { // INV-17
	w := newWorld(t)
	w.engageBoth()
	w.setAs(tenantA, true)
	c := signedIn()
	if err := w.sw.Clear(ctx(t), tenantA, corr, c); err != nil || w.on(tenantA) {
		t.Fatalf("clear: %v, on %v", err, w.on(tenantA))
	}
	w.setAs(tenantA, true)
	n := len(w.events(tenantA))
	for act, clear := range w.clears() {
		if err := clear(ctx(t), c); !errors.Is(err, controlplane.ErrTokenReplayed) {
			t.Errorf("%s with a used token: %v; want ErrTokenReplayed", act, err)
		}
	}
	if !w.on(tenantA) || !w.engaged(tenantA, principalScope) || len(w.events(tenantA)) != n || w.spentTokens() != 1 {
		t.Fatalf("on %v, engaged %v, %d new events, %d tokens; want nothing changed by the replays", w.on(tenantA), w.engaged(tenantA, principalScope), len(w.events(tenantA))-n, w.spentTokens())
	}
}

func TestACertificateStillStops(t *testing.T) { // A2165: stopping needs no person
	w := newWorld(t)
	if err := errors.Join(w.sw.Set(ctx(t), tenantA, corr, admin), w.sw.Engage(ctx(t), tenantA, corr, principalScope, admin)); err != nil || !w.on(tenantA) || !w.engaged(tenantA, principalScope) {
		t.Fatalf("%v; tenant on %v, scope engaged %v", err, w.on(tenantA), w.engaged(tenantA, principalScope))
	}
}

// spentRows are the once-only tokens the tenant has spent, with who spent each, read as the administrator.
func (w *world) spentRows(tenant string) map[string]string {
	w.t.Helper()
	rows, err := w.admin.Query(ctx(w.t), `SELECT token_id, spent_by FROM operator_token_spent WHERE tenant_id = $1`, tenant)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, by string
		if err := rows.Scan(&id, &by); err != nil {
			w.t.Fatal(err)
		}
		out[id] = by
	}
	if err := rows.Err(); err != nil {
		w.t.Fatal(err)
	}
	return out
}

// objectRefs are the tenant's Record events' object references, in chain order, as stored.
func (w *world) objectRefs(tenant string) []string {
	w.t.Helper()
	rows, err := w.admin.Query(ctx(w.t), `SELECT object_ref FROM record_event WHERE tenant_id = $1 ORDER BY seq`, tenant)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var r string
		if err := rows.Scan(&r); err != nil {
			w.t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

// A clear on the Record names the person (the principal of the token, never the certificate's own admin identity), the scope, and by its role that the person check passed (REQ-AUD-001, INV-12).
func TestAClearOnTheRecordNamesThePersonTheScopeAndThatTheCheckPassed(t *testing.T) {
	w := newWorld(t)
	w.engageBoth()
	w.setAs(tenantA, true)
	c := signedIn()
	before := len(w.events(tenantA))
	if err := w.sw.Clear(ctx(t), tenantA, corr, c); err != nil {
		t.Fatal(err)
	}
	mid := len(w.events(tenantA))
	if err := w.sw.Disengage(ctx(t), tenantA, corr, principalScope, signedIn()); err != nil {
		t.Fatal(err)
	}
	all := w.events(tenantA)
	refs := w.objectRefs(tenantA)
	for i, e := range all[before:] {
		if e.Actor != "operator:"+person || strings.HasPrefix(e.Actor, "admin:") || e.WrittenBy != "admin" {
			t.Errorf("event %d %s: actor %q, emitter %q; want the person operator:%s", i, e.EventType, e.Actor, e.WrittenBy, person)
		}
		if e.Payload["role"] != "OPERATOR" { // OPERATOR is written only for a Person, and a Person clears only after the check
			t.Errorf("event %d %s: role %v; want OPERATOR", i, e.EventType, e.Payload["role"])
		}
	}
	for i := before; i < mid; i++ { // the tenant's own clear is named by the tenant, and names no other scope
		if refs[i] != tenantA || all[i].Payload["scope_kind"] != nil || all[i].Payload["scope_key"] != nil {
			t.Errorf("tenant event %d: object %q, payload %v; want the tenant and no scope", i, refs[i], all[i].Payload)
		}
	}
	for i := mid; i < len(all); i++ {
		if all[i].Payload["scope_kind"] != "PRINCIPAL" || all[i].Payload["scope_key"] != "usr_p1" {
			t.Errorf("scope event %d: payload %v; want the scope", i, all[i].Payload)
		}
	}
	if got := w.spentRows(tenantA); len(got) != 2 || got[c.Person.TokenID] != "operator:"+person {
		t.Fatalf("spent %v; want two tokens, each spent by operator:%s", got, person)
	}
}

// A refusal names who asked and in what role, so the Record shows a person who was refused apart from a certificate that was (REQ-AUD-001).
func TestARefusedClearOnTheRecordNamesWhoAsked(t *testing.T) {
	stale := signedIn()
	stale.Person.FreshSignIn = false
	certOnly := signedIn()
	certOnly.Person = nil
	for name, c := range map[string]struct {
		by          controlplane.Caller
		actor, role string
	}{
		"a person with a stale sign-in": {stale, "operator:" + person, "OPERATOR"},
		"a certificate alone":           {certOnly, "admin:" + person, "ADMIN"},
	} {
		w := newWorld(t)
		w.engageBoth()
		w.setAs(tenantA, true)
		before := len(w.events(tenantA))
		for _, clear := range w.clears() {
			_ = clear(ctx(t), c.by)
		}
		for _, e := range w.events(tenantA)[before:] {
			if e.Actor != c.actor || e.Payload["role"] != c.role || e.WrittenBy != "admin" {
				t.Errorf("%s: actor %q, role %v; want %s and %s", name, e.Actor, e.Payload["role"], c.actor, c.role)
			}
		}
	}
}

// A caller whose person cannot be trusted at all (a malformed name or token, or a person on the verification role) writes nothing, changes nothing and spends nothing (INV-12, AGENT-10).
func TestAMalformedPersonClearsNothingAndWritesNothing(t *testing.T) {
	by := func(change func(*controlplane.Caller)) controlplane.Caller {
		c := signedIn()
		change(&c)
		return c
	}
	for name, c := range map[string]controlplane.Caller{
		"a name with a slash":         by(func(c *controlplane.Caller) { c.PrincipalID = "usr/../x" }),
		"an empty token":              by(func(c *controlplane.Caller) { c.Person.TokenID = "" }),
		"a token with a space":        by(func(c *controlplane.Caller) { c.Person.TokenID = "tok bad" }),
		"a person on the verify role": by(func(c *controlplane.Caller) { c.Role = controlplane.RoleVerify }),
	} {
		w := newWorld(t)
		w.engageBoth()
		w.setAs(tenantA, true)
		n := len(w.events(tenantA))
		for act, clear := range w.clears() {
			if err := clear(ctx(t), c); !errors.Is(err, controlplane.ErrCaller) {
				t.Errorf("%s, %s: %v; want ErrCaller", name, act, err)
			}
		}
		if !w.on(tenantA) || !w.engaged(tenantA, principalScope) || len(w.events(tenantA)) != n || w.spentTokens() != 0 {
			t.Errorf("%s: on %v, engaged %v, %d new events, %d spent; want nothing", name, w.on(tenantA), w.engaged(tenantA, principalScope), len(w.events(tenantA))-n, w.spentTokens())
		}
	}
}

// A refusal spends no token: the same token clears at once when the refusal's cause is gone. A Record that cannot take the clear spends none either (INV-17, EC-E16).
func TestARefusedOrUnrecordedClearLeavesTheTokenUnspent(t *testing.T) {
	w := newWorld(t)
	w.engageBoth()
	w.setAs(tenantA, true)
	c := signedIn()
	c.Person.FreshSignIn = false
	if err := w.sw.Clear(ctx(t), tenantA, corr, c); !errors.Is(err, controlplane.ErrStepUpRequired) {
		t.Fatalf("stale: %v", err)
	}
	c.Person.FreshSignIn = true
	w.fail.set(true)
	for act, clear := range w.clears() {
		if err := clear(ctx(t), c); err == nil {
			t.Errorf("%s with a Record that fails: no error", act)
		}
	}
	if !w.on(tenantA) || !w.engaged(tenantA, principalScope) || w.spentTokens() != 0 {
		t.Fatalf("on %v, engaged %v, %d spent; want nothing changed and no token spent", w.on(tenantA), w.engaged(tenantA, principalScope), w.spentTokens())
	}
	w.fail.set(false)
	if err := w.sw.Clear(ctx(t), tenantA, corr, c); err != nil || w.on(tenantA) || w.spentTokens() != 1 {
		t.Fatalf("clear with the same token: %v, on %v, %d spent; want it cleared and spent once", err, w.on(tenantA), w.spentTokens())
	}
}
