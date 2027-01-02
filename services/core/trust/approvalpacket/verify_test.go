package approvalpacket_test

// CON-03 (A2224(b)); REQ-TRU-015, REQ-TRU-017; INV-25, AGENT-15, REQ-SEC-004: a reader accepts every stored major of the packet (2, 3 and 4), refuses an unknown major, a text whose hash
// is not its stored hash, a packet of another tenant, and a version 4 packet that breaks the shared digit guard. The hash of one major never equals the hash of another's.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/trust/approvalpacket"
)

func sha(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func builtV4(t *testing.T) (text, hash string) {
	t.Helper()
	p, err := approvalpacket.BuildNonMonetary(nonMonetary())
	if err != nil {
		t.Fatal(err)
	}
	c, err := crypto.CanonicalJSON(p)
	if err != nil {
		t.Fatal(err)
	}
	h, err := approvalpacket.Hash(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(c), h
}

func TestVerifyAcceptsAStoredVersionThreePacket(t *testing.T) {
	v, err := approvalpacket.Verify(storedV3Text, storedV3Hash, "ten_demo")
	if err != nil || v.Major != 3 || v.Hash != storedV3Hash {
		t.Fatalf("got %+v, %v; want major 3 and the pinned hash", v, err)
	}
}

func TestVerifyAcceptsAVersionFourPacketAndItsHashIsNotVersionThrees(t *testing.T) {
	text, hash := builtV4(t)
	v, err := approvalpacket.Verify(text, hash, "ten_demo")
	if err != nil || v.Major != 4 || v.Hash != hash {
		t.Fatalf("got %+v, %v; want major 4", v, err)
	}
	if hash == storedV3Hash {
		t.Fatal("a version 4 packet hashes to the hash of the version 3 packet with the same members")
	}
}

func TestVerifyAcceptsAVersionTwoPacket(t *testing.T) {
	p := mustBuild(t, good())
	c, err := crypto.CanonicalJSON(p)
	if err != nil {
		t.Fatal(err)
	}
	h, _ := approvalpacket.Hash(p)
	if v, err := approvalpacket.Verify(string(c), h, "ten_demo"); err != nil || v.Major != 2 {
		t.Fatalf("got %+v, %v; want major 2", v, err)
	}
}

func TestVerifyRefusesAMixOfMajors(t *testing.T) {
	text, hash := builtV4(t)
	relabelled := strings.Replace(text, `"schema_version":"4.0"`, `"schema_version":"3.0"`, 1)
	if relabelled == text {
		t.Fatal("the label was not found")
	}
	if _, err := approvalpacket.Verify(relabelled, hash, "ten_demo"); !errors.Is(err, approvalpacket.ErrPacketHash) {
		t.Fatalf("a version 4 packet relabelled 3.0 under its own hash: want ErrPacketHash, got %v", err)
	}
	asFour := strings.Replace(storedV3Text, `"schema_version":"3.0"`, `"schema_version":"4.0"`, 1)
	if _, err := approvalpacket.Verify(asFour, storedV3Hash, "ten_demo"); !errors.Is(err, approvalpacket.ErrPacketHash) {
		t.Fatalf("a version 3 packet relabelled 4.0 under its own hash: want ErrPacketHash, got %v", err)
	}
	if sha(asFour) == storedV3Hash {
		t.Fatal("the hash of one major equals the other's")
	}
}

func TestVerifyRefusesAnUnknownMajor(t *testing.T) {
	for _, major := range []string{"5.0", "1.0", "0.1", "30.0"} {
		text := strings.Replace(storedV3Text, `"schema_version":"3.0"`, `"schema_version":"`+major+`"`, 1)
		if _, err := approvalpacket.Verify(text, sha(text), "ten_demo"); !errors.Is(err, approvalpacket.ErrPacketMajor) {
			t.Errorf("major %s: want ErrPacketMajor, got %v", major, err)
		}
	}
	for name, text := range map[string]string{"no version": `{"tenant_id":"ten_demo"}`, "not json": `x`, "empty": ``, "version not a string": `{"schema_version":4}`} {
		if _, err := approvalpacket.Verify(text, sha(text), "ten_demo"); !errors.Is(err, approvalpacket.ErrPacketMajor) {
			t.Errorf("%s: want ErrPacketMajor, got %v", name, err)
		}
	}
}

func TestVerifyRefusesAWrongTenantOnEveryMajor(t *testing.T) {
	text, hash := builtV4(t)
	if _, err := approvalpacket.Verify(text, hash, "ten_other"); !errors.Is(err, approvalpacket.ErrPacketTenant) {
		t.Fatalf("version 4: want ErrPacketTenant, got %v", err)
	}
	if _, err := approvalpacket.Verify(storedV3Text, storedV3Hash, "ten_other"); !errors.Is(err, approvalpacket.ErrPacketTenant) {
		t.Fatalf("version 3: want ErrPacketTenant, got %v", err)
	}
	if _, err := approvalpacket.Verify(storedV3Text, storedV3Hash, ""); !errors.Is(err, approvalpacket.ErrPacketTenant) {
		t.Fatalf("empty tenant: want ErrPacketTenant, got %v", err)
	}
}

func TestVerifyRefusesAChangedTextAndABadHash(t *testing.T) {
	changed := strings.Replace(storedV3Text, "widget ending 2144", "widget ending 2145", 1)
	if _, err := approvalpacket.Verify(changed, storedV3Hash, "ten_demo"); !errors.Is(err, approvalpacket.ErrPacketHash) {
		t.Fatalf("changed text under the old hash: want ErrPacketHash, got %v", err)
	}
	for _, h := range []string{"", "sha256:XYZ", strings.ToUpper(storedV3Hash)} {
		if _, err := approvalpacket.Verify(storedV3Text, h, "ten_demo"); !errors.Is(err, approvalpacket.ErrPacketHash) {
			t.Errorf("hash %q: want ErrPacketHash, got %v", h, err)
		}
	}
}

// A text that is valid JSON of the right members but not in the canonical form is refused even under its own SHA-256, so the stored text is always the text that was hashed on write.
func TestVerifyRefusesATextThatIsNotCanonical(t *testing.T) {
	spaced := strings.Replace(storedV3Text, `{"action":`, `{ "action":`, 1)
	if _, err := approvalpacket.Verify(spaced, sha(spaced), "ten_demo"); !errors.Is(err, approvalpacket.ErrPacketHash) {
		t.Fatalf("want ErrPacketHash, got %v", err)
	}
}

func TestVerifyHoldsAVersionFourPacketToTheSharedDigitGuard(t *testing.T) {
	text, _ := builtV4(t)
	arabic := strings.Replace(text, "widget ending 2144", "widget ending ٢١٤٤٥", 1)
	if arabic == text {
		t.Fatal("the target was not found")
	}
	if _, err := approvalpacket.Verify(arabic, sha(arabic), "ten_demo"); err == nil {
		t.Fatal("a version 4 packet with five digits of another script was accepted")
	}
}

func TestVersionFourBuildHoldsTheCommaRuleOfTheSharedDigitGuard(t *testing.T) {
	for name, set := range map[string]func(in *approvalpacket.Input){
		"summary":    func(in *approvalpacket.Input) { in.Summary = "Correct 1,234,567,890 now" },
		"on approve": func(in *approvalpacket.Input) { in.OnApprove = "Card 4111,1111,1111,1111 is corrected." },
		"on decline": func(in *approvalpacket.Input) { in.OnDecline = "Nothing is written for 1234,5678,90" },
	} {
		in := nonMonetary()
		set(&in)
		if _, err := approvalpacket.BuildNonMonetary(in); !errors.Is(err, approvalpacket.ErrDigitRun) {
			t.Errorf("%s: want ErrDigitRun, got %v", name, err)
		}
	}
	for _, ok := range []string{"Correct 20,000,000 now", "Correct 12,345 now", "Ends 4821", "No digits at all"} {
		in := nonMonetary()
		in.Summary = ok
		if _, err := approvalpacket.BuildNonMonetary(in); err != nil {
			t.Errorf("%q: want accepted, got %v", ok, err)
		}
	}
}

func TestVerifyRefusesAVersionFourPacketWithTenDigitsJoinedByCommas(t *testing.T) {
	text, _ := builtV4(t)
	bad := strings.Replace(text, "Correct the amount", "Correct 1,234,567,890 amount", 1)
	if bad == text {
		t.Fatal("the summary was not found")
	}
	if _, err := approvalpacket.Verify(bad, sha(bad), "ten_demo"); !errors.Is(err, approvalpacket.ErrDigitRun) {
		t.Fatalf("want ErrDigitRun, got %v", err)
	}
	// the same text under a version 3 label is a valid version 3 packet: stored data is read under its own major, never rewritten
	as3 := strings.Replace(bad, `"schema_version":"4.0"`, `"schema_version":"3.0"`, 1)
	if v, err := approvalpacket.Verify(as3, sha(as3), "ten_demo"); err != nil || v.Major != 3 {
		t.Fatalf("version 3 reads under its own shape: %+v, %v", v, err)
	}
}
