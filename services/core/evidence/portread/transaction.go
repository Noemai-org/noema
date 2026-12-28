package portread

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// The two members of a payload the core itself reads or sets: whether the list was whole (A706, A1252) and the version a revalidation compares (A1425).
const (
	memberComplete = "complete"
	memberVersion  = "version_token"
)

// TransactionReader reads one subject through the generic port (EVD-07 slice 2; A1766, A1800) and records the evidence. Every field is required, except Versions, Circuits and Sources.Finality.
type TransactionReader struct {
	Source      sourceread.Reader
	Sources     Sources
	Rec         Recorder
	Clock       clock.Clock
	ReadBy      string        // TRUST, OUTCOME, RESOLUTION or EXECUTION_REVALIDATION
	ReadTimeout time.Duration // the deadline of each read; from configuration, zero refuses every read (AGENT-16)
	// DataSource and Synthetic label a read that failed and so has no provenance; a successful read carries the connector's own label.
	DataSource  string
	Synthetic   bool
	SubjectKind string              // the kind the version read names the subject by; empty: the primary source's
	Versions    sourceread.Versions // the target's own version token (A1425); nil leaves the payload as the connector gave it
	// Circuits, when set, guards each read with the circuit of the asked source's read capability for the session's tenant (CAP-01, A1548). Unset, no circuit is consulted (the composition sets it).
	Circuits Circuits
}

func (r *TransactionReader) configured() error {
	switch {
	case r.Source == nil || r.Rec == nil || r.Clock == nil:
		return errors.New(prefix + "the reader is not fully configured")
	case r.ReadTimeout <= 0:
		return errors.New(prefix + "the reader needs a positive read timeout from configuration")
	case !readByAllowed[r.ReadBy]:
		return fmt.Errorf("%sread_by %q is not allowed", prefix, r.ReadBy)
	case r.Sources.Finality.ID != "" && r.Sources.Finality.ID == r.Sources.Destination.ID:
		return errors.New(prefix + "one source cannot be filled twice by one answer")
	}
	for _, s := range []Source{r.Sources.Primary, r.Sources.Switch, r.Sources.Destination} {
		if err := s.check(); err != nil {
			return err
		}
		if r.Circuits != nil && !packIDRe.MatchString(s.ReadCapability) {
			return fmt.Errorf("%ssource %s names no read capability for its circuit", prefix, s.ID)
		}
	}
	if r.Sources.Finality.ID != "" {
		return r.Sources.Finality.check()
	}
	return nil
}

// ReadTransaction asks the three targets about one subject and records one evidence item for each source an answer fills: the third answer fills two (A1250). The scope is the authenticated
// session's and is passed on unchanged (INV-12). A target that cannot answer is not an error of this call: its items say so, and the others are still read. An error is returned only for a request
// or configuration refused before reading, and for a failure to record (nothing further is read after it, EC-E16); the items recorded before that are returned with the error.
func (r *TransactionReader) ReadTransaction(ctx context.Context, scope sourceread.Scope, correlationID, ref string) ([]layer.Item, error) {
	if _, ok := ctx.Deadline(); !ok {
		return nil, errors.New(prefix + "the context needs a deadline")
	}
	if err := r.configured(); err != nil {
		return nil, err
	}
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	switch {
	case !principalRe.MatchString(scope.PrincipalID):
		return nil, fmt.Errorf("%sthe session's principal does not match the contract", prefix)
	case !recordRefRe.MatchString(ref):
		return nil, fmt.Errorf("%sthe transaction reference does not match the contract", prefix)
	case correlationID == "":
		return nil, errors.New(prefix + "a correlation id is required")
	}
	third := []Source{r.Sources.Destination}
	if r.Sources.Finality.ID != "" {
		third = append(third, r.Sources.Finality)
	}
	var items []layer.Item
	for i, fills := range [][]Source{{r.Sources.Primary}, {r.Sources.Switch}, third} {
		base := make([]layer.Observation, len(fills))
		for j, s := range fills {
			base[j] = layer.Observation{TenantID: scope.TenantID, CorrelationID: correlationID, Source: s.ID, SourceRecordID: ref, ReadBy: r.ReadBy,
				AuthorityClass: authorityClass(s), ResourceScope: s.ResourceKind + ":" + ref, PrincipalScope: scope.PrincipalID, Sensitivity: s.Sensitivity,
				Src: layer.Source{Authority: s.Authority, SourceLimit: s.Limit}, DataSource: r.DataSource, Synthetic: r.Synthetic}
		}
		for _, o := range r.read(ctx, scope, ref, fills, base, i == 0) {
			item, err := r.Rec.Record(ctx, o)
			if err != nil {
				return items, fmt.Errorf("%srecord: %w", prefix, err)
			}
			items = append(items, item)
		}
	}
	return items, nil
}

// read makes one request, named by the first source it fills, and returns one observation for each, in order. A failure, and an answer that does not fit the request, is said by all of them.
// The read is guarded by the circuit of the source it is named by (CAP-01): a read the circuit refuses is never made, and one that was made is settled once by what it says about the source.
func (r *TransactionReader) read(ctx context.Context, scope sourceread.Scope, ref string, fills []Source, base []layer.Observation, versioned bool) []layer.Observation {
	permit, err := r.circuitAllow(scope.TenantID, fills[0])
	if err != nil {
		return r.unusable(base, layer.ClassifyError(err), "", true)
	}
	defer permit.giveBack()
	cctx, cancel := context.WithTimeout(ctx, r.ReadTimeout)
	defer cancel()
	versioned = versioned && r.Versions != nil
	token := ""
	if versioned {
		token = r.version(cctx, scope, ref) // before the facts (INV-17): a change in between leaves the older token, which makes a grant stale, never the newer one, which would hide the change
	}
	req := sourceread.Request{Target: sourceread.Target{Source: fills[0].ID, ResourceKind: fills[0].ResourceKind}, SubjectRef: fills[0].ResourceKind + ":" + ref}
	for _, s := range fills {
		req.Fills = append(req.Fills, s.ID)
	}
	ans, err := r.Source.Read(cctx, scope, req)
	if err != nil {
		permit.settle(cctx, err)
		hash, noBytes := layer.BodyOf(err)
		return r.unusable(base, layer.ClassifyError(err), hash, noBytes)
	}
	malformed := func() []layer.Observation {
		permit.settle(cctx, &sourceread.ReadError{Failure: sourceread.FailureMalformed}) // an answer that cannot be read counts against the source, as the same failure from the connector does
		if ans.Provenance.Validate() != nil {
			return r.unusable(base, layer.ReadMalformed, "", true) // the label is the configured one: the connector's cannot back an item
		}
		for i := range base {
			base[i].DataSource, base[i].Synthetic = ans.Provenance.DataSource, ans.Provenance.Synthetic
		}
		return r.unusable(base, layer.ReadMalformed, ans.Provenance.RawHash, false)
	}
	if sourceread.Check(req, ans) != nil {
		return malformed()
	}
	got := make(map[string]sourceread.Observation, len(ans.Observations))
	for _, o := range ans.Observations {
		got[o.Source] = o
	}
	payloads := make([]map[string]any, len(fills))
	for i, s := range fills {
		p, ok := payloadOf(got[s.ID])
		if !ok {
			return malformed()
		}
		payloads[i] = p
	}
	permit.settle(cctx, nil)
	if versioned {
		putVersion(payloads[0], token, got[fills[0].ID].Complete)
	}
	now := r.Clock.Now()
	for i, s := range fills {
		o := got[s.ID]
		base[i].RawHash, base[i].DataSource, base[i].Synthetic = ans.Provenance.RawHash, ans.Provenance.DataSource, ans.Provenance.Synthetic
		base[i].EffectiveAt, base[i].Payload = o.EffectiveAt, payloads[i]
		// Final and Complete are the connector's own judgement (A1254, A1800 answer 5) and the core adds none: an item missing either, or with no time of its own, is never KNOWN (INV-19).
		determinate := o.Final && o.Complete && !o.EffectiveAt.IsZero()
		if o.EffectiveAt.IsZero() {
			base[i].EffectiveAt = now
		}
		base[i].Read = layer.Read{Class: layer.ReadOK, Determinate: determinate, ReadAt: now}
	}
	return base
}

// unusable fills in the observations of a read that gave no usable payload.
func (r *TransactionReader) unusable(base []layer.Observation, class layer.ReadClass, hash string, noBytes bool) []layer.Observation {
	now := r.Clock.Now()
	for i := range base {
		base[i].Read, base[i].RawHash, base[i].NoBytes = layer.Read{Class: class, ReadAt: now}, hash, noBytes
	}
	return base
}

// payloadOf is the payload as the Record can hold it: whole numbers only, as canonical JSON demands. A marker the payload carries must be a boolean that agrees with the answer's own.
func payloadOf(o sourceread.Observation) (map[string]any, bool) {
	dec := json.NewDecoder(bytes.NewReader(o.Payload))
	dec.UseNumber()
	var m map[string]any
	if dec.Decode(&m) != nil || m == nil {
		return nil, false
	}
	if _, err := crypto.CanonicalJSON(m); err != nil {
		return nil, false
	}
	if marker, held := m[memberComplete]; held {
		if b, ok := marker.(bool); !ok || b != o.Complete {
			return nil, false
		}
	}
	return m, true
}

// version asks for the target's own token of the subject (A1425), under the deadline of the read it belongs to. A failure, an empty token and one with a control character are no token. The core
// assumes nothing else about the token.
func (r *TransactionReader) version(ctx context.Context, scope sourceread.Scope, ref string) string {
	kind := r.SubjectKind
	if kind == "" {
		kind = r.Sources.Primary.ResourceKind
	}
	tok, err := r.Versions.VersionToken(ctx, scope, sourceread.Target{Source: r.Sources.Primary.ID, ResourceKind: kind}, kind+":"+ref)
	if err != nil || strings.ContainsFunc(tok, unicode.IsControl) {
		return ""
	}
	return tok
}

// putVersion puts the token in the primary payload. No token, or a list that was cut, leaves no token and a payload that is not complete, so no grant can be issued from it (INV-19).
func putVersion(payload map[string]any, token string, whole bool) {
	if token == "" || !whole {
		payload[memberComplete] = false
		delete(payload, memberVersion)
		return
	}
	payload[memberVersion] = token
}
