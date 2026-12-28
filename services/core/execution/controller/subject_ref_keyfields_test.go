package controller_test

import (
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

// EXE-17 (N5; SoT §35.5, REQ-EXE-012): the plan's key fields name a subject, not a transaction; the order is the order of the key's inputs (PERD §27.2).
func TestTheKeyFieldsNameASubjectRefInTheKeysOrder(t *testing.T) {
	typ := reflect.TypeOf(controller.KeyFields{})
	var got []string
	for i := 0; i < typ.NumField(); i++ {
		got = append(got, typ.Field(i).Name)
	}
	want := []string{"SubjectRef", "LogicalAction", "ReasonCode", "PolicyScope", "LogicalResolutionEpoch"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("KeyFields fields = %v, want %v", got, want)
	}
}
