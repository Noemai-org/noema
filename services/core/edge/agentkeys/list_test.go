package agentkeys_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/agentkeys"
)

const tenant = "ten_SYNTH01"

var bounds = agentkeys.Bounds{FileSizeCap: 16384, MaxKeys: 3, MaxDelegations: 4}

func pemOf(t testing.TB, curve elliptic.Curve) string {
	t.Helper()
	k, err := ecdsa.GenerateKey(curve, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

type doc map[string]any

// good is a SYNTHETIC list (AGENT-25): two keys of one agent (a rotation overlap, A1515) and one delegation bound to the first key.
func good(t testing.TB) doc {
	return doc{
		"schema_version": "1.0", "tenant_id": tenant, "generation": 3,
		"keys": []any{
			map[string]any{"kid": "agk_SYNTH01", "agent_id": "agt_SYNTH01", "alg": "ES256", "public_key_pem": pemOf(t, elliptic.P256())},
			map[string]any{"kid": "agk_SYNTH02", "agent_id": "agt_SYNTH01", "alg": "ES256", "public_key_pem": pemOf(t, elliptic.P256())},
		},
		"delegations": []any{
			map[string]any{"delegation_id": "dlg_SYNTH01", "principal_id": "usr_SYNTH01", "kid": "agk_SYNTH01", "capabilities": []any{"work.item.move"}, "expires_at": "2026-12-31T00:00:00Z"},
		},
	}
}

func bytesOf(t testing.TB, d doc) []byte {
	t.Helper()
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func keyAt(d doc, i int) map[string]any { return d["keys"].([]any)[i].(map[string]any) }
func dlgAt(d doc, i int) map[string]any { return d["delegations"].([]any)[i].(map[string]any) }

// OD-P-228 point 3: a valid list is read whole, keyed by kid and delegation id, with the digest of the exact bytes read.
func TestAValidListIsReadWhole(t *testing.T) {
	b := bytesOf(t, good(t))
	l, err := agentkeys.Parse(b, tenant, bounds)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	if l.Digest() != "sha256:"+hex.EncodeToString(sum[:]) || l.Generation() != 3 || l.Tenant() != tenant {
		t.Fatalf("digest %s generation %d tenant %s", l.Digest(), l.Generation(), l.Tenant())
	}
	k, ok := l.Key("agk_SYNTH02")
	if !ok || k.AgentID != "agt_SYNTH01" || k.Public == nil || k.Kid != "agk_SYNTH02" {
		t.Fatalf("key %+v %v", k, ok)
	}
	d, ok := l.Delegation("dlg_SYNTH01")
	if !ok || d.PrincipalID != "usr_SYNTH01" || d.Kid != "agk_SYNTH01" || !d.Covers("work.item.move") || d.Covers("work.item.close") {
		t.Fatalf("delegation %+v %v", d, ok)
	}
	if !d.ExpiresAt.Equal(time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("expires %v", d.ExpiresAt)
	}
	if _, ok := l.Key("agk_NONE"); ok {
		t.Fatal("an absent kid is found")
	}
	if _, ok := l.Delegation("dlg_NONE"); ok {
		t.Fatal("an absent delegation is found")
	}
}

// OD-P-228 point 3, point 5: each way a list can be wrong is refused whole, with the reason of the contract's AgentKeyListInvalidReason.
func TestEveryWrongListIsRefusedWithItsReason(t *testing.T) {
	type tc struct {
		reason agentkeys.Reason
		mutate func(d doc)
		raw    func(b []byte) []byte
	}
	cases := map[string]tc{
		"not JSON": {agentkeys.ReasonUnparsable, nil, func(b []byte) []byte { return []byte("{not json") }},
		"a repeated member": {agentkeys.ReasonUnparsable, nil, func(b []byte) []byte {
			return []byte(strings.Replace(string(b), `"generation":3`, `"generation":3,"generation":4`, 1))
		}},
		"a repeated nested member": {agentkeys.ReasonUnparsable, nil, func(b []byte) []byte {
			return []byte(strings.Replace(string(b), `"kid":"agk_SYNTH02"`, `"kid":"agk_SYNTH02","kid":"agk_SYNTH03"`, 1))
		}},
		"data after the document":        {agentkeys.ReasonUnparsable, nil, func(b []byte) []byte { return append(b, []byte(" {}")...) }},
		"an unknown member":              {agentkeys.ReasonSchemaInvalid, func(d doc) { d["default_key"] = "agk_SYNTH01" }, nil},
		"an unknown key member":          {agentkeys.ReasonSchemaInvalid, func(d doc) { keyAt(d, 0)["parent"] = "agk_SYNTH02" }, nil},
		"a parent delegation":            {agentkeys.ReasonSchemaInvalid, func(d doc) { dlgAt(d, 0)["parent_delegation_id"] = "dlg_SYNTH02" }, nil},
		"another schema version":         {agentkeys.ReasonSchemaInvalid, func(d doc) { d["schema_version"] = "2.0" }, nil},
		"generation zero":                {agentkeys.ReasonSchemaInvalid, func(d doc) { d["generation"] = 0 }, nil},
		"a kid of another shape":         {agentkeys.ReasonSchemaInvalid, func(d doc) { keyAt(d, 0)["kid"] = "agt_SYNTH01" }, nil},
		"an agent id of another shape":   {agentkeys.ReasonSchemaInvalid, func(d doc) { keyAt(d, 0)["agent_id"] = "usr_SYNTH01" }, nil},
		"an algorithm other than ES256":  {agentkeys.ReasonSchemaInvalid, func(d doc) { keyAt(d, 0)["alg"] = "none" }, nil},
		"a principal that is an agent":   {agentkeys.ReasonSchemaInvalid, func(d doc) { dlgAt(d, 0)["principal_id"] = "agt_SYNTH01" }, nil},
		"no capability":                  {agentkeys.ReasonSchemaInvalid, func(d doc) { dlgAt(d, 0)["capabilities"] = []any{} }, nil},
		"a repeated capability":          {agentkeys.ReasonSchemaInvalid, func(d doc) { dlgAt(d, 0)["capabilities"] = []any{"work.item.move", "work.item.move"} }, nil},
		"a capability of another shape":  {agentkeys.ReasonSchemaInvalid, func(d doc) { dlgAt(d, 0)["capabilities"] = []any{"*"} }, nil},
		"an expiry that is no timestamp": {agentkeys.ReasonSchemaInvalid, func(d doc) { dlgAt(d, 0)["expires_at"] = "tomorrow" }, nil},
		"a tenant of another shape":      {agentkeys.ReasonSchemaInvalid, func(d doc) { d["tenant_id"] = "SYNTH" }, nil},
		"a repeated kid":                 {agentkeys.ReasonDuplicateID, func(d doc) { keyAt(d, 1)["kid"] = "agk_SYNTH01" }, nil},
		"a repeated delegation id": {agentkeys.ReasonDuplicateID, func(d doc) {
			d["delegations"] = append(d["delegations"].([]any), map[string]any{"delegation_id": "dlg_SYNTH01", "principal_id": "usr_SYNTH02", "kid": "agk_SYNTH02", "capabilities": []any{"work.item.move"}, "expires_at": "2026-12-31T00:00:00Z"})
		}, nil},
		"a delegation naming an absent key": {agentkeys.ReasonDanglingKey, func(d doc) { dlgAt(d, 0)["kid"] = "agk_SYNTH09" }, nil},
		"a P-384 key":                       {agentkeys.ReasonKeyInvalid, func(d doc) { keyAt(d, 0)["public_key_pem"] = pemOf(t, elliptic.P384()) }, nil},
		"a key that is no PEM": {agentkeys.ReasonKeyInvalid, func(d doc) {
			keyAt(d, 0)["public_key_pem"] = "-----BEGIN PUBLIC KEY-----\nAAAA\n-----END PUBLIC KEY-----\n"
		}, nil},
		"a key with a second block": {agentkeys.ReasonSchemaInvalid, func(d doc) {
			keyAt(d, 0)["public_key_pem"] = keyAt(d, 0)["public_key_pem"].(string) + keyAt(d, 1)["public_key_pem"].(string)
		}, nil},
		"more keys than the bound": {agentkeys.ReasonCountExceeded, func(d doc) {
			for _, k := range []string{"agk_SYNTH03", "agk_SYNTH04"} {
				d["keys"] = append(d["keys"].([]any), map[string]any{"kid": k, "agent_id": "agt_SYNTH02", "alg": "ES256", "public_key_pem": pemOf(t, elliptic.P256())})
			}
		}, nil},
		"more delegations than the bound": {agentkeys.ReasonCountExceeded, func(d doc) {
			for _, id := range []string{"dlg_SYNTH02", "dlg_SYNTH03", "dlg_SYNTH04", "dlg_SYNTH05"} {
				d["delegations"] = append(d["delegations"].([]any), map[string]any{"delegation_id": id, "principal_id": "usr_SYNTH01", "kid": "agk_SYNTH01", "capabilities": []any{"work.item.move"}, "expires_at": "2026-12-31T00:00:00Z"})
			}
		}, nil},
		"another tenant's list": {agentkeys.ReasonTenantMismatch, func(d doc) { d["tenant_id"] = "ten_SYNTH02" }, nil},
		"larger than the cap":   {agentkeys.ReasonTooLarge, nil, func(b []byte) []byte { return append(b, make([]byte, bounds.FileSizeCap)...) }},
	}
	for name, c := range cases {
		d := good(t)
		if c.mutate != nil {
			c.mutate(d)
		}
		b := bytesOf(t, d)
		if c.raw != nil {
			b = c.raw(b)
		}
		_, err := agentkeys.Parse(b, tenant, bounds)
		var ie *agentkeys.InvalidError
		if !errors.As(err, &ie) || ie.Reason != c.reason {
			t.Errorf("%s: err %v, want reason %s", name, err, c.reason)
		}
	}
}

// A1518: the size cap is enforced by reading at most cap plus one byte, not by stat; a file of exactly the cap is read.
func TestReadFileEnforcesTheCapByReading(t *testing.T) {
	dir := t.TempDir()
	b := bytesOf(t, good(t))
	small := agentkeys.Bounds{FileSizeCap: int64(len(b)), MaxKeys: 3, MaxDelegations: 4}
	p := filepath.Join(dir, tenant+".json")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := agentkeys.ReadFile(p, tenant, small); err != nil {
		t.Fatalf("a file of exactly the cap: %v", err)
	}
	if err := os.WriteFile(p, append(b, ' '), 0o600); err != nil {
		t.Fatal(err)
	}
	var ie *agentkeys.InvalidError
	if _, err := agentkeys.ReadFile(p, tenant, small); !errors.As(err, &ie) || ie.Reason != agentkeys.ReasonTooLarge {
		t.Fatalf("one byte over the cap: %v", err)
	}
	if _, err := agentkeys.ReadFile(filepath.Join(dir, "absent.json"), tenant, small); !errors.As(err, &ie) || ie.Reason != agentkeys.ReasonMissing {
		t.Fatalf("an absent file: %v", err)
	}
	if _, err := agentkeys.ReadFile(dir, tenant, small); !errors.As(err, &ie) || ie.Reason != agentkeys.ReasonUnreadable {
		t.Fatalf("a directory: %v", err)
	}
}

// AGENT-13: the refusal never carries the document, a path, a line or an offset (OD-P-228 point 5).
func TestARefusalCarriesNoDetailOfTheDocument(t *testing.T) {
	d := good(t)
	keyAt(d, 0)["alg"] = "SECRET_MARKER"
	_, err := agentkeys.Parse(bytesOf(t, d), tenant, bounds)
	if err == nil || strings.Contains(err.Error(), "SECRET_MARKER") || strings.Contains(err.Error(), "agk_") {
		t.Fatalf("err %v", err)
	}
}

// A1518 (e): the bounds are required; a zero bound is a programming error, refused before any byte is read.
func TestParseRefusesUnsetBounds(t *testing.T) {
	if _, err := agentkeys.Parse(bytesOf(t, good(t)), tenant, agentkeys.Bounds{}); err == nil {
		t.Fatal("unset bounds accepted")
	}
}

// The contract's patterns and the loader's are one set: a change to one without the other fails here.
func TestThePatternsAreTheContracts(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "schemas", "common.v3.json"))
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Defs map[string]struct {
			Pattern string `json:"pattern"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	for def, got := range agentkeys.Patterns() {
		if s.Defs[def].Pattern != got {
			t.Errorf("%s: loader %q, contract %q", def, got, s.Defs[def].Pattern)
		}
	}
	if len(agentkeys.Patterns()) != 6 {
		t.Errorf("patterns %v", agentkeys.Patterns())
	}
}

// SR's carry from noema#1581 (OD-P-228 point 3; A1490 D13): one public key under two kids is refused whole, as a repeated kid is (DUPLICATE_ID): a key names
// one kid and one agent, so a signature cannot be accepted under a second kid or for a second agent. The same key in another PEM wrapping is the same key.
func TestOnePublicKeyUnderTwoKidsIsRefused(t *testing.T) {
	for name, mutate := range map[string]func(d doc){
		"the same agent": func(d doc) { keyAt(d, 1)["public_key_pem"] = keyAt(d, 0)["public_key_pem"] },
		"another agent": func(d doc) {
			keyAt(d, 1)["public_key_pem"], keyAt(d, 1)["agent_id"] = keyAt(d, 0)["public_key_pem"], "agt_SYNTH02"
		},
		"another wrapping": func(d doc) {
			keyAt(d, 1)["public_key_pem"] = strings.TrimSuffix(keyAt(d, 0)["public_key_pem"].(string), "\n")
		},
	} {
		d := good(t)
		mutate(d)
		_, err := agentkeys.Parse(bytesOf(t, d), tenant, bounds)
		var ie *agentkeys.InvalidError
		if !errors.As(err, &ie) || ie.Reason != agentkeys.ReasonDuplicateID {
			t.Errorf("%s: err %v; want DUPLICATE_ID", name, err)
		}
	}
}

// A2051 (A1835, A1985; AGENT-13, A154, A184): the list refuses any agent, key or delegation ID with more than payloadguard.Limit digits in a row, before anything
// of it is used, with a named reason (SCHEMA_INVALID) and an error that never carries the ID. These IDs are written by the tenant, not minted by the core, so the
// Record guard's exemption for core-minted ULID-shaped IDs must never let one through: the ten-digit cases are 26-character ULID shapes (SYNTHETIC).
func TestA2051AnIDWithALongDigitRunIsRefused(t *testing.T) {
	const ulidTen = "0123456789ABCDEFGHJKMNPQRS" // 26 characters, the core's ULID shape, ten digits in a row
	cases := map[string]func(d doc, id string){
		"an agent id":      func(d doc, id string) { keyAt(d, 0)["agent_id"] = "agt_" + id; keyAt(d, 1)["agent_id"] = "agt_" + id },
		"a key id":         func(d doc, id string) { keyAt(d, 1)["kid"] = "agk_" + id },
		"a delegation id":  func(d doc, id string) { dlgAt(d, 0)["delegation_id"] = "dlg_" + id },
		"a delegation kid": func(d doc, id string) { keyAt(d, 0)["kid"] = "agk_" + id; dlgAt(d, 0)["kid"] = "agk_" + id },
	}
	for name, set := range cases {
		for label, id := range map[string]string{"a ULID shape with ten digits in a row": ulidTen, "five digits in a row": "AB12345CD"} {
			t.Run(name+", "+label, func(t *testing.T) {
				d := good(t)
				set(d, id)
				_, err := agentkeys.Parse(bytesOf(t, d), tenant, bounds)
				var inv *agentkeys.InvalidError
				if !errors.As(err, &inv) || inv.Reason != agentkeys.ReasonSchemaInvalid {
					t.Fatalf("err %v; want INVALID SCHEMA_INVALID", err)
				}
				if strings.Contains(err.Error(), id) {
					t.Fatalf("the refusal %q repeats the ID", err.Error())
				}
			})
		}
	}
	// The boundary: four digits in a row, and runs of four split by letters, are accepted.
	d := good(t)
	keyAt(d, 0)["agent_id"], keyAt(d, 1)["agent_id"] = "agt_AB1234CD", "agt_AB1234CD"
	dlgAt(d, 0)["delegation_id"] = "dlg_1234A5678"
	if _, err := agentkeys.Parse(bytesOf(t, d), tenant, bounds); err != nil {
		t.Fatalf("runs of four refused: %v", err)
	}
}
