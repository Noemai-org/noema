package synthetic_tushe

import (
	"context"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// TransactionSource answers the generic evidence port (EVD-07 slice 2; A1766, A1800) from this connector's three read ports. It holds everything the core no longer does: which states are final
// (A148, A1254), what each record's fields are called and which pack source each read answers. The ids are the pack's, from the composition's settings. Every field is required, except FinalityID.
type TransactionSource struct {
	Primary                                        adapters.Ledger
	Switch                                         adapters.Switch
	Destination                                    adapters.Destination
	PrimaryID, SwitchID, DestinationID, FinalityID string
}

var _ sourceread.Reader = TransactionSource{}

// Read answers one request about one transaction. A read the port could not answer is its own error, unchanged; one it answered with "unavailable" or with a record that cannot be used is a
// *sourceread.ReadError with the hash of the bytes. Final is this connector's judgement; Complete is true because each of the three ports refuses an answer that is cut.
func (s TransactionSource) Read(ctx context.Context, scope sourceread.Scope, req sourceread.Request) (sourceread.Answer, error) {
	return sourceread.Answer{}, &sourceread.ReadError{Failure: sourceread.FailureInvalid, RawCode: "NOT_BUILT"}
}
