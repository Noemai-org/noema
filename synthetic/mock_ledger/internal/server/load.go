package server

// The load route (A1340): the bench adds the records of one benchmark case, each of the seed records' shape. Bench listener and bench credential only (the check is NewTruth's). A record that exists is
// never replaced; a record not of the shape refuses the whole load. SYNTHETIC.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/Noemai-org/noema/synthetic/mock_ledger/internal/store"
)

// maxLoad bounds one load; it is not a threshold of Noema's.
const maxLoad = 1 << 20

func postLoad(w http.ResponseWriter, r *http.Request, st *store.Store) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxLoad+1))
	if err != nil || len(body) > maxLoad {
		fail(w, 400, "not a load request")
		return
	}
	var in map[string]map[string]any
	dec := json.NewDecoder(bytes.NewReader(body))
	if dec.Decode(&in) != nil || dec.More() || len(in) == 0 {
		fail(w, 400, "not a load request")
		return
	}
	for id, facts := range in {
		if !store.ValidLoadedRecord(id, facts) {
			fail(w, 400, "not a load request")
			return
		}
	}
	switch err := st.LoadRecords(r.Context(), in); {
	case errors.Is(err, store.ErrExists):
		fail(w, 409, "a record with that id exists")
	case errors.Is(err, store.ErrRecord):
		fail(w, 400, "not a load request")
	case err != nil:
		fail(w, 500, "store")
	default:
		refs := make(map[string]string, len(in))
		for id := range in {
			refs[id] = store.SubjectKind + ":" + id
		}
		reply(w, 200, map[string]any{"result": "LOADED", "records": len(in), "subject_refs": refs})
	}
}
