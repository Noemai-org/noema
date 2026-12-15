package main

// A1320 (GW1; REQ-CAP-002, REQ-VER-001, REQ-EXE-006, REQ-CON-001; INV-03, INV-04, INV-14, INV-32, INV-34, AGENT-21): the composition holds for EVERY governed write of the two packs in one tenant,
// not for the first one a run reaches. For each write capability of the fin and acct pack files, read as data: (a) the pack gives an Outcome request, (b) a verifier request builds from realistic
// receipt facts, (c) its outcome entity has a registered reader, (d) a connector command with a minimum tier is declared, (e) its revalidation reads are declared, (f) it declares the slot family of
// an effect slot. The capabilities the nine GW1 cases need must exist, un-prohibited. A failing row here is a gap in the gap list of status/GW1.md; it is never skipped, weakened or removed to go
// green. Identifiers are SYNTHETIC; no pack id is written here (INV-14), the pack files give them.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/request"
)

type gwCapability struct {
	ID         string `json:"capability_id"`
	Prohibited bool   `json:"prohibited"`
	SideEffect string `json:"side_effect_class"`
	Reads      []struct {
		Name string `json:"name"`
	} `json:"revalidation_reads"`
	GovernedWrite *struct {
		MinConnectorTier string `json:"min_connector_tier"`
		SlotKey          struct {
			Family string `json:"family"`
		} `json:"slot_key"`
	} `json:"governed_write"`
}

func gwPackFile(t *testing.T, name string) ([]byte, string, []gwCapability) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("../../../../packs", name))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		PackID       string         `json:"pack_id"`
		Capabilities []gwCapability `json:"capabilities"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || doc.PackID == "" {
		t.Fatalf("pack %s: %v", name, err)
	}
	return raw, doc.PackID, doc.Capabilities
}

// gwWrites are the capabilities of a pack file that change a record or an effect and are not prohibited.
func gwWrites(caps []gwCapability) []gwCapability {
	var out []gwCapability
	for _, c := range caps {
		if !c.Prohibited && c.SideEffect != "NONE" && c.SideEffect != "" {
			out = append(out, c)
		}
	}
	return out
}

func TestEveryGovernedWriteOfTheFinAndAcctPacksIsComposable(t *testing.T) {
	for _, file := range []string{"fintech_v1.json", "acct_v1.json"} {
		raw, packID, caps := gwPackFile(t, file)
		outcomes, oerr := newPackOutcomes(raw)
		if oerr != nil {
			t.Fatalf("%s: the pack's outcomes: %v", packID, oerr)
		}
		for _, c := range gwWrites(caps) {
			c := c
			t.Run(c.ID, func(t *testing.T) {
				o, err := outcomes.For(context.Background(), "ten_aa", c.ID)
				if err != nil {
					t.Errorf("(a) no Outcome request for %s: %v", c.ID, err)
				} else if _, err := request.Build(realisticInputs(t, o)); err != nil {
					t.Errorf("(b) no verifier request for %s from realistic receipt facts: %v", c.ID, err)
				}
				if c.GovernedWrite == nil {
					return // a record write of the G1 path: (a) and (b) are all that apply
				}
				if _, err := outcomes.targetEntityOf(c.ID); err != nil {
					t.Errorf("(c) the outcome of %s reads no single entity: %v", c.ID, err)
				}
				if c.GovernedWrite.MinConnectorTier == "" {
					t.Errorf("(d) %s declares no minimum connector tier", c.ID)
				}
				if len(c.Reads) == 0 {
					t.Errorf("(e) %s declares no revalidation reads", c.ID)
				}
				if c.GovernedWrite.SlotKey.Family == "" {
					t.Errorf("(f) %s declares no effect slot family", c.ID)
				}
			})
		}
	}
}

// The capabilities the nine GW1 cases need exist in the pack files and are not prohibited (A848, A858 with D1 merged); resend and every other prohibited capability stays prohibited (A848).
func TestTheGW1CapabilitiesExistAndTheProhibitedOnesStayProhibited(t *testing.T) {
	_, finID, fin := gwPackFile(t, "fintech_v1.json")
	_, acctID, acct := gwPackFile(t, "acct_v1.json")
	index := func(caps []gwCapability) map[string]gwCapability {
		m := map[string]gwCapability{}
		for _, c := range caps {
			m[c.ID] = c
		}
		return m
	}
	fi, ac := index(fin), index(acct)
	for _, name := range []string{"cap.reverse_failed_debit", "cap.refund_unmatched_charge", "cap.place_dispute_hold"} {
		c, ok := fi[finID+"."+name]
		switch {
		case !ok:
			t.Errorf("the %s pack has no %s", finID, name)
		case c.Prohibited:
			t.Errorf("the %s pack still prohibits %s", finID, name)
		case c.GovernedWrite == nil:
			t.Errorf("%s declares no governed_write", c.ID)
		}
	}
	if c, ok := ac[acctID+".cap.update_contact_channel"]; !ok || c.Prohibited || c.GovernedWrite == nil {
		t.Errorf("the %s pack's contact update is missing, prohibited or not a governed write: %+v", acctID, c)
	}
	for _, name := range []string{"cap.resend_failed_transfer", "cap.transfer_funds", "cap.adjust_balance"} {
		if c, ok := fi[finID+"."+name]; ok && !c.Prohibited {
			t.Errorf("%s must stay prohibited", c.ID)
		}
	}
	for id, c := range fi {
		if strings.HasSuffix(id, "cap.resend_failed_transfer") && !c.Prohibited {
			t.Errorf("resend is not prohibited: %s", id)
		}
	}
}
