package main

import (
	"errors"
	"fmt"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/slotanswer"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
)

// INP-01, A1973: the answer that lost to a message or a lapse is told its question can no longer be answered; any other failure stays what it was.
func TestINP01AnAnswerThatLostToAMessageIsToldItsQuestionIsOver(t *testing.T) {
	if err := taken409(fmt.Errorf("save: %w", intentstore.ErrMoved)); !errors.Is(err, slotanswer.ErrSuperseded) {
		t.Errorf("moved: %v; want ErrSuperseded", err)
	}
	down := errors.New("synthetic: down")
	if err := taken409(down); !errors.Is(err, down) || errors.Is(err, slotanswer.ErrSuperseded) {
		t.Errorf("another failure: %v", err)
	}
	if taken409(nil) != nil {
		t.Error("a saved answer became a failure")
	}
}
