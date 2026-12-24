package disclosure

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/bundle"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// The words the verifier uses (ruling A1025). ContentRedacted is the sentence the ruling gives.
const (
	ContentRedacted = "redacted: hash carried, content not verifiable"
	ContentVerified = "verified against payload_hash"
	ContentNone     = "no payload stored"

	// AttestationNotChecked is Result.Attestation: the signed attestation of core-record that the whole chain verified before redaction is not carried by the format yet, so the verifier says it did not
	// check it, as bundle.Result says of the anchors.
	AttestationNotChecked = "NOT_CHECKED"
)

// hashRe is the shape of every hash a disclosure carries.
var hashRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// Payload is what the verifier says of one event's payload: one of the Content words.
type Payload struct {
	Seq   int64
	State string
}

// Result is what a clean verification says. It proves that the carried hashes form one unbroken stretch of a chain: each event's prev_hash is the hash of the one before, from the first to the last.
// It does not prove that the hashes match the events' content (the body is not carried), and it says which payloads it could not check.
type Result struct {
	TenantID string
	From, To int64
	Events   int64
	HeadHash string
	// FromGenesis is true when the first event is sequence 1 and its prev_hash is the tenant's genesis hash. A range that starts later is a true stretch only if the document is trusted; nothing offline
	// ties its start to the genesis.
	FromGenesis bool
	// Redacted is the number of events whose payload content is not verifiable.
	Redacted int64
	Payloads []Payload
	// Attestation is AttestationNotChecked.
	Attestation string
	// Signatures is SignaturesNotChecked, as the document says: no signature is carried, so none was checked here.
	Signatures string
}

// Verify checks a disclosure document offline, with no key and no database: the document is exactly the format (no member it does not define), every hash has its shape, the sequence numbers are
// consecutive, each prev_hash is the hash of the event before it (the first is the genesis hash when it is sequence 1), a payload that is not redacted matches its payload_hash, and the head is the newest
// event. A redacted payload is reported as ContentRedacted. The first finding is returned as a *bundle.Error, and nothing after it is checked.
func Verify(docJSON []byte) (Result, error) {
	fail := func(k bundle.Kind, seq int64, d string) error { return &bundle.Error{Kind: k, Seq: seq, Detail: d} }
	var d Document
	dec := json.NewDecoder(bytes.NewReader(docJSON))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return Result{}, fail(bundle.KindFormat, 0, "the document is not a "+Format+" document")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Result{}, fail(bundle.KindFormat, 0, "data after the document")
	}
	switch {
	case d.Format != Format:
		return Result{}, fail(bundle.KindFormat, 0, "the document format is not "+Format)
	case d.Signatures != SignaturesNotChecked: // a document that is silent, or claims a check it cannot show, is not this format
		return Result{}, fail(bundle.KindFormat, 0, "the document does not say that its signatures are "+SignaturesNotChecked)
	case !chain.ValidTenantID(d.TenantID):
		return Result{}, fail(bundle.KindFormat, 0, "the tenant id is not of the tenant id shape")
	case len(d.Events) == 0:
		return Result{}, fail(bundle.KindFormat, 0, "the document holds no event")
	case d.Events[0].Seq < 1:
		return Result{}, fail(bundle.KindFormat, d.Events[0].Seq, "the first sequence number is below 1")
	}
	res := Result{TenantID: d.TenantID, From: d.Events[0].Seq, Attestation: AttestationNotChecked, Signatures: SignaturesNotChecked}
	prev := ""
	for i, e := range d.Events {
		if !hashRe.MatchString(e.Hash) || !hashRe.MatchString(e.PrevHash) || !hashRe.MatchString(e.PayloadHash) {
			return Result{}, fail(bundle.KindFormat, e.Seq, "a hash is not sha256: and 64 lower-case hex characters")
		}
		if want := res.From + int64(i); e.Seq != want {
			return Result{}, fail(chain.BreakSeqGap, e.Seq, "expected a consecutive sequence number")
		}
		switch {
		case i > 0 && e.PrevHash != prev:
			return Result{}, fail(chain.BreakPrevHash, e.Seq, "prev_hash is not the hash of the previous event")
		case i == 0 && e.Seq == 1:
			if e.PrevHash != chain.GenesisHash(d.TenantID) {
				return Result{}, fail(chain.BreakPrevHash, e.Seq, "prev_hash of sequence 1 is not the tenant's genesis hash")
			}
			res.FromGenesis = true
		}
		state, err := payloadState(e)
		if err != nil {
			return Result{}, err
		}
		if state == ContentRedacted {
			res.Redacted++
		}
		res.Payloads = append(res.Payloads, Payload{Seq: e.Seq, State: state})
		prev = e.Hash
	}
	last := d.Events[len(d.Events)-1]
	if d.Head.Seq != last.Seq || d.Head.Hash != last.Hash {
		return Result{}, fail(bundle.KindHead, d.Head.Seq, "the head is not the newest event of the document")
	}
	res.To, res.Events, res.HeadHash = last.Seq, int64(len(d.Events)), last.Hash
	return res, nil
}

// payloadState is the verdict on one event's payload. A redacted payload is never compared with its hash: it is not what the hash covers. A payload that is not redacted must be.
func payloadState(e Event) (string, error) {
	if e.Redacted {
		return ContentRedacted, nil
	}
	if len(e.Payload) == 0 || string(e.Payload) == "null" {
		return ContentNone, nil
	}
	var p any
	pd := json.NewDecoder(bytes.NewReader(e.Payload))
	pd.UseNumber()
	if err := pd.Decode(&p); err != nil {
		return "", &bundle.Error{Kind: chain.BreakPayloadHash, Seq: e.Seq, Detail: "the payload is not JSON"}
	}
	canon, err := crypto.CanonicalJSON(p)
	if err != nil || crypto.Hash(canon) != e.PayloadHash {
		return "", &bundle.Error{Kind: chain.BreakPayloadHash, Seq: e.Seq, Detail: "the payload does not match payload_hash"}
	}
	return ContentVerified, nil
}

// Cut is the disclosure of a range of a whole bundle, in the order the ruling gives (A1025): the whole bundle is verified first, against the published key set, with the REC-12 verifier; a bundle that
// does not verify gives no disclosure and the *bundle.Error. Then the range is selected, whole (SelectRange), and cut down by the allowlist (Disclose).
//
// The attestation the ruling asks core-record to sign (that the chain verified before redaction) is not made here: no contract defines it yet, so Cut returns a Document that carries none, and Verify says
// AttestationNotChecked.
func Cut(bundleJSON, keysJSON []byte, from, to int64) (Document, error) {
	if _, err := bundle.Verify(bundleJSON, keysJSON); err != nil {
		return Document{}, err
	}
	var b bundle.Bundle
	if err := json.Unmarshal(bundleJSON, &b); err != nil {
		return Document{}, err
	}
	picked, err := SelectRange(b, from, to)
	if err != nil {
		return Document{}, err
	}
	return Disclose(picked)
}
