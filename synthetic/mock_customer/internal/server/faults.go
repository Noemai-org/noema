package server

// A960: the fault controls of the bench listener. They answer the bench credential only (the check is NewTruth's) and exist on no other listener.

import (
	"bytes"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"regexp"
	"slices"

	"github.com/Noemai-org/noema/synthetic/mock_customer/internal/store"
)

var faultIDRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)

// The bounds of one fault. They keep a mistaken plan from wedging the target; they are not Noema's thresholds.
const (
	maxFaultCount = 1000
	maxDownMillis = 600000
)

// paramOf names the one parameter a kind takes and its upper bound; a kind without an entry takes none.
var paramOf = map[string]struct {
	name string
	max  int64
}{store.TargetDBUnavailable: {"duration_ms", maxDownMillis}, store.VerificationFlaps: {"count", maxFaultCount}}

var faultKinds = []string{store.ApplyPartial, store.LyingAck, store.OutsideWriter, store.TargetDBUnavailable, store.VerificationFlaps}

func decodeFault(r io.Reader) (store.Fault, bool) {
	body, err := io.ReadAll(io.LimitReader(r, maxBody+1))
	if err != nil || len(body) > maxBody {
		return store.Fault{}, false
	}
	f := store.Fault{Count: 1}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if dec.Decode(&f) != nil || dec.More() {
		return store.Fault{}, false
	}
	if f.Params == nil {
		f.Params = map[string]int64{}
	}
	if !faultIDRe.MatchString(f.ID) || !slices.Contains(faultKinds, f.Kind) || !subjectRe.MatchString(f.Match.Ref) || f.Count < 1 || f.Count > maxFaultCount {
		return store.Fault{}, false
	}
	want, takes := paramOf[f.Kind]
	if !takes {
		return f, len(f.Params) == 0
	}
	v, ok := f.Params[want.name]
	return f, ok && v >= 1 && v <= want.max && len(slices.Collect(maps.Keys(f.Params))) == 1
}

func postFault(w http.ResponseWriter, r *http.Request, st *store.Store) {
	f, ok := decodeFault(r.Body)
	if !ok {
		fail(w, 422, "a fault has a fault_id, a known kind, match.ref and the kind's own params")
		return
	}
	conflict, unknown, err := st.Arm(r.Context(), f, subjectID(f.Match.Ref))
	switch {
	case err != nil:
		fail(w, 500, "store")
	case conflict:
		fail(w, 409, "this fault_id is another fault")
	case unknown:
		fail(w, 422, "no such subject")
	default:
		reply(w, 200, map[string]string{"fault_id": f.ID})
	}
}
