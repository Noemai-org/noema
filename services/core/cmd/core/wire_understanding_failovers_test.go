package main

// UND-08 (A790, A798; REQ-INT-002, PUS-04, REQ-AUD-001; INV-02, INV-12): the composed core records the provider failovers the model service reports for a turn. The Interpreter has recorded them
// since the FailoverRecorder was built, but only when the composition gives it one; these tests go through buildUnderstanding, at both places it makes an Interpreter: the one pack of a tenant with
// no pack set, and a pack of a tenant's set (BindPacks). Real PostgreSQL and mutual TLS; the model service is a stand-in. All data is SYNTHETIC.

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

const undFailovers = `[{"from_provider":"alpha","to_provider":"beta","reason":"TIMEOUT"},{"from_provider":"beta","to_provider":"gamma","reason":"REFUSED_REPLY"}]` // SYNTHETIC provider names

// undFailoverSites builds the world of each production place that makes an Interpreter.
func undFailoverSites(t *testing.T, f func(t *testing.T, u *undWorld)) {
	for _, bound := range []bool{false, true} {
		t.Run(map[bool]string{false: "the one pack", true: "a pack of the tenant's set"}[bound], func(t *testing.T) {
			u := newUndWorld(t, nil)
			if bound {
				must(t, u.parts.BindPacks(map[string]packset.Set{"ten_aa": soloSet(t, realSet(t), firstSet)}))
			}
			f(t, u)
		})
	}
}

// story is the tenant's Interpreter events in chain order, each failover with its reason and its two providers. It fails on an event that is not the turn's.
func (u *undWorld) story(t *testing.T, tenant string) []string {
	t.Helper()
	rows, err := u.admin.Query(deadline(t), `SELECT event_type, coalesce(body->>'reason', ''), coalesce(payload->>'from_provider', ''), coalesce(payload->>'to_provider', ''), correlation_id, actor, written_by
		FROM record_event WHERE tenant_id = $1 AND event_type IN ('PROVIDER_FAILOVER', 'INTENT_ADMITTED', 'INTENT_REJECTED_AT_GATE') ORDER BY seq`, tenant)
	must(t, err)
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var typ, reason, from, to, corr, actor, by string
		must(t, rows.Scan(&typ, &reason, &from, &to, &corr, &actor, &by))
		if corr != undCorr || !strings.HasSuffix(actor, ":usr_88213") || by != "core-workflows" {
			t.Errorf("%s: correlation %s, actor %s, written by %s; want the turn's, the session's principal and core-workflows", typ, corr, actor, by)
		}
		if typ == "PROVIDER_FAILOVER" {
			typ = fmt.Sprintf("%s %s>%s %s", typ, from, to, reason)
		}
		out = append(out, typ)
	}
	must(t, rows.Err())
	return out
}

func (u *undWorld) wantStory(t *testing.T, want ...string) {
	t.Helper()
	if got := u.story(t, "ten_aa"); !reflect.DeepEqual(got, want) {
		t.Errorf("the Record holds %v; want %v", got, want)
	}
	if got := u.story(t, "ten_bb"); len(got) != 0 {
		t.Errorf("another tenant's Record holds %v; want nothing", got)
	}
}

// A turn that was read after two failovers: both are on the Record, in order, before the intent they led to.
func TestTheComposedCoreRecordsTheFailoversOfAnAdmittedTurn(t *testing.T) {
	undFailoverSites(t, func(t *testing.T, u *undWorld) {
		u.model.respond = func(ci map[string]any, n int) (int, []byte) {
			b := compiled(ci, intentFor(ci, n, nil))
			return http.StatusOK, append(b[:len(b)-1], `,"failovers":`+undFailovers+`}`...)
		}
		if code := u.as(t, session.RoleEndUser, "ten_aa", "usr_88213"); code != http.StatusNoContent || u.probe.err != nil || u.probe.in.Kind != orchestrator.Admitted {
			t.Fatalf("%d, %+v, %v; want an admitted intent", code, u.probe.in, u.probe.err)
		}
		u.wantStory(t, "PROVIDER_FAILOVER alpha>beta TIMEOUT", "PROVIDER_FAILOVER beta>gamma REFUSED_REPLY", "INTENT_ADMITTED")
	})
}

// PUS-04: every provider failed. The failovers are on the Record before the refusal, the turn is a gate failure (a safe "try again"), and no intent is saved.
func TestTheComposedCoreRecordsTheFailoversOfAnOutageBeforeTheRefusal(t *testing.T) {
	undFailoverSites(t, func(t *testing.T, u *undWorld) {
		u.model.respond = func(map[string]any, int) (int, []byte) {
			return http.StatusBadGateway, []byte(`{"error":{"code":"PROVIDER_UNAVAILABLE","message":"m","retryable":true,"correlation_id":"` + undCorr + `"},"failovers":` + undFailovers + `}`)
		}
		if code := u.as(t, session.RoleEndUser, "ten_aa", "usr_88213"); code != http.StatusNoContent || u.probe.err != nil || u.probe.in.Kind != orchestrator.GateFailed {
			t.Fatalf("%d, %+v, %v; want a gate failure and no error", code, u.probe.in, u.probe.err)
		}
		u.wantStory(t, "PROVIDER_FAILOVER alpha>beta TIMEOUT", "PROVIDER_FAILOVER beta>gamma REFUSED_REPLY", "INTENT_REJECTED_AT_GATE")
		if n := u.intents(t, "ten_aa"); n != 0 {
			t.Errorf("%d intents saved in an outage; want none", n)
		}
	})
}

// A turn with no failover records none.
func TestTheComposedCoreRecordsNoFailoverWhenNoneHappened(t *testing.T) {
	undFailoverSites(t, func(t *testing.T, u *undWorld) {
		if code := u.as(t, session.RoleEndUser, "ten_aa", "usr_88213"); code != http.StatusNoContent || u.probe.err != nil {
			t.Fatalf("%d, %v", code, u.probe.err)
		}
		u.wantStory(t, "INTENT_ADMITTED")
	})
}
