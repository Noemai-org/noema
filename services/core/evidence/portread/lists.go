package portread

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// ListSources are the two list sources of one subject, as the pack's descriptors give them: the records kept about the subject, and the records attached to each of those. They may name one
// source id; the resource kinds tell the two lists apart.
type ListSources struct{ Subject, Attached Source }

// ListReader reads the record lists of one subject, and the epoch that follows from them, through the generic port (EVD-07 slice 4; A461, A520, A1250, A1399; REQ-CTX-001, REQ-CTX-007;
// INV-12, INV-19, INV-21, AGENT-09). It checks every record itself: the connector's word is data. SubjectKind is the kind the source names its subject by (A1313); empty: the id alone.
type ListReader struct {
	Source          sourceread.Lister
	Sources         ListSources
	Rec             Recorder
	Clock           clock.Clock
	ReadBy          string        // TRUST, OUTCOME, RESOLUTION or EXECUTION_REVALIDATION
	ReadTimeout     time.Duration // the deadline of each read; from configuration, zero refuses every read (AGENT-16)
	MaxPayloadBytes int           // the size limit of one list payload; from configuration, zero refuses ReadLists (AGENT-16)
	DataSource      string        // with Synthetic, the label of a read that failed and so has no provenance
	Synthetic       bool
	SubjectKind     string

	terminal         []string // the statuses the pack declares terminal (NextEpoch only)
	terminalDeclared bool
}

func (r *ListReader) configured() error {
	switch {
	case r.Source == nil || r.Rec == nil || r.Clock == nil:
		return errors.New(prefix + "the reader is not configured for the lists")
	case r.ReadTimeout <= 0:
		return errors.New(prefix + "the reader needs a positive read timeout from configuration")
	case r.MaxPayloadBytes <= 0:
		return errors.New(prefix + "the reader needs a positive list size limit from configuration")
	case !readByAllowed[r.ReadBy]:
		return fmt.Errorf("%sread_by %q is not allowed", prefix, r.ReadBy)
	}
	for _, s := range []Source{r.Sources.Subject, r.Sources.Attached} {
		if err := s.check(); err != nil {
			return err
		}
	}
	return nil
}

func checkAsk(ctx context.Context, scope sourceread.Scope, ref string) error {
	if _, ok := ctx.Deadline(); !ok {
		return errors.New(prefix + "the context needs a deadline")
	}
	if err := scope.Validate(); err != nil {
		return err
	}
	switch {
	case !principalRe.MatchString(scope.PrincipalID):
		return fmt.Errorf("%sthe session's principal does not match the contract", prefix)
	case !recordRefRe.MatchString(ref):
		return fmt.Errorf("%sthe transaction reference does not match the contract", prefix)
	}
	return nil
}

func (r *ListReader) subject(ref string) string {
	if r.SubjectKind == "" {
		return ref
	}
	return r.SubjectKind + ":" + ref
}

// list makes one read under its own deadline.
func (r *ListReader) list(ctx context.Context, scope sourceread.Scope, source Source, subject string) (sourceread.List, error) {
	req := sourceread.ListRequest{Target: sourceread.Target{Source: source.ID, ResourceKind: source.ResourceKind}, SubjectRef: subject}
	if err := req.Validate(); err != nil {
		return sourceread.List{}, err
	}
	cctx, cancel := context.WithTimeout(ctx, r.ReadTimeout)
	defer cancel()
	return r.Source.List(cctx, scope, req)
}

// ReadLists reads the records kept about one subject and then, for each of them in id order, the records attached to it, and records one evidence item for each of the two lists. A source that
// cannot answer is an item whose status says so, never an error. When the first list cannot be relied on, the second is recorded as UNKNOWN with no payload, never left out and never an empty
// "none" (A473, INV-19); a first list that is whole and empty makes the second whole and empty (A1254). An error is returned only for a request or configuration refused before reading, and for a
// failure to record (nothing further is read after it, EC-E16); the items recorded before that are returned with the error.
func (r *ListReader) ReadLists(ctx context.Context, scope sourceread.Scope, correlationID, ref string) ([]layer.Item, error) {
	if err := r.configured(); err != nil {
		return nil, err
	}
	if err := checkAsk(ctx, scope, ref); err != nil {
		return nil, err
	}
	if correlationID == "" {
		return nil, errors.New(prefix + "a correlation id is required")
	}
	base := func(s Source) layer.Observation {
		return layer.Observation{TenantID: scope.TenantID, CorrelationID: correlationID, Source: s.ID, SourceRecordID: ref, ReadBy: r.ReadBy,
			AuthorityClass: authorityClass(s), ResourceScope: s.ResourceKind + ":" + ref, PrincipalScope: scope.PrincipalID, Sensitivity: s.Sensitivity,
			Src: layer.Source{Authority: s.Authority, SourceLimit: s.Limit}, DataSource: r.DataSource, Synthetic: r.Synthetic}
	}
	first, ids := r.subjectList(ctx, scope, ref, base(r.Sources.Subject))
	item, err := r.Rec.Record(ctx, first)
	if err != nil {
		return nil, fmt.Errorf("%srecord: %w", prefix, err)
	}
	items := []layer.Item{item}
	var second layer.Observation
	switch {
	case !first.Read.Determinate: // unusable, unavailable or cut
		second = r.unusable(base(r.Sources.Attached), sourceread.Provenance{}) // nothing was read for this list
	case len(ids) == 0:
		prov := sourceread.Provenance{RawHash: first.RawHash, DataSource: first.DataSource, Synthetic: first.Synthetic}
		second = r.whole(base(r.Sources.Attached), prov, first.EffectiveAt, true, []any{})
	default:
		second = r.attachedList(ctx, scope, ids, base(r.Sources.Attached))
	}
	if item, err = r.Rec.Record(ctx, second); err != nil {
		return items, fmt.Errorf("%srecord: %w", prefix, err)
	}
	return append(items, item), nil
}

// subjectList reads the first list. The ids are those of its records, in order, and mean something only when the observation is determinate.
func (r *ListReader) subjectList(ctx context.Context, scope sourceread.Scope, ref string, o layer.Observation) (layer.Observation, []string) {
	subject := r.subject(ref)
	page, err := r.list(ctx, scope, r.Sources.Subject, subject)
	if err != nil {
		return r.failed(o, err), nil
	}
	rows, latest, ok := rowsOf(page, func(l sourceread.Listed) bool { return ownRecord(l, scope, subject) })
	if !ok {
		return r.unusable(o, page.Provenance), nil
	}
	ids := make([]string, 0, len(page.Records))
	for _, l := range page.Records {
		ids = append(ids, l.ID)
	}
	sort.Strings(ids)
	return r.whole(o, page.Provenance, latest, page.Complete, rows), ids
}

// attachedList reads the records attached to each id, one read for each in order, and merges them into one list that is whole only if every read was.
func (r *ListReader) attachedList(ctx context.Context, scope sourceread.Scope, ids []string, o layer.Observation) layer.Observation {
	rows, complete, hashes := []any{}, true, []string{}
	var latest time.Time
	var prov sourceread.Provenance
	for i, id := range ids {
		page, err := r.list(ctx, scope, r.Sources.Attached, id)
		if err != nil {
			return r.failed(o, err)
		}
		// A source that keeps no principal for these records says none; the record they belong to was the session's own. One that names another principal is refused (INV-12).
		more, at, ok := rowsOf(page, func(l sourceread.Listed) bool {
			return l.SubjectRef == id && l.TenantID == scope.TenantID && (l.PrincipalID == "" || l.PrincipalID == scope.PrincipalID)
		})
		if i == 0 {
			prov = page.Provenance
		}
		if !ok || page.Provenance.DataSource != prov.DataSource {
			return r.unusable(o, page.Provenance)
		}
		if at.After(latest) {
			latest = at
		}
		rows, complete, hashes = append(rows, more...), complete && page.Complete, append(hashes, page.Provenance.RawHash)
	}
	// One page's hash is the hash of its bytes; several become one digest of their hashes, in id order, so the item names every page it was made from.
	if len(hashes) > 1 {
		sum := sha256.Sum256([]byte(strings.Join(hashes, "\n")))
		prov.RawHash = "sha256:" + hex.EncodeToString(sum[:])
	}
	return r.whole(o, prov, latest, complete, rows)
}

func markerHolds(page sourceread.List) bool { return page.Complete == (page.NextCursor == "") }

// ownRecord says that a record of the first list is about the subject and is the session's own (INV-12).
func ownRecord(l sourceread.Listed, scope sourceread.Scope, subject string) bool {
	return l.Status != "" && l.SubjectRef == subject && l.TenantID == scope.TenantID && l.PrincipalID == scope.PrincipalID
}

// rowsOf is a page's rows in id order and its latest time. ok is false when the page cannot be relied on: its marker and cursor disagree, its provenance cannot back an item, or a record is not
// one the caller accepts, has no usable id, repeats one, has no time or has no row the Record can hold.
func rowsOf(page sourceread.List, accepts func(sourceread.Listed) bool) (rows []any, latest time.Time, ok bool) {
	if !markerHolds(page) || page.Provenance.Validate() != nil {
		return nil, time.Time{}, false
	}
	records := slices.Clone(page.Records)
	sort.Slice(records, func(i, j int) bool { return records[i].ID < records[j].ID })
	rows = make([]any, 0, len(records))
	for i, l := range records {
		row, held := rowOf(l.Row)
		if !held || l.At.IsZero() || !recordRefRe.MatchString(l.ID) || (i > 0 && records[i-1].ID == l.ID) || !accepts(l) {
			return nil, time.Time{}, false
		}
		if l.At.After(latest) {
			latest = l.At
		}
		rows = append(rows, row)
	}
	return rows, latest, true
}

// rowOf is a row as the Record can hold it: one object, whole numbers only, as canonical JSON demands.
func rowOf(raw json.RawMessage) (map[string]any, bool) {
	if !json.Valid(raw) {
		return nil, false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if dec.Decode(&m) != nil || m == nil {
		return nil, false
	}
	_, err := crypto.CanonicalJSON(m)
	return m, err == nil
}

// whole is a list that was answered, as `{"items": [...], "complete": <bool>}`, the keys the pack's evidence mapping reads. A list over the size limit is refused whole, never cut. An empty list has
// no time of its own, so it takes the reader's.
func (r *ListReader) whole(o layer.Observation, p sourceread.Provenance, latest time.Time, complete bool, rows []any) layer.Observation {
	payload := map[string]any{"items": rows, "complete": complete}
	if raw, err := json.Marshal(payload); err != nil || len(raw) > r.MaxPayloadBytes { // marshalled as the Builder seals it
		return r.unusable(o, p)
	}
	now := r.Clock.Now()
	if latest.IsZero() {
		latest = now
	}
	o.RawHash, o.DataSource, o.Synthetic = p.RawHash, p.DataSource, p.Synthetic
	o.EffectiveAt, o.Payload = latest, payload
	o.Read = layer.Read{Class: layer.ReadOK, Determinate: complete, ReadAt: now}
	return o
}

// failed is a read that gave an error: its class, and the hash of the bytes that arrived or an explicit "no bytes".
func (r *ListReader) failed(o layer.Observation, err error) layer.Observation {
	o.Read = layer.Read{Class: layer.ClassifyError(err), ReadAt: r.Clock.Now()}
	o.RawHash, o.NoBytes = layer.BodyOf(err)
	return o
}

// unusable is an answer the reader cannot rely on: UNKNOWN with no payload. A provenance that cannot back an item leaves the configured label and says that no bytes were received.
func (r *ListReader) unusable(o layer.Observation, p sourceread.Provenance) layer.Observation {
	o.Read = layer.Read{Class: layer.ReadMalformed, ReadAt: r.Clock.Now()}
	if p.Validate() != nil {
		o.NoBytes = true
		return o
	}
	o.RawHash, o.DataSource, o.Synthetic = p.RawHash, p.DataSource, p.Synthetic
	return o
}

// ErrEpochUnknown means the list gave no usable answer, so no epoch can be named. Callers fail closed.
var ErrEpochUnknown = errors.New(prefix + "the list gives no usable epoch")

// maxEpoch keeps the answer inside the column's range (an integer): a finished record whose epoch is at the range's edge is not a usable answer.
const maxEpoch = 1<<31 - 1

// NextEpoch reads the first list once and names the logical resolution epoch of a new intent about the subject (PERD 28.2, A520; INV-12, INV-19): the highest epoch of a record whose status the
// pack calls terminal, plus one, and 1 when there is none. It records nothing: it runs at admission, and the Evidence stage records the list it uses. A list that cannot be relied on is
// ErrEpochUnknown, never 1, because a guessed 1 would reuse an earlier epoch's idempotency key. Any other error is a request or configuration refused before reading.
func (r *ListReader) NextEpoch(ctx context.Context, scope sourceread.Scope, ref string) (int, error) {
	switch {
	case r.Source == nil || r.Sources.Subject.ID == "" || r.Sources.Subject.ResourceKind == "":
		return 0, errors.New(prefix + "the reader has no list source")
	case r.ReadTimeout <= 0:
		return 0, errors.New(prefix + "the reader needs a positive read timeout from configuration")
	}
	if err := checkAsk(ctx, scope, ref); err != nil {
		return 0, err
	}
	subject := r.subject(ref)
	page, err := r.list(ctx, scope, r.Sources.Subject, subject)
	if err != nil || !page.Complete || !markerHolds(page) {
		return 0, ErrEpochUnknown
	}
	var highest int64
	seen := make(map[string]bool, len(page.Records))
	for _, l := range page.Records {
		if !recordRefRe.MatchString(l.ID) || seen[l.ID] || !ownRecord(l, scope, subject) {
			return 0, ErrEpochUnknown
		}
		seen[l.ID] = true
		if !r.isTerminal(l.Status) {
			continue
		}
		if l.Epoch < 1 || l.Epoch >= maxEpoch {
			return 0, ErrEpochUnknown
		}
		highest = max(highest, l.Epoch)
	}
	return int(highest) + 1, nil
}

func (r *ListReader) isTerminal(status string) bool {
	if !r.terminalDeclared {
		return packdoc.FinishedStatuses{}.Has(status) // the one word in use before packs could declare theirs: the stored epochs stay as they are
	}
	return slices.Contains(r.terminal, status)
}

// WithTerminalStatuses returns a copy of the reader that treats exactly these statuses as terminal (EXE-18; A1858, PERD 27.2). An empty list means that none is; a pack that declares none for
// this system never gets here (epochport.ForPack, A2035).
func (r *ListReader) WithTerminalStatuses(statuses []string) *ListReader {
	c := *r
	c.terminal, c.terminalDeclared = slices.Clone(statuses), true
	return &c
}
