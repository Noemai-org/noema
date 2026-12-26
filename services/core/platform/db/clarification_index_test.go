package db_test

// A779 (interim, relayed; migration 0044; REQ-AMB-005, REQ-TRU-003; INV-12): the answer to a clarification names it by id, so the lookup of a CLARIFY Decision Record by the id inside its
// document has its own named index (AGENTS section 7: an explicit index for every query path). It is an index and nothing else: the table's guard, grants and policies are untouched. SYNTHETIC.

import (
	"strings"
	"testing"
)

func TestTheClarificationLookupHasItsNamedPartialIndexTenantFirst(t *testing.T) {
	pool := migrated(t)
	var def string
	err := pool.QueryRow(ctx(t), `SELECT indexdef FROM pg_indexes WHERE schemaname = current_schema() AND tablename = 'decision_record' AND indexname = 'decision_record_clarification_idx'`).Scan(&def)
	if err != nil {
		t.Fatalf("decision_record_clarification_idx is not there: %v", err)
	}
	for _, want := range []string{"tenant_id", "clarification_id", "CLARIFY"} {
		if !strings.Contains(def, want) {
			t.Errorf("the index %q does not mention %s", def, want)
		}
	}
	cols := def[strings.Index(def, "USING btree"):] // the column list only: the index's own name carries the word clarification
	if strings.Index(cols, "tenant_id") < 0 || strings.Index(cols, "tenant_id") > strings.Index(cols, "clarification_id") {
		t.Errorf("the index %q does not lead with tenant_id", def)
	}
	if strings.Contains(def, "UNIQUE") {
		t.Errorf("the index %q is unique: this migration adds a lookup, not a write rule", def)
	}
}

// REQ-AMB-006 (migration 0126): the database itself holds one question per round of a slot of a conversation, for the CLARIFY decisions only, tenant first.
func TestARoundOfASlotHasItsNamedUniqueIndex(t *testing.T) {
	pool := migrated(t)
	var def string
	if err := pool.QueryRow(ctx(t), `SELECT indexdef FROM pg_indexes WHERE schemaname = current_schema() AND tablename = 'decision_record' AND indexname = 'decision_record_clarification_round_key'`).Scan(&def); err != nil {
		t.Fatalf("decision_record_clarification_round_key is not there: %v", err)
	}
	for _, want := range []string{"UNIQUE", "(tenant_id, ", "correlation_id", "slot", "round", "CLARIFY"} {
		if !strings.Contains(def, want) {
			t.Errorf("the index %q does not mention %s", def, want)
		}
	}
}
