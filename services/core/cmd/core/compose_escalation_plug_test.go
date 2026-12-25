package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"go.temporal.io/sdk/client"
)

// SYNTHETIC fixtures only (AGENT-25). SR's note 2 on noema#1511 (AGENTS §7, no silent failure): a starter that cannot be built is no start and no write, and it is said once, in fixed
// words, through the logger. Proves INV-07 (nothing is written when nothing can start) and AGENT-13 (the line holds no error text).

type noWorkflowClient struct{}

func (noWorkflowClient) ExecuteWorkflow(context.Context, client.StartWorkflowOptions, interface{}, ...interface{}) (client.WorkflowRun, error) {
	return nil, errors.New("not used")
}

func plugLog() (*slog.Logger, *bytes.Buffer) {
	var b bytes.Buffer
	return slog.New(slog.NewJSONHandler(&b, nil)), &b
}

func TestAnEscalationStarterThatCannotBeBuiltIsSaidAndStartsNothing(t *testing.T) {
	for _, c := range []struct {
		name string
		wc   workflowClient
		w    *WorkerConfig
		werr error
		part string
	}{
		{"the worker settings are invalid", noWorkflowClient{}, nil, errors.New("secret detail of the settings"), "worker_config_invalid"},
		{"the worker has no task queue", noWorkflowClient{}, &WorkerConfig{ActivityTimeout: time.Second}, nil, "starter_not_built"},
	} {
		late := &lateEscalation{}
		logger, buf := plugLog()
		plugEscalationStarter(late, plannedSteps{create: tstCreate}, c.wc, c.w, c.werr, logger)
		if !strings.Contains(buf.String(), `"part":"`+c.part+`"`) {
			t.Errorf("%s: the line does not name %s: %q", c.name, c.part, buf.String())
		}
		if strings.Contains(buf.String(), "secret detail") {
			t.Errorf("%s: the line carries the error's text: %q", c.name, buf.String())
		}
		if late.impl != nil {
			t.Errorf("%s: a starter was plugged in", c.name)
		}
	}
}

func TestNoWorkerConfigurationAtAllIsNotConfiguredAndSaysNothing(t *testing.T) {
	late := &lateEscalation{}
	logger, buf := plugLog()
	plugEscalationStarter(late, plannedSteps{create: tstCreate}, noWorkflowClient{}, nil, nil, logger)
	if buf.Len() != 0 || late.impl != nil {
		t.Errorf("said %q, plugged %v", buf.String(), late.impl)
	}
}

func TestABuiltEscalationStarterIsPluggedInAndSaysNothing(t *testing.T) {
	late := &lateEscalation{}
	logger, buf := plugLog()
	plugEscalationStarter(late, plannedSteps{create: tstCreate}, noWorkflowClient{}, &WorkerConfig{TaskQueue: "q", ActivityTimeout: time.Second}, nil, logger)
	if buf.Len() != 0 || late.impl == nil {
		t.Errorf("said %q, plugged %v", buf.String(), late.impl)
	}
}
