package intake

import "github.com/Noemai-org/noema/services/core/trust/clocks"

// evaluatePriorities derives the routing of each clock T12 evaluated from the pack's priority routing (TRU-06; PERD 23.5, A640), in the order of the clocks. The priority is raised and never lowered:
// each clock starts from the priority the clocks before it gave, so the last evaluation holds the highest. No port tells T12 the priority a case already has, so the first starts from none and is
// not marked as raised. A missing routing, or one that cannot route a phase, is an error and no evaluation (A660, INV-16): a clock is never acted on with a routing the pack does not give. The routing is not recorded (A1862, A1887).
func evaluatePriorities(statuses []clocks.Status, routing clocks.PriorityLookup) ([]clocks.Evaluation, error) {
	out := make([]clocks.Evaluation, 0, len(statuses))
	var current clocks.Priority
	for _, st := range statuses {
		ev, err := clocks.Prioritise(st, current, routing)
		if err != nil {
			return nil, err
		}
		out, current = append(out, ev), ev.Priority
	}
	return out, nil
}
