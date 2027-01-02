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
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/derive"
	"github.com/Noemai-org/noema/services/core/console/read"
)

// controlWorld is the browser harness's control port over a migrated database where the dashboard's set is planted too, as the browser specs find it.
func controlWorld(t *testing.T) (*world, *seeds, string) {
	t.Helper()
	w := newWorld(t)
	w.startOps(t)
	s := w.seeds(t)
	core := w.startCore(t, s)
	plantDashboardSet(t, w, s)
	port := freePort(t)
	releasePort(port)
	control(t, w, s, port, core)
	return w, s, "http://127.0.0.1:" + strconv.Itoa(port)
}

func post(t *testing.T, url string) (int, string) {
	t.Helper()
	for i := 0; i < 50; i++ { // the control port is served from a goroutine: wait until it accepts, then ask once (a seed that fails must fail once, not be asked again)
		c, err := net.DialTimeout("tcp", strings.TrimPrefix(strings.SplitN(url, "/", 4)[2], ""), time.Second)
		if err == nil {
			_ = c.Close()
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	res, err := http.Post(url, "", nil)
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

// The attacks on the fix (REQ-TRU-017, REQ-SEC-004; INV-04, AGENT-21): an approved action with no verdict on the Record is never `Verified`, only one with an ACHIEVED verdict is, an unknown verdict says so; the
// two overloads of console_approvals_t (the page's five arguments, the analytics' three) both answer the console login and neither is ambiguous for the other's call. The other tenant's login reads none of it: the test above.
func TestApprovedWithNoVerdictIsNeverVerifiedAndBothOverloadsAnswer(t *testing.T) {
	w, _, ctl := controlWorld(t)
	ids := map[string]string{}
	for _, state := range []string{"answered", "verified", "unknown"} {
		code, body := post(t, ctl+"/seed-approval?state="+state)
		if code != http.StatusOK {
			t.Fatalf("seed-approval?state=%s: %d %s", state, code, body)
		}
		var got struct{ Request string }
		if err := json.Unmarshal([]byte(body), &got); err != nil || got.Request == "" {
			t.Fatalf("the seed answered %q", body)
		}
		ids[state] = got.Request
	}
	src, err := read.New(w.pool, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	for state, want := range map[string]derive.ApprovalState{"answered": derive.CheckingAgain, "verified": derive.Verified, "unknown": derive.AwaitingDecision /* a verdict on the Record of a request nobody answered never makes it look decided */} {
		f, _, found, err := src.Approval(context.Background(), ids[state])
		if err != nil || !found {
			t.Fatalf("%s: %v found=%v", state, err, found)
		}
		if got := derive.ApprovalOf(f); got != want {
			t.Errorf("an approval seeded %q reads %q, want %q (verdict %q)", state, got, want, f.Verdict)
		}
	}
	ctx := context.Background()
	var n5, n3 int
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM console_approvals_t('ALL', NULL, NULL, NULL, 100)`).Scan(&n5); err != nil {
		t.Fatalf("the five-argument overload: %v", err)
	}
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM console_approvals_t(now() - interval '400 days', now() + interval '1 day', now())`).Scan(&n3); err != nil {
		t.Fatalf("the three-argument overload: %v", err)
	}
	if n5 < 3 || n3 < 3 {
		t.Errorf("both overloads should list the tenant's approvals, got %d and %d", n5, n3)
	}
}

// The System health seeds of the control port work on the database the dashboard's set is planted in (the stack's own order): a connector, an expired one, a failover of the Record and an acknowledged write.
func TestHealthSeedsOfTheControlPortAreSeedable(t *testing.T) {
	_, _, ctl := controlWorld(t)
	for _, q := range []string{"what=connector", "what=connector&state=expired", "what=failover", "what=acknowledged"} {
		if code, body := post(t, ctl+"/health-seed?"+q); code != http.StatusOK {
			t.Errorf("health-seed?%s: %d %s", q, code, body)
		}
	}
}
