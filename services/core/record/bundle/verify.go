package bundle

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

var (
	keyIDRe  = regexp.MustCompile(`^[a-z][a-z-]*\.ed25519\.[1-9][0-9]*$`)
	pubKeyRe = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Verify checks a bundle against a published key set, offline: no database, no network, no key of ours. The order is the nightly job's: the chain (every
// hash, column and stored payload, from genesis), then every event's signature, then the head. The first finding is returned as a *Error, and nothing
// after it is checked. A clean result says the anchors were not checked: VerifyAnchored makes that check (REC-07, A830).
//
// The keys come only from keysJSON. The bundle cannot carry its own: a member the format does not define is refused (REQ-AUD-007).
func Verify(bundleJSON, keysJSON []byte) (Result, error) {
	res, _, err := verifyChain(bundleJSON, keysJSON)
	return res, err
}

// verifyChain is Verify, and also returns the chain's rows for the anchor check.
func verifyChain(bundleJSON, keysJSON []byte) (Result, []chain.Row, error) {
	keys, err := parseKeys(keysJSON)
	if err != nil {
		return Result{}, nil, err
	}
	var b Bundle
	if err := decodeStrict(bundleJSON, &b); err != nil {
		return Result{}, nil, &Error{Kind: KindFormat, Detail: "the bundle is not a " + Format + " document"}
	}
	if b.Format != Format {
		return Result{}, nil, &Error{Kind: KindFormat, Detail: "the bundle format is not " + Format}
	}
	if !chain.ValidTenantID(b.TenantID) {
		return Result{}, nil, &Error{Kind: KindFormat, Detail: "the tenant id is not of the tenant id shape"}
	}

	rows := make([]chain.Row, len(b.Events))
	for i, e := range b.Events {
		rows[i] = chain.Row{Seq: e.Seq, EventID: e.EventID, PrevHash: e.PrevHash, Hash: e.Hash, WrittenBy: e.WrittenBy, Actor: e.Actor, EventType: e.EventType,
			ObjectRef: e.ObjectRef, PayloadHash: e.PayloadHash, CorrelationID: e.CorrelationID, SchemaVersion: e.SchemaVersion, Body: e.Body, Payload: e.Payload}
	}
	checked, err := chain.VerifyRows(b.TenantID, rows)
	var be *chain.BreakError
	if errors.As(err, &be) {
		return Result{}, nil, &Error{Kind: be.Kind, Seq: be.Seq, Detail: be.Detail}
	}
	if err != nil {
		return Result{}, nil, err
	}

	for _, e := range b.Events {
		if f := checkSignature(e, keys); f != nil {
			return Result{}, nil, f
		}
	}

	head := chain.GenesisHash(b.TenantID)
	if checked > 0 {
		head = b.Events[checked-1].Hash
	}
	if b.Head.Seq != checked || b.Head.Hash != head {
		return Result{}, nil, &Error{Kind: KindHead, Seq: b.Head.Seq, Detail: "the head is not the newest event of the bundle"}
	}
	return Result{TenantID: b.TenantID, Events: checked, HeadHash: head, Anchors: AnchorsNotChecked}, rows, nil
}

// checkSignature is checkSignatures of record/verify, over one event and the published keys: the signed bytes are the RFC 8785 form of the stored body, the
// key must be in the set and belong to the emitter that wrote the event, and the signature must verify over the record-event domain tag of the body's version
// (the v6 label for major 6, A1680). A retired key still
// verifies; an event signed under a revoked key at or after compromised_since is UNTRUSTED_KEY.
func checkSignature(e Event, keys map[string]Key) *Error {
	fail := func(k Kind, d string) *Error { return &Error{Kind: k, Seq: e.Seq, Detail: d} }
	var doc map[string]any
	dec := json.NewDecoder(strings.NewReader(e.Body))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		return fail(KindSignature, "the stored body is not a JSON object")
	}
	canon, err := crypto.CanonicalJSON(doc)
	if err != nil {
		return fail(KindSignature, "the stored body cannot be canonicalised")
	}
	k, ok := keys[e.SigKeyID]
	switch {
	case !ok:
		return fail(KindSignature, "the signing key is not in the key set")
	case k.Identity != e.WrittenBy:
		return fail(KindSignature, "the signing key does not belong to the emitter that wrote the event")
	}
	raw, err := hex.DecodeString(k.PublicKey)
	if err != nil || len(raw) != ed25519.PublicKeySize || !signing.Verify(ed25519.PublicKey(raw), signing.RecordEventTagFor(versionOf(doc)), canon, e.SigValue) {
		return fail(KindSignature, "the signature does not verify")
	}
	if k.Status == "REVOKED" && k.CompromisedSince != nil {
		since, serr := time.Parse(time.RFC3339Nano, *k.CompromisedSince)
		at, aerr := time.Parse(time.RFC3339Nano, atOf(doc))
		if serr != nil || aerr != nil || !at.Before(since) {
			return fail(KindUntrustedKey, "the event was signed under a revoked key at or after compromised_since")
		}
	}
	return nil
}

// versionOf is the schema_version of the signed body: it chooses the label the signature is checked under (signing.RecordEventTagFor, A1680).
func versionOf(doc map[string]any) string {
	s, _ := doc["schema_version"].(string)
	return s
}

func atOf(doc map[string]any) string {
	s, _ := doc["at"].(string)
	return s
}

// parseKeys reads and checks the published key set. A key set that is not exactly the format is refused whole.
func parseKeys(data []byte) (map[string]Key, error) {
	bad := func(d string) error { return &Error{Kind: KindKeys, Detail: d} }
	var ks KeySet
	if err := decodeStrict(data, &ks); err != nil {
		return nil, bad("the key set is not a " + KeysFormat + " document")
	}
	if ks.Format != KeysFormat {
		return nil, bad("the key set format is not " + KeysFormat)
	}
	out := make(map[string]Key, len(ks.Keys))
	for _, k := range ks.Keys {
		switch {
		case !keyIDRe.MatchString(k.KeyID) || !strings.HasPrefix(k.KeyID, k.Identity+".ed25519."):
			return nil, bad("a key id is not of the key id shape of its identity")
		case !pubKeyRe.MatchString(k.PublicKey):
			return nil, bad("a public key is not 64 lower-case hex characters")
		case k.Status != "ACTIVE" && k.Status != "RETIRED" && k.Status != "REVOKED":
			return nil, bad("a key status is not ACTIVE, RETIRED or REVOKED")
		case (k.Status == "REVOKED") != (k.CompromisedSince != nil):
			return nil, bad("compromised_since is present exactly when the key is REVOKED")
		}
		if k.CompromisedSince != nil {
			if _, err := time.Parse(time.RFC3339Nano, *k.CompromisedSince); err != nil {
				return nil, bad("compromised_since is not an RFC 3339 time")
			}
		}
		if _, dup := out[k.KeyID]; dup {
			return nil, bad("a key id is listed twice")
		}
		out[k.KeyID] = k
	}
	return out, nil
}

// decodeStrict decodes one JSON document with no member the type does not define and nothing after it.
func decodeStrict(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("data after the document")
	}
	return nil
}
