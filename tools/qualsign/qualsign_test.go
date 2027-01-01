package main

// SEC-21 (A2010, OD-P-158): the signing package for the records the Founder signs. The Founder signs; the agent prepares bytes and commands and never signs. Every key here is a SYNTHETIC test key.
// The vector was made by an independent implementation (Python `cryptography`, Ed25519 over tag || body), not by this code: seed 9d61b19d...7f60 is the RFC 8032 test 1 seed.

import (
	"bytes"
	"context"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	seedHex    = "9d61b19deffd5a60ba844af492ec2cc44449c5697b326919703bac031cae7f60"
	pubHex     = "d75a980182b10ab7d54bfed3c964073a0ee172f3daa62325af021a68f707511a"
	body       = `{"tenant_id":"t"}`
	vectorSig  = "87d5b66fe51bde8b45175ace6268b0f3ed634244c32333d3bc1430efb634be160d266752679a7290d0d9a4b60deb767fca9cc77f564b3a75bef1badab741ca01"
	wantPrefix = "noema/connector-qualification/v2\n"
)

func write(t *testing.T, dir, name, content string, mode os.FileMode) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestTheMessageIsTheTagThenTheBodyAndNothingElse(t *testing.T) { // SEC-21 (A2010)
	got, err := message("connector-qualification", []byte(body))
	if err != nil || string(got) != wantPrefix+body {
		t.Fatalf("message = %q, %v", got, err)
	}
	if _, err := message("receipt", []byte(body)); err == nil {
		t.Fatal("a kind with no entry in the table must be refused, not guessed")
	}
}

func TestTheSignatureMatchesTheIndependentVector(t *testing.T) { // SEC-21 (A2010)
	dir := t.TempDir()
	key := write(t, dir, "qualification.ed25519.1.key", seedHex+"\n", 0o400)
	s, err := loadFileKey(key, "qualification.ed25519.1")
	if err != nil {
		t.Fatal(err)
	}
	sig, err := sign(context.Background(), s, "connector-qualification", []byte(body))
	if err != nil || sig != vectorSig {
		t.Fatalf("sig = %q, %v", sig, err)
	}
	pub, _ := hex.DecodeString(pubHex)
	if !verify(pub, "connector-qualification", []byte(body), vectorSig) {
		t.Fatal("the vector does not verify")
	}
}

func TestAChangedBodyTagOrSignatureDoesNotVerify(t *testing.T) { // SEC-21 (A2010)
	pub, _ := hex.DecodeString(pubHex)
	for name, ok := range map[string]bool{
		"body":  verify(pub, "connector-qualification", []byte(`{"tenant_id":"u"}`), vectorSig),
		"kind":  verify(pub, "unknown", []byte(body), vectorSig),
		"upper": verify(pub, "connector-qualification", []byte(body), strings.ToUpper(vectorSig)),
		"short": verify(pub, "connector-qualification", []byte(body), vectorSig[:126]),
		"key":   verify(make([]byte, 32), "connector-qualification", []byte(body), vectorSig),
	} {
		if ok {
			t.Errorf("%s: verified", name)
		}
	}
}

func TestAKeyFileOthersCanReadOrThatIsNotASeedIsRefused(t *testing.T) { // SEC-21 (A2010)
	dir := t.TempDir()
	for name, c := range map[string]struct {
		content string
		mode    os.FileMode
	}{
		"group-readable": {seedHex + "\n", 0o640},
		"short":          {seedHex[:62] + "\n", 0o400},
		"not hex":        {strings.Repeat("z", 64) + "\n", 0o400},
	} {
		p := write(t, dir, name+".key", c.content, c.mode)
		if err := os.Chmod(p, c.mode); err != nil {
			t.Fatal(err)
		}
		if _, err := loadFileKey(p, "qualification.ed25519.1"); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := loadFileKey(filepath.Join(dir, "missing.key"), "qualification.ed25519.1"); err == nil {
		t.Error("a missing key file was accepted")
	}
}

func TestTheCommandsNeverPrintTheKey(t *testing.T) { // SEC-21 (A2010)
	dir := t.TempDir()
	key := write(t, dir, "qualification.ed25519.1.key", seedHex+"\n", 0o400)
	in := write(t, dir, "body.jcs", body, 0o644)
	var out, errb bytes.Buffer
	if code := run([]string{"sign", "-kind", "connector-qualification", "-key", key, "-key-id", "qualification.ed25519.1", "-in", in}, &out, &errb); code != 0 {
		t.Fatalf("sign exit %d: %s", code, errb.String())
	}
	if strings.TrimSpace(out.String()) != vectorSig || strings.Contains(out.String()+errb.String(), seedHex) {
		t.Fatalf("sign printed %q / %q", out.String(), errb.String())
	}
	pub := write(t, dir, "qualification.ed25519.1.pub", pubHex+"\n", 0o444)
	out.Reset()
	errb.Reset()
	if code := run([]string{"verify", "-kind", "connector-qualification", "-pub", pub, "-in", in, "-sig", vectorSig}, &out, &errb); code != 0 || !strings.Contains(out.String(), "VERIFIED") {
		t.Fatalf("verify exit %d: %q %q", code, out.String(), errb.String())
	}
	out.Reset()
	if code := run([]string{"verify", "-kind", "connector-qualification", "-pub", pub, "-in", in, "-sig", strings.Repeat("0", 128)}, &out, &errb); code == 0 {
		t.Fatal("a wrong signature exited 0")
	}
}

func TestTheBytesCommandPrintsTheExactMessageHashAndLength(t *testing.T) { // SEC-21 (A2010)
	dir := t.TempDir()
	in := write(t, dir, "body.jcs", body, 0o644)
	msg := filepath.Join(dir, "message.bin")
	var out, errb bytes.Buffer
	if code := run([]string{"bytes", "-kind", "connector-qualification", "-in", in, "-out", msg}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	raw, _ := os.ReadFile(msg)
	if string(raw) != wantPrefix+body || !strings.Contains(out.String(), "length 50") {
		t.Fatalf("file %q, printed %q", raw, out.String())
	}
}

func TestThePubCommandPrintsThePublicHalfOnly(t *testing.T) { // SEC-21 (A2010)
	dir := t.TempDir()
	key := write(t, dir, "qualification.ed25519.1.key", seedHex+"\n", 0o400)
	var out, errb bytes.Buffer
	if code := run([]string{"pub", "-key", key, "-key-id", "qualification.ed25519.1"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if strings.TrimSpace(out.String()) != pubHex || strings.Contains(out.String()+errb.String(), seedHex) {
		t.Fatalf("printed %q / %q", out.String(), errb.String())
	}
}
