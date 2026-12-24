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

	"github.com/Noemai-org/noema/synthetic/mock_switch/internal/store"
)

// maxLoad bounds one case's records; it is not a threshold of Noema's.
const maxLoad = 1 << 20

var loadIDRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

type loadIn struct {
	Status         *string `json:"status"`
	Final          *bool   `json:"final"`
	SwitchRef      *string `json:"switch_ref"`
	RawCode        *string `json:"raw_code"`
	RawCodeLabel   *string `json:"raw_code_label"`
	DestinationAck *bool   `json:"destination_ack"`
	ReceivedAt     *string `json:"received_at"`
}

func (in *loadIn) loaded() (store.Loaded, bool) {
	if in == nil || in.Status == nil || in.Final == nil || in.SwitchRef == nil || in.RawCode == nil || in.RawCodeLabel == nil || in.DestinationAck == nil || in.ReceivedAt == nil {
		return store.Loaded{}, false
	}
	at, err := time.Parse(time.RFC3339, *in.ReceivedAt)
	ok := err == nil && store.KnownStatus(*in.Status) && *in.SwitchRef != "" && *in.RawCode != "" && *in.RawCodeLabel != ""
	return store.Loaded{Status: *in.Status, Final: *in.Final, SwitchRef: *in.SwitchRef, RawCode: *in.RawCode, RawCodeLabel: *in.RawCodeLabel, DestinationAck: *in.DestinationAck, ReceivedAt: at.UTC()}, ok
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
