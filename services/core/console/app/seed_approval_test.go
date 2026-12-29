package app

// UI-08 slice 4 and 5 folded (REQ-UI-003, REQ-SEC-004, REQ-TRU-017; INV-04, INV-12; AGENT-21): the browser harness's seed of an approval must put in the database what the real core puts, or the page cannot
// show it and the browser specs fail for the harness's sake, not the console's. Two things went wrong when the slices were folded and these tests hold them: an ACCEPT answer written without the packet hash the
// database's own check demands (`confirmation_answer_accept_names_packet`; the seed came back 500), and approvals of the dashboard's seed that have no stored packet (the page refuses a list that holds a
// request it cannot verify, so every approvals spec saw `unavailable`). The harness holds only _test.go files. Everything is SYNTHETIC.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/console/read"
	"github.com/Noemai-org/noema/services/core/internal/testpg/consoleseed"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// controlWorld is the browser harness's control port over a migrated database where the dashboard's set is planted too, as the browser specs find it.
func controlWorld(t *testing.T) (*world, *seeds, string) {
	t.Helper()
	w := newWorld(t)
	w.startOps(t)
	s := w.seeds(t)
	core := w.startCore(t, s)
	oldShift, oldNo, oldLabel, oldPools := consoleseed.Shift, consoleseed.NoControlFacts, consoleseed.Label, consoleseed.Pools
	t.Cleanup(func() {
		consoleseed.Shift, consoleseed.NoControlFacts, consoleseed.Label, consoleseed.Pools = oldShift, oldNo, oldLabel, oldPools
	})
	consoleseed.Shift = clock.System{}.Now().UTC().Add(-time.Minute).Sub(consoleseed.AsOf)
	consoleseed.NoControlFacts = true
	consoleseed.Label = "console"
	consoleseed.Pools = func(group, tenant, emitter string) *pgxpool.Pool {
		switch emitter {
		case "core-trust":
			return s.trust[tenant]
		case "admin":
			return s.admin[tenant]
		}
		return nil
	}
	consoleseed.Seed(t, w.admin, w.baseDSN)
	port := freePort(t)
	control(t, w, s, port, core)
	return w, s, "http://127.0.0.1:" + strconv.Itoa(port)
}

func post(t *testing.T, url string) (int, string) {
	t.Helper()
	var res *http.Response
	var err error
	for i := 0; i < 50; i++ { // the control port is served from a goroutine
		res, err = http.Post(url, "", nil)
		if err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// Every state the browser specs ask the control port for is seeded, and answers 200 with the request (REQ-UI-003).
func TestSeedApprovalEveryStateIsSeedable(t *testing.T) {
	_, _, ctl := controlWorld(t)
	for _, state := range []string{"waiting", "answered", "verified", "unknown", "expired"} {
		code, body := post(t, ctl+"/seed-approval?state="+state)
		if code != http.StatusOK {
			t.Errorf("seed-approval?state=%s: %d %s", state, code, body)
		}
	}
}

// What the console_read login lists is what the page can show: each request has its stored packet and the packet's text hashes to its stored hash (REQ-TRU-017, INV-04). A request without one makes the page
// refuse the whole list, so no seed may leave one, and none of another tenant is ever listed (REQ-SEC-004).
func TestSeededApprovalsAreAllShowableAndOnlyTheTenants(t *testing.T) {
	w, s, ctl := controlWorld(t)
	s.approval("ten_bb", "bx1", time.Hour, "9999") // the other tenant has a request of its own, with its packet
	for _, state := range []string{"waiting"} {
		if code, body := post(t, ctl+"/seed-approval?state="+state); code != http.StatusOK {
			t.Fatalf("seed-approval?state=%s: %d %s", state, code, body)
		}
	}
	src, err := read.New(w.pool, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	pg, err := src.Approvals(context.Background(), "ALL", nil, 200)
	if err != nil {
		t.Fatal(err)
	}
	if len(pg.Rows) < 2 {
		t.Fatalf("the planted set and the seed should be listed, got %d", len(pg.Rows))
	}
	for _, f := range pg.Rows {
		sum := sha256.Sum256([]byte(f.PacketJSON))
		if f.PacketJSON == "" || f.PacketHash != "sha256:"+hex.EncodeToString(sum[:]) {
			t.Errorf("%s has no stored packet whose text hashes to its stored hash: the page would refuse the list", f.RequestID)
		}
		var pkt struct {
			TenantID string `json:"tenant_id"`
		}
		if json.Unmarshal([]byte(f.PacketJSON), &pkt) == nil && pkt.TenantID != "" && pkt.TenantID != "ten_aa" {
			t.Errorf("%s is the packet of tenant %s in the list of ten_aa", f.RequestID, pkt.TenantID)
		}
	}
	rows, err := w.admin.Query(context.Background(), `SELECT confirmation_request_id FROM confirmation_request WHERE tenant_id = 'ten_bb'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	others := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		others[id] = true
	}
	if len(others) == 0 {
		t.Fatal("the planted set holds an approval of the other tenant for this attack to mean something")
	}
	for _, f := range pg.Rows {
		if others[f.RequestID] {
			t.Errorf("%s is the other tenant's and is listed to ten_aa", f.RequestID)
		}
	}
}
