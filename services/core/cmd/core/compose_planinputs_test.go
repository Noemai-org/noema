package main

// STM-01, the pins reader of the plan source (A868, A917, A916; REQ-STM-001, REQ-EXE-001, REQ-DATA-001; INV-03, INV-12, INV-17): what the decision pins and the admitted intent it names, read as the
// tenant's own Execution login in one statement, and the inputs stored with the decision (migration 0058). Fakes are SYNTHETIC; every name starts with pin.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// pinRow is one row of the reader's statement, in its column order: outcome, policy version, pack version, correlation id, intent id, intent hash, intent version, intent node, epoch,
// subject reference, capabilities, policy params, facts, SLA phase (A1008, A1009). A nil member is SQL NULL.
type pinRow struct {
	outcome                                  string
	policyVersion, packVersion, corr, intent *string
	hash, node                               *string
	subjectRef, slaPhase                     *string
	version, epoch                           *int32
	caps, params, facts                      []byte
	err                                      error
}

func (r pinRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) != 14 {
		return errors.New("the reader scans fourteen columns")
	}
	*(dest[0].(*string)) = r.outcome
	*(dest[1].(**string)) = r.policyVersion
	*(dest[2].(**string)) = r.packVersion
	*(dest[3].(**string)) = r.corr
	*(dest[4].(**string)) = r.intent
	*(dest[5].(**string)) = r.hash
	*(dest[6].(**int32)) = r.version
	*(dest[7].(**string)) = r.node
	*(dest[8].(**int32)) = r.epoch
	*(dest[9].(**string)) = r.subjectRef
	*(dest[10].(*[]byte)) = r.caps
	*(dest[11].(*[]byte)) = r.params
	*(dest[12].(*[]byte)) = r.facts
	*(dest[13].(**string)) = r.slaPhase
	return nil
}

type pinPool struct {
	row  pinRow
	sql  string
	args []any
}

func (p *pinPool) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	p.sql, p.args = sql, args
	return p.row
}

func pinStr(s string) *string { return &s }
func pinInt(n int32) *int32   { return &n }

func pinCtx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return c
}

func pinGoodRow() pinRow {
	return pinRow{outcome: "ALLOW", policyVersion: pinStr("fin.pol@3.2"), packVersion: pinStr("fintech@1.0.0"), corr: pinStr("corr_synthetic1"), intent: pinStr("int_synthetic1"),
		hash: pinStr("sha256:" + strings.Repeat("a", 64)), version: pinInt(2), node: pinStr("fin.dispute"), epoch: pinInt(1),
		subjectRef: pinStr("fin.transaction:tx_998822"), slaPhase: pinStr("RUNNING"),
		caps: []byte(`["fin.reverse_debit","fin.refund_charge"]`), params: []byte(`{"fin.reverse_debit":{"limit":"5000"}}`), facts: []byte(`{"verified":"yes"}`)}
}

// The pins are read for the tenant's own decision, through the tenant's own pool and nobody else's, and each column lands in its member. The policy id is the policy version's id, never its version.
func TestThePinsAreReadForTheTenantsOwnDecisionAsItsOwnLogin(t *testing.T) {
	a, b := &pinPool{row: pinRow{err: errors.New("tenant aa's pool must not be asked")}}, &pinPool{row: pinGoodRow()}
	got, err := storePlanInputs{pools: map[string]rowQuerier{"ten_aa": a, "ten_bb": b}}.Inputs(pinCtx(t), "ten_bb", "dec_synthetic1")
	if err != nil {
		t.Fatal(err)
	}
	if a.sql != "" || len(b.args) != 2 || b.args[0] != "ten_bb" || b.args[1] != "dec_synthetic1" {
		t.Errorf("tenant aa's pool was asked %q, tenant bb's with %v; want only bb's, for the tenant and the decision", a.sql, b.args)
	}
	for _, want := range []string{"decision_record", "admitted_intent", "decision_plan_inputs", "intent_hash", "subject_ref", "sla_phase", "tenant_id = $1", "decision_id = $2"} {
		if !strings.Contains(b.sql, want) {
			t.Errorf("the statement does not mention %q: %s", want, b.sql)
		}
	}
	if got.Outcome != "ALLOW" || got.PolicyVersion != "fin.pol@3.2" || got.PolicyID != "fin.pol" || got.PackVersion != "fintech@1.0.0" || got.CorrelationID != "corr_synthetic1" ||
		got.IntentID != "int_synthetic1" || got.IntentVersion != 2 || got.IntentHash != "sha256:"+strings.Repeat("a", 64) || got.IntentNode != "fin.dispute" ||
		got.LogicalResolutionEpoch == nil || *got.LogicalResolutionEpoch != 1 {
		t.Errorf("pins %+v", got)
	}
	if got.SubjectRef != "fin.transaction:tx_998822" || got.SLAPhase != "RUNNING" {
		t.Errorf("subject reference %q and SLA phase %q; want the intent's resolved subject and the decision's stored phase", got.SubjectRef, got.SLAPhase)
	}
	if len(got.Capabilities) != 2 || got.Capabilities[0] != "fin.reverse_debit" || got.PolicyParams["fin.reverse_debit"]["limit"] != "5000" || got.Facts["verified"] != "yes" {
		t.Errorf("stored inputs %+v", got)
	}
}

// What is not stored is not invented: a decision with no stored inputs gives none (the plan source refuses it), an intent that cannot be found gives no intent, and an epoch that is NULL gives none.
// A policy version with no id (no @) gives no policy id.
func TestWhatIsNotStoredIsLeftEmptyAndNeverInvented(t *testing.T) {
	r := pinGoodRow()
	r.caps, r.params, r.facts, r.intent, r.hash, r.version, r.node, r.epoch = nil, nil, nil, nil, nil, nil, nil, nil
	r.subjectRef, r.slaPhase = nil, nil
	r.policyVersion = pinStr("nopolicyid")
	got, err := storePlanInputs{pools: map[string]rowQuerier{"ten_aa": &pinPool{row: r}}}.Inputs(pinCtx(t), "ten_aa", "dec_synthetic1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Capabilities != nil || got.PolicyParams != nil || got.Facts != nil || got.IntentID != "" || got.IntentHash != "" || got.IntentVersion != 0 || got.IntentNode != "" ||
		got.LogicalResolutionEpoch != nil || got.PolicyID != "" || got.SubjectRef != "" || got.SLAPhase != "" {
		t.Errorf("pins %+v; want nothing the database did not hold", got)
	}
}

// A decision that is not found, a read that fails, a context with no deadline, a tenant with no pool and a stored document that is not the shape of 0058 are errors, never a planInputs.
func TestAPinsReadThatCannotBeTrustedIsAnErrorAndNeverInputs(t *testing.T) {
	bad := func(f func(r *pinRow)) pinRow { r := pinGoodRow(); f(&r); return r }
	for name, c := range map[string]struct {
		pool   rowQuerier
		tenant string
		id     string
		noDL   bool
	}{
		"a decision with no row":         {pool: &pinPool{row: pinRow{err: pgx.ErrNoRows}}, tenant: "ten_aa", id: "dec_1"},
		"a failing read":                 {pool: &pinPool{row: pinRow{err: errors.New("boom")}}, tenant: "ten_aa", id: "dec_1"},
		"no tenant":                      {pool: &pinPool{row: pinGoodRow()}, tenant: "", id: "dec_1"},
		"no decision":                    {pool: &pinPool{row: pinGoodRow()}, tenant: "ten_aa", id: ""},
		"a tenant with no pool":          {pool: nil, tenant: "ten_aa", id: "dec_1"},
		"another tenant's pool only":     {pool: &pinPool{row: pinGoodRow()}, tenant: "ten_zz", id: "dec_1"},
		"a context with no deadline":     {pool: &pinPool{row: pinGoodRow()}, tenant: "ten_aa", id: "dec_1", noDL: true},
		"capabilities that are not JSON": {pool: &pinPool{row: bad(func(r *pinRow) { r.caps = []byte(`{`) })}, tenant: "ten_aa", id: "dec_1"},
		"capabilities that are numbers":  {pool: &pinPool{row: bad(func(r *pinRow) { r.caps = []byte(`[1,2]`) })}, tenant: "ten_aa", id: "dec_1"},
		"params that are not nested":     {pool: &pinPool{row: bad(func(r *pinRow) { r.params = []byte(`{"fin.reverse_debit":"x"}`) })}, tenant: "ten_aa", id: "dec_1"},
		"facts that are not strings":     {pool: &pinPool{row: bad(func(r *pinRow) { r.facts = []byte(`{"verified":true}`) })}, tenant: "ten_aa", id: "dec_1"},
		"a param that is a number":       {pool: &pinPool{row: bad(func(r *pinRow) { r.params = []byte(`{"fin.reverse_debit":{"limit":5}}`) })}, tenant: "ten_aa", id: "dec_1"},
	} {
		t.Run(name, func(t *testing.T) {
			pools := map[string]rowQuerier{"ten_aa": c.pool}
			if c.pool == nil {
				pools = map[string]rowQuerier{}
			}
			ctx := context.Background()
			if !c.noDL {
				ctx = pinCtx(t)
			}
			got, err := storePlanInputs{pools: pools}.Inputs(ctx, c.tenant, c.id)
			if err == nil || got.Outcome != "" || got.Capabilities != nil {
				t.Errorf("Inputs = %+v, %v; want an error and no inputs", got, err)
			}
		})
	}
}

func TestNoExecutionPoolIsNoPinsReader(t *testing.T) {
	if r := planInputsOver(map[string]*pgxpool.Pool{}); r != nil {
		t.Errorf("an empty set of pools gave %T; want no reader", r)
	}
}
