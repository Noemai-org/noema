package server

// A1017: the clock control of the bench listener, in the shape of mock_ledger's. It answers the bench credential only (the check is NewTruth's) and is not a fault kind.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
)

// maxAdvanceSeconds bounds one step to a year, so a mistaken plan cannot run the clock out of its format; it is not a threshold of Noema's.
const maxAdvanceSeconds = 31536000

func (f *Faults) postClock(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Seconds *int64 `json:"advance_seconds"`
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBody))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || dec.More() || in.Seconds == nil || *in.Seconds < 0 || *in.Seconds > maxAdvanceSeconds {
		fail(w, 422, "advance_seconds is a whole number from 0 to 31536000")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), RequestDeadline)
	defer cancel()
	now, err := f.st.Advance(ctx, *in.Seconds)
	if err != nil {
		fail(w, 500, "store")
		return
	}
	reply(w, 200, map[string]string{"now": now})
}
