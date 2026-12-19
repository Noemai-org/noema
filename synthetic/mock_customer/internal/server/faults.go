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
	"strings"
	"time"

	"github.com/Noemai-org/noema/synthetic/mock_customer/internal/store"
)

var faultIDRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)

// The bounds of one fault. They keep a mistaken plan from wedging the target; they are not Noema's thresholds.
const (
	maxFaultCount = 1000
	maxDownMillis = 600000
	maxHoldMillis = 8000 // under the listener's 10 s write timeout, so a held apply can still answer
)

// paramOf names the one parameter a kind takes and its upper bound; a kind without an entry takes none.
var paramOf = map[string]struct {
	name string
	max  int64
}{store.TargetDBUnavailable: {"duration_ms", maxDownMillis}, store.VerificationFlaps: {"count", maxFaultCount}}

var faultKinds = []string{store.ApplyPartial, store.LyingAck, store.OutsideWriter, store.TargetDBUnavailable, store.VerificationFlaps, store.CrashMidway}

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

// holdIn is the body of a hold and of a release (which takes no duration).
type holdIn struct {
	Ref        string `json:"ref"`
	DurationMS *int64 `json:"duration_ms"`
}

func decodeHold(r io.Reader) (holdIn, bool) {
	var in holdIn
	dec := json.NewDecoder(io.LimitReader(r, maxBody))
	dec.DisallowUnknownFields()
	return in, dec.Decode(&in) == nil && !dec.More() && subjectRe.MatchString(in.Ref)
}

func postHold(w http.ResponseWriter, r *http.Request, st *store.Store) {
	in, ok := decodeHold(r.Body)
	if !ok || in.DurationMS == nil || *in.DurationMS < 1 || *in.DurationMS > maxHoldMillis {
		fail(w, 422, "a hold has a ref and a duration_ms from 1 to 8000")
		return
	}
	st.Faults.Hold(in.Ref, time.Duration(*in.DurationMS)*time.Millisecond)
	reply(w, 200, map[string]string{"result": "HELD"})
}

// getHold answers whether an apply is held at the target now (A1403; bench credential only). It reads the target's own state, never the caller's word.
func getHold(w http.ResponseWriter, r *http.Request, st *store.Store) {
	ref := r.URL.Query().Get("ref")
	if !subjectRe.MatchString(ref) {
		fail(w, 422, "a ref is required")
		return
	}
	reply(w, 200, map[string]any{"ref": ref, "engaged": st.Faults.HoldEngaged(ref)})
}

func postRelease(w http.ResponseWriter, r *http.Request, st *store.Store) {
	in, ok := decodeHold(r.Body)
	switch {
	case !ok || in.DurationMS != nil:
		fail(w, 422, "a release has a ref and nothing else")
	case !st.Faults.Release(in.Ref):
		fail(w, 404, "nothing holds that ref")
	default:
		reply(w, 200, map[string]string{"result": "RELEASED"})
	}
}

// namedSubjectIn is the body of a bench run that names the subject of its case (GW1, N5): the one member is the ref, `acct.customer:<id>`.
type namedSubjectIn struct {
	Ref string `json:"ref"`
}

func postSubject(w http.ResponseWriter, r *http.Request, st *store.Store) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBody))
	if err != nil {
		fail(w, 500, "read")
		return
	}
	if len(bytes.TrimSpace(raw)) > 0 {
		var in namedSubjectIn
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if dec.Decode(&in) != nil || dec.More() || !subjectRe.MatchString(in.Ref) || !strings.HasPrefix(in.Ref, store.SubjectKind+":") || store.SeedRecord(subjectID(in.Ref)) || strings.Contains(in.Ref, "..") {
			fail(w, 422, "a named subject has one member, a ref of this target's kind that is not a seed record")
			return
		}
		version, err := st.NamedSubject(r.Context(), subjectID(in.Ref))
		if err != nil {
			fail(w, 500, "store")
			return
		}
		reply(w, 200, map[string]string{"subject_ref": in.Ref, "version_token": version})
		return
	}
	id, version, err := st.NewSubject(r.Context())
	if err != nil {
		fail(w, 500, "store")
		return
	}
	reply(w, 200, map[string]string{"subject_ref": store.SubjectKind + ":" + id, "version_token": version})
}

// postFreeze (A1333) stands a hold on a record: no command and no outside writer changes it afterwards, and nothing releases it. The bench's own control: this target has no command for it (the
// acct pack has no hold capability); the ledger's hold is a command, a governed write (A1334).
func postFreeze(w http.ResponseWriter, r *http.Request, st *store.Store) {
	in, ok := decodeHold(r.Body)
	if !ok || in.DurationMS != nil {
		fail(w, 422, "a freeze has a ref and nothing else")
		return
	}
	switch found, err := st.Freeze(r.Context(), subjectID(in.Ref)); {
	case err != nil:
		fail(w, 500, "store")
	case !found:
		fail(w, 404, "no such subject")
	default:
		reply(w, 200, map[string]string{"result": "FROZEN"})
	}
}

// pendingContactIn is the body of the outside writer's control: the subject, the channel and value of the contact now pending, and whether the enterprise has verified it.
type pendingContactIn struct {
	Ref      string `json:"ref"`
	Channel  string `json:"channel"`
	Value    string `json:"value"`
	Verified bool   `json:"verified"`
	// RecentlyChanged, when given, says whether the target holds that the contact changed recently (A1565); the outside writer of a swap leaves it out and the fact stays as it was.
	RecentlyChanged *bool `json:"recently_changed,omitempty"`
}

// postPendingContact (A1363) replaces the pending contact as another writer would. The value is never echoed.
func postPendingContact(w http.ResponseWriter, r *http.Request, st *store.Store) {
	var in pendingContactIn
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBody))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || dec.More() || !subjectRe.MatchString(in.Ref) || (in.Channel != "email" && in.Channel != "phone") || in.Value == "" || len(in.Value) > 128 {
		fail(w, 422, "a pending contact has a ref, a channel (email or phone), a value and verified")
		return
	}
	found, err := st.SetPendingContact(r.Context(), subjectID(in.Ref), in.Channel, in.Value, in.Verified)
	if err == nil && found && in.RecentlyChanged != nil {
		found, err = st.SetContactRecentlyChanged(r.Context(), subjectID(in.Ref), *in.RecentlyChanged)
	}
	switch {
	case err != nil:
		fail(w, 500, "store")
	case !found:
		fail(w, 404, "no such subject")
	default:
		reply(w, 200, map[string]string{"result": "PENDING_CONTACT_SET"})
	}
}
