package chain_test

// SEC-24 step 8 (A2018; REQ-AUD-001, REQ-AUD-006; PERD §32.1, §47; design note §4.4): what a slow key service does to one tenant's Record append. Append takes the tenant's chain-head lock and signs inside the same
// transaction (the signature covers prev_hash and seq, which are known only under the lock), so with a key service the tenant's appends are serialised behind the service's latency. This test measures that
// against the in-process double with a latency injected, and logs the table. The latencies are SYNTHETIC probes, not proposals, and the numbers are of this sandbox (a loopback double, a local database), not of
// any provider or of production: they show the SHAPE (one over the latency per tenant; tenants independent), and the real figure is measured in the drill against the chosen provider (NOT RUN).

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
	"github.com/Noemai-org/noema/services/core/platform/signer/managed"
)

type measureCreds struct{ id, secret string }

func (m measureCreds) Credentials(context.Context) (managed.Credentials, error) {
	return managed.Credentials{AccessKeyID: m.id, SecretAccessKey: m.secret}, nil
}

func appendOnce(t *testing.T, w *world, tenant string) time.Duration {
	t.Helper()
	start := time.Now()
	tx, err := w.writer(t, tenant, "core-execution").Begin(ctx(t))
	if err != nil {
		t.Error(err)
		return 0
	}
	if _, err := w.app.Append(ctx(t), tx, event(tenant, int(start.UnixNano()%9000))); err != nil {
		_ = tx.Rollback(ctx(t))
		t.Error(err)
		return 0
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Error(err)
	}
	return time.Since(start)
}

func pct(d []time.Duration, p float64) time.Duration {
	s := append([]time.Duration(nil), d...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	return s[int(float64(len(s)-1)*p)]
}

func TestASlowKeyServiceSerialisesOneTenantsAppendsAndNotAnotherTenants(t *testing.T) {
	const ref = "<provider-key-reference-chain-2>"
	const n = 8
	w := newWorld(t, "ten_aa", "ten_bb")
	svc := keyservicetest.New(t, "delay", ref)
	if _, err := w.admin.Exec(ctx(t), `SELECT key_register($1, 2, $2)`, "core-execution", []byte(svc.Public(ref))); err != nil {
		t.Fatal(err)
	}
	ms, err := managed.NewForTest(managed.Config{KeyID: "core-execution.ed25519.2", ProviderKey: ref, Public: svc.Public(ref), Region: "eu-west-1",
		Settings: managed.Settings{Label: "SYNTHETIC", CallTimeout: 5 * time.Second, Attempts: 1, Backoff: time.Millisecond, MaxMessageBytes: 4096, CredentialMaxAge: time.Minute},
		Creds:    measureCreds{svc.AccessKeyID(), svc.SecretAccessKey()}, Clock: clock.NewManual(time.Now()), HTTP: svc.Client()}, svc.URL())
	if err != nil {
		t.Fatal(err)
	}
	w.app.Signers["core-execution"] = signing.ServiceSigner{S: ms}

	var table []string
	table = append(table, fmt.Sprintf("%-10s %-22s %-22s %-30s %-30s", "latency", "1 tenant, 1 writer", "1 tenant, 4 writers", "2 tenants, 4 writers each", "sign latency per append p50/p99"))
	for _, lat := range []time.Duration{0, 10 * time.Millisecond, 25 * time.Millisecond, 50 * time.Millisecond} {
		svc.SetLatency(lat)
		// one writer, n appends
		var seq []time.Duration
		start := time.Now()
		for i := 0; i < n; i++ {
			seq = append(seq, appendOnce(t, w, "ten_aa"))
		}
		one := time.Since(start)

		run := func(tenants []string, writers int) (time.Duration, []time.Duration) {
			var wg sync.WaitGroup
			var mu sync.Mutex
			var all []time.Duration
			start := time.Now()
			for _, tn := range tenants {
				for k := 0; k < writers; k++ {
					wg.Add(1)
					go func(tn string) {
						defer wg.Done()
						for i := 0; i < n/writers*2; i++ {
							d := appendOnce(t, w, tn)
							mu.Lock()
							all = append(all, d)
							mu.Unlock()
						}
					}(tn)
				}
			}
			wg.Wait()
			return time.Since(start), all
		}
		four, lat4 := run([]string{"ten_aa"}, 4)
		two, _ := run([]string{"ten_aa", "ten_bb"}, 4)
		table = append(table, fmt.Sprintf("%-10v %-22v %-22v %-30v %v / %v", lat, one.Round(time.Millisecond), four.Round(time.Millisecond), two.Round(time.Millisecond),
			pct(lat4, .5).Round(time.Millisecond), pct(lat4, .99).Round(time.Millisecond)))

		if lat > 0 {
			// the lock serialises one tenant: n*2 appends cannot finish faster than n*2 signing delays, however many writers.
			if min := time.Duration(n*2) * lat; four < min {
				t.Errorf("latency %v: 4 writers on one tenant finished %d appends in %v, faster than the %v the lock allows", lat, n*2, four, min)
			}
			// tenants are independent: two tenants doing the same work do not take twice as long.
			if lat >= 25*time.Millisecond && two > time.Duration(float64(four)*1.7) {
				t.Errorf("latency %v: two tenants took %v against %v for one: a tenant's slow signing slowed another's chain", lat, two, four)
			}
		}
	}
	t.Logf("MEASURED (sandbox, loopback double; SYNTHETIC latencies; NOT a provider's figure). Appends per cell: %d, %d and %d; the last column is the 4-writer, one-tenant run:\n%s", n, n*2, n*4, joinLines(table))
}

func joinLines(s []string) string {
	out := ""
	for _, l := range s {
		out += l + "\n"
	}
	return out
}
