package server

// IL's load route (A927, A1043): the bench replaces this target's transfers with one benchmark case's, in the shape benchmark/fixtures/vellum.py makes. Bench listener and bench
// credential only (the check is NewBench's). SYNTHETIC.

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/synthetic/mock_destination/internal/store"
)

// maxLoad bounds one case's records; it is not a threshold of Noema's.
const maxLoad = 1 << 20

var loadIDRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

type loadIn struct {
	CreditState     *string `json:"credit_state"`
	SettlementState *string `json:"settlement_state"`
	EffectiveAt     *string `json:"effective_at"`
}

func (in *loadIn) loaded() (store.Loaded, bool) {
	if in == nil || in.CreditState == nil || in.SettlementState == nil || in.EffectiveAt == nil {
		return store.Loaded{}, false
	}
	status, known := store.StatusOfCredit(*in.CreditState)
	at, err := time.Parse(time.RFC3339, *in.EffectiveAt)
	return store.Loaded{Status: status, SettlementState: *in.SettlementState, EffectiveAt: at.UTC()}, err == nil && known && store.KnownSettlement(*in.SettlementState)
}

// decodeLoad reads the map of transfer ID to record; anything unknown or missing refuses the whole load.
func decodeLoad(r io.Reader) (map[string]store.Loaded, bool) {
	body, err := io.ReadAll(io.LimitReader(r, maxLoad+1))
	if err != nil || len(body) > maxLoad {
		return nil, false
	}
	var in map[string]*loadIn
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || dec.More() || in == nil {
		return nil, false
	}
	out := make(map[string]store.Loaded, len(in))
	for id, rec := range in {
		loaded, ok := rec.loaded()
		if !ok || !loadIDRe.MatchString(id) {
			return nil, false
		}
		out[id] = loaded
	}
	return out, true
}

func postLoad(w http.ResponseWriter, r *http.Request, st *store.Store) {
	records, ok := decodeLoad(r.Body)
	if !ok {
		fail(w, 400, "not a load request")
		return
	}
	if err := st.Load(r.Context(), records); err != nil {
		fail(w, 500, "store")
		return
	}
	reply(w, 200, map[string]any{"result": "LOADED", "records": len(records)})
}
