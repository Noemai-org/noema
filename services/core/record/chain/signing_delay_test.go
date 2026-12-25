package chain_test

// SEC-24 step 8 (A2018; REQ-AUD-001, REQ-AUD-006; PERD §32.1, §47; design note §4.4): what a slow key service does to one tenant's Record append. Append takes the tenant's chain-head lock and signs inside the same
// transaction (the signature covers prev_hash and seq, which are known only under the lock), so with a key service the tenant's appends are serialised behind the service's latency. This test measures that
// against the in-process double with a latency injected, and logs the table. The latencies are SYNTHETIC probes, not proposals, and the numbers are of this sandbox (a loopback double, a local database), not of
// any provider or of production: they show the SHAPE (one over the latency per tenant; tenants independent), and the real figure is measured in the drill against the chosen provider (NOT RUN).

import (
	"context"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
	"github.com/Noemai-org/noema/services/core/platform/signer/managed"
)

type measureCreds struct{ id, secret string }

func (m measureCreds) Credentials(context.Context) (managed.Credentials, error) {
	return managed.Credentials{AccessKeyID: m.id, SecretAccessKey: m.secret}, nil
}

func appendOnce(t *testing.T, w *world, tenant string) time.Duration {
	t.Helper()
	start := clock.System{}.Now()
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
	return clock.System{}.Now().Sub(start)
}

func pct(d []time.Duration, percent int) time.Duration {
	s := append([]time.Duration(nil), d...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	return s[(len(s)-1)*percent/100]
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
		Creds:    measureCreds{svc.AccessKeyID(), svc.SecretAccessKey()}, Clock: clock.NewManual(time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)), HTTP: svc.Client()}, svc.URL())
	if err != nil {
		t.Fatal(err)
	}
	w.app.Signers["core-execution"] = serviceSigner{s: ms}

	var table []string
	table = append(table, fmt.Sprintf("%-10s %-22s %-22s %-30s %-30s", "latency", "1 tenant, 1 writer", "1 tenant, 4 writers", "2 tenants, 4 writers each", "sign latency per append p50/p99"))
	for _, lat := range []time.Duration{0, 10 * time.Millisecond, 25 * time.Millisecond, 50 * time.Millisecond} {
		svc.SetLatency(lat)
		// one writer, n appends
		var seq []time.Duration
		start := clock.System{}.Now()
		for i := 0; i < n; i++ {
			seq = append(seq, appendOnce(t, w, "ten_aa"))
		}
		one := clock.System{}.Now().Sub(start)

		run := func(tenants []string, writers int) (time.Duration, []time.Duration) {
			var wg sync.WaitGroup
			var mu sync.Mutex
			var all []time.Duration
			start := clock.System{}.Now()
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
			return clock.System{}.Now().Sub(start), all
		}
		svc.ResetPeakSigning()
		four, lat4 := run([]string{"ten_aa"}, 4)
		peakOne := svc.PeakSigning()
		svc.ResetPeakSigning()
		two, _ := run([]string{"ten_aa", "ten_bb"}, 4)
		peakTwo := svc.PeakSigning()
		table = append(table, fmt.Sprintf("%-10v %-22v %-22v %-30v %v / %v", lat, one.Round(time.Millisecond), four.Round(time.Millisecond), two.Round(time.Millisecond),
			pct(lat4, 50).Round(time.Millisecond), pct(lat4, 99).Round(time.Millisecond)))

		if lat > 0 {
			// the lock serialises one tenant: n*2 appends cannot finish faster than n*2 signing delays, however many writers.
			if min := time.Duration(n*2) * lat; four < min {
				t.Errorf("latency %v: 4 writers on one tenant finished %d appends in %v, faster than the %v the lock allows", lat, n*2, four, min)
			}
			// the lock serialises one tenant: with four writers on one tenant the service never has two of its signings in flight at once.
			if peakOne != 1 {
				t.Errorf("latency %v: four writers on one tenant had %d signings in flight at once; the tenant's lock allows one", lat, peakOne)
			}
			// tenants are independent: two tenants' signings overlap at the service, so one tenant's slow signing does not hold another's chain. This is counted at the service, not read from the wall clock
			// (a ratio of two run times flaked on a loaded runner: 2.3 s against 1.07 s at 50 ms, CI of 25 Dec 2026), so it holds on a slow machine as well as a quiet one.
			if lat >= 25*time.Millisecond && peakTwo < 2 {
				t.Errorf("latency %v: two tenants never had two signings in flight at once (peak %d): a tenant's slow signing slowed another's chain", lat, peakTwo)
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

// serviceSigner is the chain.Signer over a key-service Signer: the body is canonicalised, the domain tag of its schema_version is put in front (the record-event tag, or the v6 tag for major 6), and the
// service signs the bytes. It is the test's own copy of what execution/signing.ServiceSigner does for the composition; the chain package's tests do not import Execution (the import boundary).
type serviceSigner struct{ s signer.Signer }

func (a serviceSigner) SignRecordEvent(ctx context.Context, body map[string]any) (string, string, []byte, error) {
	jcs, err := crypto.CanonicalJSON(body)
	if err != nil {
		return "", "", nil, err
	}
	tag := "noema/record-event/v1\n"
	if v, _ := body["schema_version"].(string); strings.HasPrefix(v, "6.") {
		tag = "noema/record-event/v6\n"
	}
	sig, err := a.s.Sign(ctx, append([]byte(tag), jcs...))
	if err != nil {
		return "", "", nil, err
	}
	if _, err := hex.DecodeString(sig); err != nil {
		return "", "", nil, err
	}
	return a.s.KeyID(), sig, jcs, nil
}
