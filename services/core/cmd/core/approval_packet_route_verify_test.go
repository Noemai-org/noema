package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// CON-03 (A2224(b)); REQ-TRU-015, REQ-TRU-017, REQ-SEC-004; INV-25, INV-12, AGENT-13: the route reads a stored packet under its own major (2, 3 or 4) through approvalpacket.Verify, and it
// refuses an unknown major, a hash that is not the stored text's, a text that is not in canonical form, another tenant's packet, and a packet with no value (the view has no word for it).

// apvStoredAs is the contract's fixture of one packet major, made the session tenant's with the route test's neutral words, in canonical form with its own hash.
func apvStoredAs(t *testing.T, major string, edit func(doc map[string]any)) approvalPacketRow {
	t.Helper()
	raw, err := os.ReadFile("../../../../contracts/fixtures/valid/approval-packet." + major + "/correction_over_threshold.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		t.Fatal(err)
	}
	doc["tenant_id"] = confTenant
	doc["action"].(map[string]any)["capability_id"] = "zz.widget_correction"
	doc["eligibility"].(map[string]any)["reason_code"] = "zz.reason.charge_differs_from_widget"
	if edit != nil {
		edit(doc)
	}
	canon, err := crypto.CanonicalJSON(doc)
	if err != nil {
		t.Fatal(err)
	}
	return apvRow(string(canon))
}

func apvRow(text string) approvalPacketRow {
	sum := sha256.Sum256([]byte(text))
	return approvalPacketRow{Hash: "sha256:" + hex.EncodeToString(sum[:]), JSON: text}
}

func apvServe(t *testing.T, row approvalPacketRow) (int, string) {
	t.Helper()
	rows := &apvPackets{found: true, row: row}
	h, iss := apvSetup(t, rows, apvLabelSet())
	rec := apvGet(h, confToken(iss, session.RoleApprover, "prn_apr"), apvPath)
	return rec.Code, rec.Body.String()
}

func TestAStoredPacketOfMajorTwoThreeOrFourIsServedUnderItsOwnMajor(t *testing.T) {
	for _, major := range []string{"v2", "v3", "v4"} {
		t.Run(major, func(t *testing.T) {
			row := apvStoredAs(t, major, nil)
			code, body := apvServe(t, row)
			if code != http.StatusOK {
				t.Fatalf("status %d: %s", code, body)
			}
			var got contracts.ApprovalPacketViewV2
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatalf("not approval-packet-view.v2: %v\n%s", err, body)
			}
			if string(got.PacketHash) != row.Hash || got.Action.Capability.Label != "Correct a widget" || got.Value.Total.AmountMinor != 2000000 || len(got.Value.Derivation) != 2 {
				t.Errorf("view %+v", got)
			}
		})
	}
}

func TestAStoredPacketOfAnUnknownMajorIsRefusedWithNothingOfIt(t *testing.T) {
	for _, v := range []string{"1.0", "5.0", "4.1x", ""} {
		row := apvStoredAs(t, "v4", func(d map[string]any) { d["schema_version"] = v })
		code, body := apvServe(t, row)
		if got, _ := errBodyOf(t, body); code != http.StatusInternalServerError || got != "INTERNAL_SAFETY_BLOCK" || strings.Contains(body, "zz.widget_correction") {
			t.Errorf("schema_version %q: %d %s", v, code, body)
		}
	}
}

func TestAStoredPacketWhoseTextIsNotItsHashIsRefused(t *testing.T) {
	row := apvStoredAs(t, "v3", nil)
	row.Hash = "sha256:" + strings.Repeat("a", 64)
	if code, body := apvServe(t, row); code != http.StatusInternalServerError || strings.Contains(body, "Correct a widget") {
		t.Errorf("%d %s", code, body)
	}
}

func TestAStoredPacketNotInCanonicalFormIsRefusedEvenWithItsOwnHash(t *testing.T) {
	row := apvStoredAs(t, "v4", nil)
	spaced := apvRow(strings.Replace(row.JSON, `"schema_version":`, `"schema_version" :`, 1))
	if code, body := apvServe(t, spaced); code != http.StatusInternalServerError || strings.Contains(body, "Correct a widget") {
		t.Errorf("%d %s", code, body)
	}
}

func TestAStoredPacketOfAnotherTenantIsTheOneNotFoundAtEveryMajor(t *testing.T) {
	for _, major := range []string{"v2", "v3", "v4"} {
		row := apvStoredAs(t, major, func(d map[string]any) { d["tenant_id"] = "ten_zz" })
		code, body := apvServe(t, row)
		if got, _ := errBodyOf(t, body); code != http.StatusNotFound || got != "NOT_FOUND_OR_NOT_AUTHORIZED" {
			t.Errorf("%s: %d %s", major, code, body)
		}
	}
}

func TestAStoredPacketWithNoValueIsRefusedBecauseTheViewHasNoWordForIt(t *testing.T) {
	row := apvStoredAs(t, "v4", func(d map[string]any) { delete(d, "value") })
	if code, body := apvServe(t, row); code != http.StatusInternalServerError || strings.Contains(body, `"total"`) {
		t.Errorf("%d %s", code, body)
	}
}
