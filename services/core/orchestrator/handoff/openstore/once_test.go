package openstore_test

// EXE-18 (REQ-TRU-010; INV-12, INV-30; A2037): the ESCALATE decisions of one matter for one reason are one handoff: whichever of their references is opened, one handoff is. All data is SYNTHETIC.

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

func TestAnyReferenceOfAMatterOpensItsOneHandoff(t *testing.T) {
	type d struct {
		reason string
		more   map[string]any
	}
	set := map[string]any{"mode": "GOVERNED", "handoff_setting": map[string]any{"capability_id": "", "config_version": 1}}
	shadow := map[string]any{"mode": "SHADOW", "handoff_setting": set["handoff_setting"]} // bound like a live one: the mode alone puts it behind
	for name, c := range map[string]struct {
		decisions []d
		open      int // which decision's reference is opened
		opens     int // and which one it is the handoff of
	}{
		"the later one":                                     {[]d{{"zz.reason.a", set}, {"zz.reason.a", set}}, 1, 0},
		"the first one":                                     {[]d{{"zz.reason.a", set}, {"zz.reason.a", set}}, 0, 0},
		"another reason":                                    {[]d{{"zz.reason.a", set}, {"zz.reason.b", set}}, 1, 1},
		"no reason is no match":                             {[]d{{"", set}, {"", set}}, 1, 1},
		"a first one in SHADOW":                             {[]d{{"zz.reason.a", shadow}, {"zz.reason.a", set}}, 1, 1},
		"by the reference made in SHADOW":                   {[]d{{"zz.reason.a", shadow}, {"zz.reason.a", set}}, 0, 1},
		"a later one in SHADOW":                             {[]d{{"zz.reason.a", set}, {"zz.reason.a", shadow}}, 1, 0},
		"a first one with no setting, which proves nothing": {[]d{{"zz.reason.a", map[string]any{"mode": "GOVERNED"}}, {"zz.reason.a", set}}, 0, 1},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			var refs []string
			for i, x := range c.decisions {
				p := map[string]any{"decision_id": fmt.Sprintf("dec_once%d", i), "decision_outcome": "ESCALATE"}
				if x.reason != "" {
					p["reason_codes"] = []string{x.reason, "zz.reason.last"}
				}
				for k, v := range x.more {
					p[k] = v
				}
				refs = append(refs, w.decision(tenantA, fmt.Sprintf("once%d", i), p))
			}
			o, first, err := w.open(tenantA, tenantA, opOne, refs[c.open])
			if err != nil || !first || o.HandoffRef != refs[c.opens] {
				t.Fatalf("%+v, first %v, %v; want %s opened", o, first, err, refs[c.opens])
			}
			w.want(1, 1, "one opening")
		})
	}
}

// The database on its own: an event about a reference that another decision stands for opens nothing.
func TestTheDatabaseOpensOnlyTheOneHandoffOfAMatter(t *testing.T) {
	w := newWorld(t)
	said := func(suffix string) string {
		return w.decision(tenantA, suffix, map[string]any{"decision_id": "dec_" + suffix, "decision_outcome": "ESCALATE", "mode": "GOVERNED", "reason_codes": []string{"zz.reason.a"}})
	}
	first, later := said("one1"), said("one2")
	for _, c := range []struct {
		ref     string
		refused bool
	}{{later, true}, {first, false}} {
		err := inTx(ctx(t), w.adm[tenantA], func(tx pgx.Tx) error {
			ev, err := w.app.Append(ctx(t), tx, chain.Event{TenantID: tenantA, CorrelationID: corr, WrittenBy: "admin", Actor: opOne, EventType: "HANDOFF_OPENED", ObjectRef: c.ref, Payload: map[string]any{"handoff_ref": c.ref}})
			if err != nil {
				t.Fatal(err)
			}
			_, err = tx.Exec(ctx(t), `SELECT handoff_open_apply_t($1)`, ev.EventID)
			return err
		})
		var pg *pgconn.PgError
		if c.refused != (err != nil) || c.refused && (!errors.As(err, &pg) || pg.Code != "23000") {
			t.Errorf("%s: %v; want refused %v", c.ref, err, c.refused)
		}
	}
	w.want(1, 1, "the one handoff")
}
