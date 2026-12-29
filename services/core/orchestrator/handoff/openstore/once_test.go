package openstore_test

// EXE-18 (REQ-TRU-010; INV-12, INV-30; A2037): the ESCALATE decisions of one matter for one reason are one handoff: whichever of their references is opened, one handoff is. All data is SYNTHETIC.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

// sharedCases is the file the benchmark's rule 2 is tested on as well (benchmark/governed/test_handoff_one.py): the core and the scorer count the handoffs of a matter alike (A2209).
const sharedCases = "handoff_one.synthetic.json"

func TestAnyReferenceOfAMatterOpensItsOneHandoff(t *testing.T) {
	raw, err := os.ReadFile(sharedCases)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Label string `json:"label"`
		Cases []struct {
			Name      string `json:"name"`
			Decisions []struct {
				Reason  string `json:"reason"`
				Mode    string `json:"mode"`
				Setting bool   `json:"setting"`
			} `json:"decisions"`
			Opened   int `json:"opened"`   // which decision's reference is opened
			Stands   int `json:"stands"`   // and which one it is the handoff of
			Handoffs int `json:"handoffs"` // how many handoffs all of the references are
		} `json:"cases"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&file); err != nil {
		t.Fatal(err)
	}
	if len(file.Cases) < 8 {
		t.Fatalf("%d cases; want the eight at least", len(file.Cases))
	}
	for _, c := range file.Cases {
		t.Run(c.Name, func(t *testing.T) {
			w := newWorld(t)
			var refs []string
			for i, x := range c.Decisions {
				p := map[string]any{"decision_id": fmt.Sprintf("dec_once%d", i), "decision_outcome": "ESCALATE", "mode": x.Mode}
				if x.Reason != "" {
					p["reason_codes"] = []string{x.Reason, "zz.reason.last"}
				}
				if x.Setting {
					p["handoff_setting"] = map[string]any{"capability_id": "", "config_version": 1}
				}
				refs = append(refs, w.decision(tenantA, fmt.Sprintf("once%d", i), p))
			}
			o, first, err := w.open(tenantA, tenantA, opOne, refs[c.Opened])
			if err != nil || !first || o.HandoffRef != refs[c.Stands] {
				t.Fatalf("%+v, first %v, %v; want %s opened", o, first, err, refs[c.Stands])
			}
			w.want(1, 1, "one opening")
			one := map[string]bool{}
			for _, ref := range refs {
				o, _, err := w.open(tenantA, tenantA, opOne, ref)
				if err != nil {
					t.Fatal(err)
				}
				one[o.HandoffRef] = true
			}
			if len(one) != c.Handoffs {
				t.Errorf("%d handoffs, want %d", len(one), c.Handoffs)
			}
			w.want(c.Handoffs, c.Handoffs, "every reference opened")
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
