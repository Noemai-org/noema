package anchor

// REC-07 / REQ-AUD-007 (A2241, approved as A2243; INV-11, INV-21): the correction anchor. A document of its own kind that names a wrong anchor by key and version id, gives a reason and carries the
// Record key's signature; the checker reads it apart from the anchors, counts it as no anchor and never lets it be the newest. The signature is checked by the verifier, which holds the keys.
// Every value is SYNTHETIC.

import (
	"strings"
	"testing"
)

const wrongVersion = "3sL4kTh-Abcd.EfGh"

// sigHex is 128 hex characters in lower letters, the shape of a signature (not a real one).
var sigHex = strings.Repeat("ab12cd34", 16)

func wrongAnchorKey() string { return goodDoc().Key() }

func goodCorrection() Correction {
	return Correction{Version: CorrectionVersion, TenantID: testTenant, WrongKey: wrongAnchorKey(), WrongVersionID: wrongVersion,
		Reason: "The head was written for another run by mistake.", CorrectedAt: "2026-12-26T10:00:00Z", KeyID: "core-record.ed25519.1", Sig: sigHex}
}

func TestACorrectionIsTheRFC8785FormWithItsSignatureAndTheSigningBytesLeaveItOut(t *testing.T) {
	c := goodCorrection()
	got, err := c.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	want := `{"corrected_at":"2026-12-26T10:00:00Z","key_id":"core-record.ed25519.1","reason":"The head was written for another run by mistake.","sig":"` + sigHex +
		`","tenant_id":"ten_Aaaa1111","version":1,"wrong_key":"anchors/v1/ten_Aaaa1111/00000000000000000042-SCHEDULED.json","wrong_version_id":"3sL4kTh-Abcd.EfGh"}`
	if string(got) != want {
		t.Fatalf("canonical bytes\n got %s\nwant %s", got, want)
	}
	sb, err := c.SigningBytes()
	if err != nil || strings.Contains(string(sb), `"sig"`) || !strings.Contains(string(sb), `"wrong_version_id"`) {
		t.Fatalf("signing bytes %s (%v): must be the document without sig", sb, err)
	}
	unsigned := c
	unsigned.Sig = ""
	if sb2, err := unsigned.SigningBytes(); err != nil || string(sb2) != string(sb) {
		t.Fatalf("the signing bytes of an unsigned document differ: %s %v", sb2, err)
	}
	if _, err := unsigned.Canonical(); err == nil {
		t.Fatal("an unsigned correction has a canonical stored form")
	}
}

func TestACorrectionsKeyIsUnderTheTenantsPrefixAndNamesTheVersionItCorrects(t *testing.T) {
	k := goodCorrection().Key()
	if !strings.HasPrefix(k, TenantPrefix(testTenant)+"correction-") || !strings.HasSuffix(k, ".json") || !IsCorrectionKey(k) {
		t.Fatalf("key %q", k)
	}
	if len(k) != len(TenantPrefix(testTenant))+len("correction-")+32+len(".json") {
		t.Fatalf("key %q has the wrong length", k)
	}
	other := goodCorrection()
	other.WrongVersionID = "another-version"
	if other.Key() == k {
		t.Fatal("two versions of one anchor share a correction key")
	}
	other = goodCorrection()
	other.Reason = "another reason"
	if other.Key() != k {
		t.Fatal("the key depends on the reason")
	}
	for _, notCorrection := range []string{wrongAnchorKey(), TenantPrefix(testTenant) + "correction.json", TenantPrefix(testTenant) + "correction-abc.json", "anchors/v1/ten_Aaaa1111/x/correction-" + strings.Repeat("a", 32) + ".json"} {
		if IsCorrectionKey(notCorrection) {
			t.Errorf("%q is read as a correction key", notCorrection)
		}
	}
}

func TestACorrectionThatIsNotExactlyWhatTheOperatorActionWritesIsRefused(t *testing.T) {
	cases := map[string]func(*Correction){
		"another version":             func(c *Correction) { c.Version = 2 },
		"a bad tenant":                func(c *Correction) { c.TenantID = "tenant" },
		"a key of another tenant":     func(c *Correction) { c.WrongKey = strings.Replace(c.WrongKey, testTenant, "ten_Bbbb2222", 1) },
		"a key outside the prefix":    func(c *Correction) { c.WrongKey = "other/" + c.WrongKey },
		"a key that climbs":           func(c *Correction) { c.WrongKey = TenantPrefix(testTenant) + "../ten_Bbbb2222/x.json" },
		"a key with a slash":          func(c *Correction) { c.WrongKey = TenantPrefix(testTenant) + "sub/x.json" },
		"a bare key name, no prefix":  func(c *Correction) { c.WrongKey = "x.json" },
		"a bare anchor file name":     func(c *Correction) { c.WrongKey = "00000000000000000042-SCHEDULED.json" },
		"an empty key name":           func(c *Correction) { c.WrongKey = TenantPrefix(testTenant) },
		"no version id":               func(c *Correction) { c.WrongVersionID = "" },
		"a version id with a space":   func(c *Correction) { c.WrongVersionID = "a b" },
		"a version id too long":       func(c *Correction) { c.WrongVersionID = strings.Repeat("a", 513) },
		"no reason":                   func(c *Correction) { c.Reason = "" },
		"a blank reason":              func(c *Correction) { c.Reason = "   " },
		"a reason too long":           func(c *Correction) { c.Reason = strings.Repeat("a", 501) },
		"a reason with a newline":     func(c *Correction) { c.Reason = "one\ntwo" },
		"a reason with a control":     func(c *Correction) { c.Reason = "one\x01two" },
		"a time with a zone":          func(c *Correction) { c.CorrectedAt = "2026-12-26T10:00:00+01:00" },
		"a time with fractions":       func(c *Correction) { c.CorrectedAt = "2026-12-26T10:00:00.5Z" },
		"no key id":                   func(c *Correction) { c.KeyID = "" },
		"a key id that is a path":     func(c *Correction) { c.KeyID = "../core-record.ed25519.1" },
		"a key id with no version":    func(c *Correction) { c.KeyID = "core-record.ed25519." },
		"a signature that is short":   func(c *Correction) { c.Sig = sigHex[:127] },
		"a signature in upper case":   func(c *Correction) { c.Sig = strings.ToUpper(sigHex) },
		"a signature that is not hex": func(c *Correction) { c.Sig = strings.Repeat("z", 128) },
	}
	for name, mutate := range cases {
		c := goodCorrection()
		mutate(&c)
		if c.Validate() == nil {
			t.Errorf("%s was accepted", name)
		}
		if name != "a signature that is short" && name != "a signature in upper case" && name != "a signature that is not hex" {
			if _, err := c.SigningBytes(); err == nil {
				t.Errorf("%s has signing bytes", name)
			}
		}
	}
	if err := goodCorrection().Validate(); err != nil {
		t.Fatalf("the good correction was refused: %v", err)
	}
}

func TestParseCorrectionReadsOnlyTheCanonicalDocument(t *testing.T) {
	canon, err := goodCorrection().Canonical()
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseCorrection(canon)
	if err != nil || got != goodCorrection() {
		t.Fatalf("round trip %+v %v", got, err)
	}
	bad := map[string]string{
		"white space":    strings.Replace(string(canon), `{"corrected_at"`, `{ "corrected_at"`, 1),
		"trailing bytes": string(canon) + "\n",
		"unknown member": strings.Replace(string(canon), `{"corrected_at"`, `{"admin":true,"corrected_at"`, 1),
		"a duplicate":    strings.Replace(string(canon), `"version":1`, `"version":1,"version":1`, 1),
		"not json":       "not a correction",
		"an anchor":      `{"anchored_at":"2026-12-02T08:00:00Z","head_hash":"sha256:000000000000000000000000000000000000000000000000000000000000002a","kind":"SCHEDULED","seq":42,"tenant_id":"ten_Aaaa1111","version":1}`,
	}
	for name, b := range bad {
		if _, err := ParseCorrection([]byte(b)); err == nil {
			t.Errorf("%s was parsed", name)
		}
	}
}

// The checker reads a correction apart from the anchors: it is not an anchor (not counted, never the newest), it is listed with where it was found, and one that does not parse is a malformed
// object (an ERROR, A2240), never a correction.
func TestTheCheckerReadsACorrectionApartFromTheAnchors(t *testing.T) {
	r := newRig(t)
	rows := chainRows(t, testTenant, 12, "")
	publishAt(t, r, rows, KindScheduled, "")
	c := goodCorrection()
	canon, err := c.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	w := r.f.writer(t, r.clk)
	rc, err := w.Put(tctx(t), c.Key(), canon)
	if err != nil {
		t.Fatal(err)
	}
	res, err := checker(r, t).Check(tctx(t), testTenant, rows)
	if err != nil || res.Anchors != 1 || len(res.Findings) != 0 || len(res.Corrections) != 1 {
		t.Fatalf("err %v %+v", err, res)
	}
	if got := res.Corrections[0]; got.Doc != c || got.Key != c.Key() || got.VersionID != rc.VersionID {
		t.Fatalf("correction %+v, want the document found at %s version %s", got, c.Key(), rc.VersionID)
	}
	if res.Newest == nil || res.Newest.Seq != 12 {
		t.Fatalf("newest %+v: a correction must not change it", res.Newest)
	}

	// A correction-shaped object that is not a correction, and one that belongs to another tenant or sits at another key, is malformed.
	junk := TenantPrefix(testTenant) + "correction-" + strings.Repeat("0", 32) + ".json"
	if _, err := w.Put(tctx(t), junk, []byte("not a correction")); err != nil {
		t.Fatal(err)
	}
	foreign := goodCorrection()
	foreign.TenantID = "ten_Bbbb2222"
	foreign.WrongKey = strings.Replace(foreign.WrongKey, testTenant, "ten_Bbbb2222", 1)
	fb, _ := foreign.Canonical()
	if _, err := w.Put(tctx(t), TenantPrefix(testTenant)+"correction-"+strings.Repeat("1", 32)+".json", fb); err != nil {
		t.Fatal(err)
	}
	moved := goodCorrection()
	mb, _ := moved.Canonical()
	if _, err := w.Put(tctx(t), TenantPrefix(testTenant)+"correction-"+strings.Repeat("2", 32)+".json", mb); err != nil {
		t.Fatal(err)
	}
	res, err = checker(r, t).Check(tctx(t), testTenant, rows)
	if err != nil || res.Anchors != 4 || len(res.Corrections) != 1 {
		t.Fatalf("err %v %+v: the anchor and the three malformed objects are read, the correction is not an anchor", err, res)
	}
	if len(res.Findings) != 3 {
		t.Fatalf("findings %+v, want three malformed objects (junk, another tenant's, one at the wrong key)", res.Findings)
	}
	for _, f := range res.Findings {
		if f.Kind != FindingMalformed {
			t.Errorf("finding %+v is not malformed", f)
		}
	}
}

// REQ-SEC-004, INV-12: a correction that is another tenant's own, stored at its own proper key and listed under this tenant's check, is a malformed object for this tenant and never one of its
// corrections. (Each of the checker's two tenant guards alone is covered by the other; this kills the pair together.)
func TestAnotherTenantsCorrectionAtItsOwnKeyListedForThisTenantIsMalformed(t *testing.T) {
	r := newRig(t)
	rows := chainRows(t, testTenant, 3, "")
	other := goodCorrection()
	other.TenantID = "ten_Bbbb2222"
	other.WrongKey = strings.Replace(other.WrongKey, testTenant, "ten_Bbbb2222", 1)
	canon, err := other.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	rc, err := r.f.writer(t, r.clk).Put(tctx(t), other.Key(), canon)
	if err != nil {
		t.Fatal(err)
	}
	reader := foreignReader{Reader: r.f.reader(t, r.clk), v: Version{Key: other.Key(), VersionID: rc.VersionID}}
	res, err := (Checker{Reader: reader}).Check(tctx(t), testTenant, rows)
	if err != nil || len(res.Corrections) != 0 || len(res.Findings) != 1 || res.Findings[0].Kind != FindingMalformed || res.Anchors != 1 {
		t.Fatalf("err %v %+v: the other tenant's correction must be one malformed object and no correction", err, res)
	}
}

// REC-07 (A2301 to A2306): the Record reference of a correction is "cor_" and the 32 hex characters of the correction's key, read from the key and from nothing else. The vector is fixed (SYNTHETIC
// tenant, key and version ID; the hash was computed outside this code), so a change to the derivation cannot move the writer and the reader together.
func TestTheCorrectionsRecordReferenceIsFixedByItsKey(t *testing.T) {
	c := Correction{Version: CorrectionVersion, TenantID: "ten_Aaaa1111", WrongKey: "anchors/v1/ten_Aaaa1111/00000000000000000042-SCHEDULED.json", WrongVersionID: "3sL4kTh-Abcd.EfGh"}
	want := "cor_12995e70fa5c2e1fbad7124cc6bd0c4e"
	if got, ok := CorrectionRef(c.Key()); !ok || got != want {
		t.Fatalf("CorrectionRef(%q) = %q, %v; want %q", c.Key(), got, ok, want)
	}
	for name, key := range map[string]string{
		"empty":                "",
		"an anchor's key":      "anchors/v1/ten_Aaaa1111/00000000000000000042-SCHEDULED.json",
		"upper-case hex":       "anchors/v1/ten_Aaaa1111/correction-12995E70FA5C2E1FBAD7124CC6BD0C4E.json",
		"31 hex":               "anchors/v1/ten_Aaaa1111/correction-12995e70fa5c2e1fbad7124cc6bd0c4.json",
		"a nested path":        "anchors/v1/ten_Aaaa1111/x/correction-12995e70fa5c2e1fbad7124cc6bd0c4e.json",
		"a bad tenant":         "anchors/v1/nope/correction-12995e70fa5c2e1fbad7124cc6bd0c4e.json",
		"another root":         "other/v1/ten_Aaaa1111/correction-12995e70fa5c2e1fbad7124cc6bd0c4e.json",
		"a suffix after .json": "anchors/v1/ten_Aaaa1111/correction-12995e70fa5c2e1fbad7124cc6bd0c4e.json.bak",
	} {
		if got, ok := CorrectionRef(key); ok || got != "" {
			t.Fatalf("%s: CorrectionRef = %q, %v; want none", name, got, ok)
		}
	}
}
