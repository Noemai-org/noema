package trustport

import (
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// slaEvaluationsOf maps the clocks T12 evaluated to the Recorder's requests for SLA_EVALUATED (TRU-06), each for the tenant and the correlation of the decision (INV-12).
func slaEvaluationsOf(r intake.RecordRequest) []recorder.SLARequest {
	out := make([]recorder.SLARequest, 0, len(r.SLAEvaluations))
	for _, e := range r.SLAEvaluations {
		out = append(out, recorder.SLARequest{TenantID: r.TenantID, CorrelationID: r.CorrelationID, Evaluation: e})
	}
	return out
}
