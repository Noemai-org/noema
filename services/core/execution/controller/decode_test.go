package controller_test

// EXE-14 slice 2 follow-up (A987; REQ-EXE-001, REQ-TRU-008; INV-03, INV-17). SYNTHETIC data only.
//
// Execution loads the full generated `decision-grant.v2` type: a grant that carries `actor_kind`, `delegation_ref`, `assurance`, `approval_packet_hash` or `confirmation_event_id`
// loads, is verified over every member the signature covers, and runs. A member the contract does not define, a bad value and a v2-only member on a v1 grant are refused.

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

const fixtureV2 = "../../../../contracts/fixtures/valid/decision-grant.v2/delegated_governed_write.json"

// storedV2 is the stored form of a v2 grant: the fixture's document without `sig`, with every optional v2 member present.
func storedV2(t *testing.T) map[string]any {
	t.Helper()
	b, err := os.ReadFile(fixtureV2)
	if err != nil {
		t.Fatal(err)
	}
	doc := numbers(t, b)
	delete(doc, "sig")
	doc["confirmation_event_id"] = "cfe_01J9X7"
	return doc
}

// numbers reads a document with its numbers kept exact (a canonical document has no float).
func numbers(t *testing.T, b []byte) map[string]any {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func rawOf(t *testing.T, doc map[string]any) []byte {
	t.Helper()
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestAStoredV2GrantCarryingEveryOtherV2MemberLoads(t *testing.T) {
	sg, err := controller.DecodeGrant(rawOf(t, storedV2(t)), "k1", "ab")
	if err != nil {
		t.Fatalf("a v2 grant with actor_kind, delegation_ref, assurance, approval_packet_hash and confirmation_event_id must load: %v", err)
	}
	if sg.Grant.SlotKey != "ORIG:tx-123|v1" || sg.Grant.SlotEpoch != 1 || sg.Sig.KeyID != "k1" {
		t.Fatalf("%+v", sg)
	}
}

// What Execution verifies is the canonical form of what it loaded: it must equal the canonical form of the stored document, or a signature over the whole document never verifies.
func TestWhatItLoadsIsWhatTheSignatureCovers(t *testing.T) {
	doc := storedV2(t)
	sg, err := controller.DecodeGrant(rawOf(t, doc), "k1", "ab")
	if err != nil {
		t.Fatal(err)
	}
	want, err := crypto.CanonicalJSON(doc)
	if err != nil {
		t.Fatal(err)
	}
	got, err := crypto.CanonicalJSON(sg.Grant)
	if err != nil || string(got) != string(want) {
		t.Fatalf("loaded %s (%v), stored %s", got, err, want)
	}
}

func TestAV2GrantCarryingEveryOtherV2MemberRunsToAReceipt(t *testing.T) {
	w, c := governedWorld(t)
	now := w.Clock.Now()
	base := w.IssueSlotGrant(1, now.Add(-time.Minute), now.Add(10*time.Minute), "orig:TX1", 1)
	canon, err := crypto.CanonicalJSON(base.Grant)
	if err != nil {
		t.Fatal(err)
	}
	doc := numbers(t, canon)
	for k, v := range map[string]any{"actor_kind": "AGENT", "delegation_ref": "dlg_01HZZZZZZZZZZZZZZZZZZZZZZZ", "assurance": "STEP_UP",
		"approval_packet_hash": "sha256:abababababababababababababababababababababababababababababababab", "confirmation_event_id": "cfe_01J9X7"} {
		doc[k] = v
	}
	signed, err := crypto.CanonicalJSON(doc)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := w.Keys.SignWith(KeyID, crypto.GrantV2SigningMessage(signed))
	if err != nil {
		t.Fatal(err)
	}
	sg, err := controller.DecodeGrant(signed, KeyID, sig)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	w.Store(sg)
	out, err := c.Execute(ctx(t), TenantID, sg.Grant.GrantID)
	if err != nil || out.Receipt == nil || out.Void != "" {
		t.Fatalf("a signed v2 grant with the other members must execute: %+v %v", out, err)
	}
}

func TestADocumentTheContractDoesNotDefineIsRefused(t *testing.T) {
	for name, edit := range map[string]func(map[string]any){
		"an unknown member":                    func(d map[string]any) { d["surprise"] = 1 },
		"an actor_kind outside the enum":       func(d map[string]any) { d["actor_kind"] = "ROBOT" },
		"an assurance outside the enum":        func(d map[string]any) { d["assurance"] = "WISHFUL" },
		"a v1 grant carrying a v2-only member": func(d map[string]any) { d["schema_version"] = "1.0" },
	} {
		t.Run(name, func(t *testing.T) {
			doc := storedV2(t)
			edit(doc)
			if _, err := controller.DecodeGrant(rawOf(t, doc), "k1", "ab"); err == nil {
				t.Fatal("must be refused")
			}
		})
	}
}
