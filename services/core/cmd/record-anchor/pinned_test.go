package main

// REC-07 / REQ-AUD-007 (SR on #1882; AGENT-16): the correction keys pinned outside the database come from a file-mounted document of PUBLIC keys. The setting is optional (not set: no correction is ever
// honoured), has no default, and a set but unusable file is refused by name, never read past. Every key here is SYNTHETIC.

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/verify"
)

func pinEnv(path string) func(string) string {
	return func(k string) string {
		if k == envPinnedKeysFile {
			return path
		}
		return ""
	}
}

func fileOf(content string) func(string) ([]byte, error) {
	return func(string) ([]byte, error) { return []byte(content), nil }
}

func publicHex(t *testing.T) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(pub)
}

func doc(entries ...string) string { return `{"keys":[` + strings.Join(entries, ",") + `]}` }

func entry(id, identity, pub string) string {
	return `{"key_id":"` + id + `","identity":"` + identity + `","public_key_hex":"` + pub + `"}`
}

func TestNoPinnedKeysSettingMeansNoPinnedKeys(t *testing.T) {
	keys, err := pinnedCorrectionKeys(pinEnv(""), fileOf(""))
	if err != nil || len(keys) != 0 {
		t.Fatalf("keys %v, err %v: the setting is optional and unset gives no pin", keys, err)
	}
}

func TestAWellFormedFileOfPublicKeysIsRead(t *testing.T) {
	a, b := publicHex(t), publicHex(t)
	keys, err := pinnedCorrectionKeys(pinEnv("/run/secrets/pins"), fileOf(doc(entry("core-record.ed25519.1", "core-record", a), entry("core-record.ed25519.2", "core-record", b))))
	if err != nil || len(keys) != 2 {
		t.Fatalf("keys %v, err %v", keys, err)
	}
	if keys[0].KeyID != "core-record.ed25519.1" || keys[0].Identity != "core-record" || hex.EncodeToString(keys[0].Public) != a || hex.EncodeToString(keys[1].Public) != b {
		t.Fatalf("keys %+v do not carry what the file holds", keys)
	}
	var _ []verify.PinnedKey = keys
}

func TestASetButUnusablePinFileIsRefusedByName(t *testing.T) {
	good := publicHex(t)
	priv := hex.EncodeToString(make([]byte, ed25519.PrivateKeySize))
	for name, c := range map[string]struct {
		path    string
		read    func(string) ([]byte, error)
		content string
	}{
		"a relative path":              {path: "pins.json", content: doc(entry("core-record.ed25519.1", "core-record", good))},
		"a file that cannot be read":   {path: "/run/secrets/pins", read: func(string) ([]byte, error) { return nil, errors.New("no such file") }},
		"an empty file":                {path: "/run/secrets/pins", content: "  \n"},
		"not JSON":                     {path: "/run/secrets/pins", content: "-----BEGIN PUBLIC KEY-----"},
		"no keys":                      {path: "/run/secrets/pins", content: doc()},
		"a private key (64 bytes)":     {path: "/run/secrets/pins", content: doc(entry("core-record.ed25519.1", "core-record", priv))},
		"a short key":                  {path: "/run/secrets/pins", content: doc(entry("core-record.ed25519.1", "core-record", good[:40]))},
		"a key that is not hex":        {path: "/run/secrets/pins", content: doc(entry("core-record.ed25519.1", "core-record", strings.Repeat("zz", 32)))},
		"a private_key member":         {path: "/run/secrets/pins", content: doc(`{"key_id":"core-record.ed25519.1","identity":"core-record","public_key_hex":"` + good + `","private_key_hex":"` + good + `"}`)},
		"another identity":             {path: "/run/secrets/pins", content: doc(entry("core-execution.ed25519.1", "core-execution", good))},
		"a key id of another identity": {path: "/run/secrets/pins", content: doc(entry("core-execution.ed25519.1", "core-record", good))},
		"a malformed key id":           {path: "/run/secrets/pins", content: doc(entry("../core-record", "core-record", good))},
		"the same key id twice":        {path: "/run/secrets/pins", content: doc(entry("core-record.ed25519.1", "core-record", good), entry("core-record.ed25519.1", "core-record", publicHex(t)))},
		"trailing content":             {path: "/run/secrets/pins", content: doc(entry("core-record.ed25519.1", "core-record", good)) + `{}`},
	} {
		t.Run(name, func(t *testing.T) {
			read := c.read
			if read == nil {
				read = fileOf(c.content)
			}
			keys, err := pinnedCorrectionKeys(pinEnv(c.path), read)
			var se settingError
			if err == nil || !errors.As(err, &se) || se.name != envPinnedKeysFile || len(keys) != 0 {
				t.Fatalf("keys %v, err %v: want a refusal naming %s", keys, err, envPinnedKeysFile)
			}
			if strings.Contains(err.Error(), good) {
				t.Fatal("the refusal printed a key")
			}
		})
	}
}
