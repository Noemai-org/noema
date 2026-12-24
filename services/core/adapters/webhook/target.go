package webhook

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

// noDelivery is the version of a handoff with no delivery seen. It is a version token, not a statement that there is none.
const noDelivery = "none-seen"

// target is the engine's view of the one receiver.
type target struct {
	cfg  Config
	api  *client
	mu   sync.Mutex
	sent map[string]*dispatch // by handoff: the last delivery this process signed
}

// dispatch is one signed delivery. dead says it can no longer land (refused, or proven absent), so another may be sent. receipted says the receiver signed a receipt for it.
type dispatch struct {
	key, digest, bodyDigest string
	signedAt                time.Time // whole seconds, as in the signature
	dead, receipted         bool
}

type receipt struct {
	ReceiptID         string `json:"receipt_id"`
	Reference         string `json:"reference"`
	DeliveryReference string `json:"delivery_reference"`
	BodySHA256        string `json:"body_sha256"`
	ReceivedAt        string `json:"received_at"`
}

type status struct {
	System     string    `json:"system"`
	Tenant     string    `json:"tenant"`
	Reference  string    `json:"reference"`
	State      string    `json:"state"`
	Deliveries []receipt `json:"deliveries"`
	AsOf       string    `json:"as_of"`
}

const wholeSeconds = "2006-01-02T15:04:05Z"

// get reads one route with the status token and decodes an answer whose signature verifies. An unsigned or altered answer is never read.
func (t *target) get(ctx context.Context, path string, into any) error {
	token, err := credential(t.cfg.StatusTokenFile)
	if err != nil {
		return err
	}
	secret, err := credential(t.cfg.ReceiptSecretFile)
	if err != nil {
		return err
	}
	a, err := t.api.do(ctx, http.MethodGet, path, "Authorization", "Bearer "+token, nil)
	switch {
	case err != nil:
		return err
	case a.status == http.StatusUnauthorized || a.status == http.StatusForbidden:
		return connectorsdk.ErrNotAuthenticated
	case a.status != http.StatusOK || !signedBy(secret, a.header, a.body) || json.Unmarshal(a.body, into) != nil:
		return errAnswer
	}
	return nil
}

// Identity asks the receiver who it is, with the read credential. The three credentials must be different words: a shared one would let one side make the other's signature.
func (t *target) Identity(ctx context.Context) (connectorsdk.Identity, error) {
	words := map[string]bool{}
	for _, file := range []string{t.cfg.SigningSecretFile, t.cfg.ReceiptSecretFile, t.cfg.StatusTokenFile} {
		word, err := credential(file)
		if err != nil {
			return connectorsdk.Identity{}, err
		}
		words[word] = true
	}
	if len(words) != 3 {
		return connectorsdk.Identity{}, connectorsdk.ErrNotAuthenticated
	}
	var id struct{ System, Tenant string }
	if err := t.get(ctx, "/identity", &id); err != nil {
		return connectorsdk.Identity{}, err
	}
	return connectorsdk.Identity{System: id.System, Tenant: id.Tenant}, nil
}

// status reads the receiver's own statement about one handoff. It must be signed, be about this handoff and this account, and agree with itself.
func (t *target) status(ctx context.Context, handoff string) (status, time.Time, error) {
	var s status
	if err := t.get(ctx, "/deliveries/"+handoff, &s); err != nil {
		return status{}, time.Time{}, err
	}
	at, err := time.Parse(wholeSeconds, s.AsOf)
	held := len(s.Deliveries) > 0
	if err != nil || s.System != t.cfg.System || s.Tenant != t.cfg.Account || s.Reference != handoff || (s.State != "RECEIVED" && s.State != "NOT_RECEIVED") || (s.State == "RECEIVED") != held {
		return status{}, time.Time{}, errAnswer
	}
	return s, at, nil
}

var receiptIDRe = regexp.MustCompile(`\A[A-Za-z0-9_.:-]{1,128}\z`)

// Read looks a handoff up in the receiver's status. A delivery is an effect only if its receipt names this handoff and a reference of ours and, for a delivery this process signed, the digest
// of the exact body. A delivery that does not is an answer that cannot be used: nothing is concluded from the rest.
func (t *target) Read(ctx context.Context, subject string) (connectorsdk.Snapshot, error) {
	handoff, ok := handoffOf(subject)
	if !ok {
		return connectorsdk.Snapshot{}, errAnswer // another kind of subject: nothing is sent
	}
	s, _, err := t.status(ctx, handoff)
	if err != nil {
		return connectorsdk.Snapshot{}, err
	}
	version := noDelivery
	if len(s.Deliveries) > 0 {
		version = fmt.Sprintf("seen-%d-%s", len(s.Deliveries), s.Deliveries[0].ReceiptID)
	}
	out := connectorsdk.Snapshot{Version: version, State: map[string]json.RawMessage{"deliveries_seen": json.RawMessage(strconv.Itoa(len(s.Deliveries)))}}
	for _, r := range s.Deliveries {
		ref, key, digest, ok := parseReference(r.DeliveryReference)
		if !ok || ref != handoff || r.Reference != handoff || !receiptIDRe.MatchString(r.ReceiptID) || !t.sameBody(handoff, key, r.BodySHA256) {
			return connectorsdk.Snapshot{}, errAnswer
		}
		out.Effects = append(out.Effects, connectorsdk.Observed{Key: key, PayloadDigest: digest,
			Effect: contracts.ActionConnectorV1Effect{EffectRef: r.ReceiptID, Command: Command, AppliedAt: contracts.CommonV1Timestamp(r.ReceivedAt)}})
	}
	return out, nil
}

// sameBody compares the digest of a held delivery with the body this process sent under the key. For a delivery of an earlier process only the payload digest in the reference is left.
func (t *target) sameBody(handoff, key, digest string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	d := t.sent[handoff]
	return d == nil || d.key != key || d.bodyDigest == digest
}

// Write signs and sends the delivery once. It is refused before it is sent when the handoff already has a delivery, and it is not sent again while the last one of this process may still land.
func (t *target) Write(ctx context.Context, w connectorsdk.Write) connectorsdk.Wire {
	handoff, ok := handoffOf(w.Subject)
	if !ok || w.ExpectedVersion != noDelivery {
		return connectorsdk.Wire{Err: fmt.Errorf("%w: the handoff has a delivery or cannot be written", connectorsdk.ErrNotSent)}
	}
	ref := reference(handoff, w.Key, w.Digest)
	content, err := body(handoff, ref, w.Params)
	if err != nil {
		return connectorsdk.Wire{Err: fmt.Errorf("%w: the delivery cannot be built", connectorsdk.ErrNotSent)}
	}
	secret, err := credential(t.cfg.SigningSecretFile)
	if err != nil {
		return connectorsdk.Wire{Err: err}
	}
	d := &dispatch{key: w.Key, digest: w.Digest, bodyDigest: digestOf(content), signedAt: t.cfg.Clock.Now().Truncate(time.Second)}
	if err := t.begin(handoff, d); err != nil {
		return connectorsdk.Wire{Err: err}
	}
	a, err := t.api.do(ctx, http.MethodPost, "/deliveries", signatureHeader, sign(secret, d.signedAt, content), content)
	wire := t.outcome(a, err, handoff, ref, d.bodyDigest)
	t.mu.Lock()
	defer t.mu.Unlock()
	switch c := connectorsdk.ClassifyWire(wire).Class; {
	case c == connectorsdk.WireNotSent || c == connectorsdk.WireRejected:
		d.dead = true
	case c == connectorsdk.WireAccepted && !wire.BodyUnusable:
		d.receipted = true
	}
	return wire
}

// begin records a delivery before it is sent. The same delivery again is an unknown outcome with nothing sent; another delivery of the same handoff is not sent.
func (t *target) begin(handoff string, d *dispatch) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	before := t.sent[handoff]
	switch {
	case before == nil || before.dead:
		t.sent[handoff] = d
		return nil
	case before.key == d.key && before.digest == d.digest:
		return errLost
	}
	return fmt.Errorf("%w: another delivery of the handoff may still land", connectorsdk.ErrNotSent)
}

// lateSignature is the receiver's code for a signature outside its replay window: that delivery is refused, and the credential is not in question.
const lateSignature = "outside_replay_window"

// outcome turns the answer of a POST into what the transport saw. A 2xx is trusted as an acknowledgement only with a receipt that verifies and that binds our reference and the digest of the
// body; even then the read-back decides (AGENT-21).
func (t *target) outcome(a answer, err error, handoff, ref, bodyDigest string) connectorsdk.Wire {
	if err != nil {
		return connectorsdk.Wire{Err: err}
	}
	if a.status == http.StatusUnauthorized {
		var refused struct{ Error string }
		if json.Unmarshal(a.body, &refused) == nil && refused.Error == lateSignature {
			return connectorsdk.Wire{Status: http.StatusBadRequest}
		}
	}
	var got struct{ Receipt receipt }
	secret, err := credential(t.cfg.ReceiptSecretFile)
	bound := err == nil && signedBy(secret, a.header, a.body) && json.Unmarshal(a.body, &got) == nil && got.Receipt.Reference == handoff && got.Receipt.DeliveryReference == ref &&
		got.Receipt.BodySHA256 == bodyDigest
	return connectorsdk.Wire{Status: a.status, BodyUnusable: !bound}
}

// prover is a target whose receiver has declared what a proof of absence needs. Only then does the connector implement AbsenceProver (INV-37).
type prover struct {
	*target
	declared Absence
}

// Absent proves that the last delivery of a key did not land and cannot. All of this must hold: this process signed it (after a restart nothing is known, so nothing is proven); the receiver
// gave no receipt for it; and a signed status that does not have it was made more than the replay window and the lag after the time in the signature. Both times are compared as the receiver
// compares them, its own clock against the time we signed, so a difference between the two clocks does not matter.
func (p prover) Absent(ctx context.Context, subject, key string) (time.Time, bool) {
	handoff, ok := handoffOf(subject)
	if !ok {
		return time.Time{}, false
	}
	s, asOf, err := p.status(ctx, handoff)
	if err != nil || s.State != "NOT_RECEIVED" {
		return time.Time{}, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	d := p.sent[handoff]
	if d == nil || d.key != key || d.receipted || !asOf.After(d.signedAt.Add(p.declared.horizon())) {
		return time.Time{}, false
	}
	d.dead = true
	return asOf, true
}
