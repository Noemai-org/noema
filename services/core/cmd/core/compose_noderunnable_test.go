package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/intakeadapters"
)

// SYNTHETIC fixtures only (AGENT-25). A1267: the wiring that gives a write's first evaluation the intent node's runnable graph. Proves REQ-TRU-002, INV-16, A511.

type noFacts struct{}

func (noFacts) PolicyFacts(context.Context, intake.PolicyQuery, intakeadapters.FactNeed) (intakeadapters.FactSet, error) {
	return intakeadapters.FactSet{}, errors.New("no facts")
}

type markerRunnable struct{}

func (markerRunnable) Runnable(context.Context, intake.RunnableQuery) ([]string, error) {
	return nil, nil
}

func TestAServiceWithNoRunnablePortGetsTheIntentNodesGraph(t *testing.T) {
	svc := &intake.Service{}
	if err := plugIntentNodeRunnable(svc, tiPack(t), noFacts{}); err != nil {
		t.Fatal(err)
	}
	if svc.Runnable == nil {
		t.Fatal("the first evaluation of a write has no Runnable port")
	}
}

func TestAServiceThatHasARunnablePortKeepsIt(t *testing.T) {
	svc := &intake.Service{Runnable: markerRunnable{}}
	if err := plugIntentNodeRunnable(svc, tiPack(t), noFacts{}); err != nil {
		t.Fatal(err)
	}
	if _, ok := svc.Runnable.(markerRunnable); !ok {
		t.Fatalf("the port was replaced: %T", svc.Runnable)
	}
}

func TestAMissingServiceOrPackIsLeftAlone(t *testing.T) {
	if err := plugIntentNodeRunnable(nil, tiPack(t), noFacts{}); err != nil {
		t.Fatal(err)
	}
	svc := &intake.Service{}
	if err := plugIntentNodeRunnable(svc, nil, noFacts{}); err != nil || svc.Runnable != nil {
		t.Fatalf("%v %v", err, svc.Runnable)
	}
}

// A node the pack has no plan for has no graph: the port answers with an error, never "none" and never "all" (A511).
func TestTheIntentNodesPortFailsForANodeWithNoGraph(t *testing.T) {
	svc := &intake.Service{}
	if err := plugIntentNodeRunnable(svc, tiPack(t), noFacts{}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	ids, err := svc.Runnable.Runnable(ctx, intake.RunnableQuery{TenantID: "ten_aa", IntentID: "int_1", IntentVersion: 1, IntentNode: "node.that.has.no.plan", SnapshotID: "snap_1"})
	if err == nil || len(ids) != 0 {
		t.Fatalf("ids %v err %v", ids, err)
	}
}
