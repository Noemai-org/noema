package anchor

// REQ-AUD-007 (the anchor document), INV-11, INV-21. Every value is SYNTHETIC.

import (
	"strings"
	"testing"
)

func goodDoc() Document {
	return Document{Version: DocumentVersion, TenantID: testTenant, Seq: 42, HeadHash: hash(42), Kind: KindScheduled, AnchoredAt: "2026-12-02T08:00:00Z"}
}

func TestDocumentCanonicalIsTheRFC8785FormAndTheKeyIsFixed(t *testing.T) {
	got, err := goodDoc().Canonical()
	if err != nil {
		t.Fatal(err)
	}
	want := `{"anchored_at":"2026-12-02T08:00:00Z","head_hash":"sha256:000000000000000000000000000000000000000000000000000000000000002a","kind":"SCHEDULED","seq":42,"tenant_id":"ten_Aaaa1111","version":1}`
	if string(got) != want {
		t.Fatalf("canonical bytes\n got %s\nwant %s", got, want)
	}
	if k := goodDoc().Key(); k != "anchors/v1/ten_Aaaa1111/00000000000000000042-SCHEDULED.json" {
		t.Fatalf("key %q", k)
	}
	d := goodDoc()
	d.Kind, d.RunID = KindRunBoundary, "run-7"
	if k := d.Key(); k != "anchors/v1/ten_Aaaa1111/00000000000000000042-RUN_BOUNDARY-run-7.json" {
		t.Fatalf("run key %q", k)
	}
	if p := TenantPrefix(testTenant); p != "anchors/v1/ten_Aaaa1111/" {
		t.Fatalf("prefix %q", p)
	}
}

func TestDocumentRefusals(t *testing.T) {
	cases := map[string]func(*Document){
		"version":        func(d *Document) { d.Version = 2 },
		"tenant":         func(d *Document) { d.TenantID = "tenant/../x" },
		"empty tenant":   func(d *Document) { d.TenantID = "" },
		"seq zero":       func(d *Document) { d.Seq = 0 },
		"seq negative":   func(d *Document) { d.Seq = -1 },
		"hash form":      func(d *Document) { d.HeadHash = "abc" },
		"hash upper":     func(d *Document) { d.HeadHash = strings.ToUpper(hash(1)) },
		"kind":           func(d *Document) { d.Kind = "MANUAL" },
		"scheduled+run":  func(d *Document) { d.RunID = "run-1" },
		"boundary no id": func(d *Document) { d.Kind = KindRunBoundary },
		"run id chars":   func(d *Document) { d.Kind, d.RunID = KindRunBoundary, "../run" },
		"run id long":    func(d *Document) { d.Kind, d.RunID = KindRunBoundary, strings.Repeat("a", 65) },
		"time zone":      func(d *Document) { d.AnchoredAt = "2026-12-02T09:00:00+01:00" },
		"time form":      func(d *Document) { d.AnchoredAt = "yesterday" },
	}
	if err := goodDoc().Validate(); err != nil {
		t.Fatalf("the good document is refused: %v", err)
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			d := goodDoc()
			mutate(&d)
			if d.Validate() == nil {
				t.Fatal("accepted")
			}
			if _, err := d.Canonical(); err == nil {
				t.Fatal("canonical bytes were made for an invalid document")
			}
		})
	}
}

func TestParseDocumentIsStrict(t *testing.T) {
	canon, err := goodDoc().Canonical()
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseDocument(canon)
	if err != nil || got != goodDoc() {
		t.Fatalf("round trip: %v %+v", err, got)
	}
	bad := map[string]string{
		"unknown member":     strings.Replace(string(canon), `"kind"`, `"extra":1,"kind"`, 1),
		"not canonical":      strings.Replace(string(canon), `{"`, "{ \"", 1),
		"trailing bytes":     string(canon) + "\n",
		"not json":           "x",
		"invalid document":   strings.Replace(string(canon), `"seq":42`, `"seq":0`, 1),
		"duplicate member":   strings.Replace(string(canon), `"version":1`, `"version":1,"version":1`, 1),
		"null in place":      strings.Replace(string(canon), `"seq":42`, `"seq":null`, 1),
		"string for integer": strings.Replace(string(canon), `"seq":42`, `"seq":"42"`, 1),
	}
	for name, in := range bad {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseDocument([]byte(in)); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

func TestStampIsUTCSeconds(t *testing.T) {
	if got := stamp(testStart()); got != "2026-12-02T08:00:00Z" {
		t.Fatalf("%q", got)
	}
}
