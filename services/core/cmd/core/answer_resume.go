package main

import "github.com/Noemai-org/noema/services/core/orchestrator"

// What an answer does to the investigation that waits for it is not built yet (AMB-05).

const answersGap = "messages: an answer does not continue its investigation"

type answerContinuation struct {
	optionAnswers
	handlers optionAnswers
	lapses   *clarificationLapses
}

func buildAnswerContinuation(c Components, _ *orchestratorRecorder, _ *orchestrator.WriteRunner) (Components, []string, error) {
	return c, nil, nil
}
