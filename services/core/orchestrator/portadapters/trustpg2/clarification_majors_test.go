package trustpg2_test

// CON-03 (A2224(b), A2381); REQ-AMB-005, REQ-TRU-003, AGENT-15: the lookup of a stored question reads both majors of the clarification. Stored data is immutable, so a question written
// under clarification.v1 (which let through digits of another script and comma-joined runs) is read as it is, and one written under clarification.v2 is read the same way; a document that
// is not exactly the contract (an unknown member) is refused under both. Real PostgreSQL. All data is SYNTHETIC.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAStoredQuestionOfEitherMajorIsRead(t *testing.T) {
	for _, dir := range []string{"clarification", "clarification.v2"} {
		files, err := filepath.Glob("../../../../../contracts/fixtures/valid/" + dir + "/*.json")
		if err != nil || len(files) < 6 {
			t.Fatalf("%s: %d fixtures, %v", dir, len(files), err)
		}
		for _, f := range files {
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			var doc struct {
				ID string `json:"clarification_id"`
			}
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
			t.Run(dir+"/"+filepath.Base(f), func(t *testing.T) {
				w := newReqWorld(t)
				w.insertDecision(t, "ten_aa", "dec_Clar0001", "int_Synth01", "CLARIFY", string(raw))
				got, ok, err := w.clar("ten_aa").ByID(reqCtx(t), "ten_aa", doc.ID)
				if err != nil || !ok || got.ClarificationID != doc.ID || got.Slot == "" || got.QuestionKey == "" {
					t.Fatalf("ByID = %+v ok=%v err=%v; want the stored question", got, ok, err)
				}
			})
		}
	}
}

func TestAStoredQuestionWrittenUnderMajorOneIsStillReadAndAnUnknownMemberIsRefusedUnderBoth(t *testing.T) {
	raw, err := os.ReadFile("../../../../../contracts/fixtures/valid/clarification.v2/two_options.json")
	if err != nil {
		t.Fatal(err)
	}
	old := strings.Replace(string(raw), "NGN 20,000 at 07:12", "NGN 20,000 at 07:12 ref \u0662\u0661\u0664\u0664\u0665", 1)
	if old == string(raw) {
		t.Fatal("the label was not found")
	}
	w := newReqWorld(t)
	w.insertDecision(t, "ten_aa", "dec_Clar0001", "int_Synth01", "CLARIFY", old)
	if _, ok, err := w.clar("ten_aa").ByID(reqCtx(t), "ten_aa", "clr_01J9X4"); err != nil || !ok {
		t.Fatalf("a question stored under major 1 with digits of another script: ok=%v err=%v; want it read as stored", ok, err)
	}
	extra := strings.Replace(string(raw), `"round": 1`, `"round": 1, "tenant_id": "ten_aa"`, 1)
	w2 := newReqWorld(t)
	w2.insertDecision(t, "ten_aa", "dec_Clar0002", "int_Synth01", "CLARIFY", extra)
	if _, ok, err := w2.clar("ten_aa").ByID(reqCtx(t), "ten_aa", "clr_01J9X4"); err == nil || ok {
		t.Fatalf("an unknown member: ok=%v err=%v; want an error and no question", ok, err)
	}
}
