package main

// REC-07 (SR on #1882; AGENT-16): the correction keys pinned outside the database. The Record that the anchor defends lives in the database, so the key a correction is checked against must come from the
// verifier's own configuration. The setting names a file-mounted JSON document of PUBLIC keys: {"keys":[{"key_id":"core-record.ed25519.1","identity":"core-record","public_key_hex":"<64 hex>"}]}. It is
// optional and has no default: not set, no correction is ever honoured. A set but unusable file is refused by the setting's name and never read past; no value is ever printed. A private key cannot be told
// from a public one by its bytes alone (both are 32), so the document has no member for one: an unknown member, a 64-byte key and a wrong-length key are refused.

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"io"
	"regexp"
	"strings"

	"github.com/Noemai-org/noema/services/core/record/verify"
)

// correctionIdentity is the one identity whose key signs a correction: the Record key (PERD 41.1).
const correctionIdentity = "core-record"

var pinnedKeyIDRe = regexp.MustCompile(`\Acore-record\.ed25519\.[1-9][0-9]{0,5}\z`)

type pinnedKeysDoc struct {
	Keys []struct {
		KeyID        string `json:"key_id"`
		Identity     string `json:"identity"`
		PublicKeyHex string `json:"public_key_hex"`
	} `json:"keys"`
}

// pinnedCorrectionKeys reads the optional pinned-keys setting. Not set: no keys and no error (no correction will be honoured).
func pinnedCorrectionKeys(env func(string) string, readFile func(string) ([]byte, error)) ([]verify.PinnedKey, error) {
	if strings.TrimSpace(env(envPinnedKeysFile)) == "" {
		return nil, nil
	}
	raw, err := fileBytes(env, readFile, envPinnedKeysFile)
	if err != nil {
		return nil, err
	}
	bad := settingError{envPinnedKeysFile, "does not hold a document of pinned public keys"}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var d pinnedKeysDoc
	if dec.Decode(&d) != nil {
		return nil, bad
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, bad // trailing content
	}
	if len(d.Keys) == 0 {
		return nil, bad
	}
	seen := map[string]bool{}
	out := make([]verify.PinnedKey, 0, len(d.Keys))
	for _, k := range d.Keys {
		pub, err := hex.DecodeString(k.PublicKeyHex)
		if err != nil || len(pub) != ed25519.PublicKeySize || k.Identity != correctionIdentity || !pinnedKeyIDRe.MatchString(k.KeyID) || seen[k.KeyID] {
			return nil, bad
		}
		seen[k.KeyID] = true
		out = append(out, verify.PinnedKey{KeyID: k.KeyID, Identity: k.Identity, Public: ed25519.PublicKey(pub)})
	}
	return out, nil
}
