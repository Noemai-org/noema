package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/evidence/caseread"
	"github.com/Noemai-org/noema/services/core/evidence/injection"
	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/evidence/standinsource"
	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// eaPack is a SYNTHETIC pack with the three evidence sources the settings name.
const eaPack = `{"evidence_sources":[
 {"source_id":"acme.src.primary","freshness_sla_seconds":300,"authoritative_for":["primary_posted"],"corroborating_for":[],"sensitivity":"S3_financial_pii"},
 {"source_id":"acme.src.switch","freshness_sla_seconds":60,"authoritative_for":[],"corroborating_for":["switch_result"],"sensitivity":"S2_operational"},
 {"source_id":"acme.src.destination","freshness_sla_seconds":120,"authoritative_for":[],"corroborating_for":[],"sensitivity":"S2_operational"},
 {"source_id":"acme.src.final","freshness_sla_seconds":120,"authoritative_for":["final_state"],"corroborating_for":[],"sensitivity":"S2_operational"},
 {"source_id":"acme.src.case","freshness_sla_seconds":60,"authoritative_for":["case_status"],"corroborating_for":[],"sensitivity":"S2_operational"}]}`

// eaCases builds the case adapter's client through its own settings (SYNTHETIC token file, nothing dialled).
func eaCases(t *testing.T) caseread.Lists {
	t.Helper()
	tok := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tok, []byte("synthetic-case-read-token\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	set := map[string]string{caseread.EnvURL: "http://127.0.0.1:1", caseread.EnvReadTokenFile: tok}
	c, gaps, err := caseread.Client(func(n string) string { return set[n] })
	if err != nil || c == nil || len(gaps) != 0 {
		t.Fatalf("client %v, gaps %v, err %v", c, gaps, err)
	}
	return c
}

// eaSigner loads a SYNTHETIC core-trust ring from a temporary key directory.
func eaSigner(t *testing.T) chain.Signer {
	t.Helper()
	keys := t.TempDir()
	writeKey(t, keys, "core-trust.ed25519.1.key", aSeed, 0o400)
	ring, err := signing.LoadRing(trustRecordIdentity, keys, signing.Options{MaxActive: 2})
	if err != nil {
		t.Fatal(err)
	}
	return ring
}

// eaSource builds the stand-in source through its own settings (SYNTHETIC token and key files, nothing dialled): cmd/core never imports adapters (A949).
func eaSource(t *testing.T) *standinsource.Source {
	t.Helper()
	dir := t.TempDir()
	tok, key := filepath.Join(dir, "token"), filepath.Join(dir, "key")
	for f, body := range map[string]string{tok: "synthetic-runtime-token\n", key: "synthetic-principal-key\n"} {
		if err := os.WriteFile(f, []byte(body), 0o400); err != nil {
			t.Fatal(err)
		}
	}
	set := map[string]string{standinsource.EnvURL: "http://127.0.0.1:1", standinsource.EnvTenantID: "ten_aa", standinsource.EnvRuntimeTokenFile: tok, standinsource.EnvPrincipalKeyFile: key}
	src, gaps, err := standinsource.Build(func(n string) string { return set[n] }, func() time.Time { return time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC) })
	if err != nil || src == nil || len(gaps) != 0 {
		t.Fatalf("source %v, gaps %v, err %v", src, gaps, err)
	}
	return src
}

type eaClassifier struct{}

func (eaClassifier) Classify(context.Context, string, []layer.Item) (readseal.Classified, error) {
	return readseal.Classified{}, nil
}

// eaPool is a lazy pool: nothing is dialled until a query runs, so a test builds the adapter without a database.
func eaPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	p, err := pgxpool.New(context.Background(), "postgres://synthetic@127.0.0.1:1/db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

func eaIn(t *testing.T) evidenceAdapterIn {
	t.Helper()
	clk := clock.NewManual(time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC))
	return evidenceAdapterIn{
		Settings: &evidenceAdapterSettings{TransactionSlot: "subject_resource", ResourceKind: "acme.thing", PrimarySource: "acme.src.primary", SwitchSource: "acme.src.switch", DestinationSource: "acme.src.destination",
			FinalitySource: "acme.src.final", CaseSource: "acme.src.case", ComplaintSource: "acme.src.case", CaseKind: "acme.case", ComplaintKind: "acme.complaint", MaxListBytes: 65536},
		Cases:    eaCases(t),
		Source:   eaSource(t),
		Pack:     []byte(eaPack),
		Clock:    clk,
		IDs:      ids.New(clk, nil),
		Trust:    map[string]*pgxpool.Pool{"ten_aa": eaPool(t)},
		Evidence: tenantInjectionRecorder{"ten_aa": &injection.RecordRecorder{Pool: eaPool(t), Appender: &chain.Appender{Clock: clk, IDs: ids.New(clk, nil)}, Timeout: time.Second}},
		Signer:   eaSigner(t), Classifier: eaClassifier{},
		DBTimeout: time.Second, ReadTimeout: time.Second, SealTimeout: time.Second, RecordTimeout: time.Second,
	}
}

// A1000, A1022 (REQ-CTX-004; INV-12): with every part the stand-in's tenant has an adapter and no other tenant has one.
func TestTheEvidenceAdapterIsBuiltForTheStandInTenantOnly(t *testing.T) {
	in := eaIn(t)
	router, gaps := buildEvidenceAdapters(in)
	if len(gaps) != 0 || router == nil {
		t.Fatalf("router %v, gaps %v; want the router and no gap", router, gaps)
	}
	if router["ten_aa"] == nil {
		t.Error("the stand-in's tenant has no adapter")
	}
	if len(router) != 1 {
		t.Errorf("the router has %d tenants; want 1 (INV-12)", len(router))
	}
}

// Each absent part is named by the setting that would supply it, in fixed text, and nothing is built.
func TestEachAbsentPartOfTheEvidenceAdapterIsNamedBySetting(t *testing.T) {
	for name, tc := range map[string]struct {
		cut  func(*evidenceAdapterIn)
		want string
	}{
		"the stand-in":       {func(in *evidenceAdapterIn) { in.Source = nil }, standinsource.EnvURL},
		"the case read":      {func(in *evidenceAdapterIn) { in.Cases = nil }, caseread.EnvReadTokenFile},
		"the pack":           {func(in *evidenceAdapterIn) { in.Pack = nil }, EnvPackManifest},
		"the Trust ring":     {func(in *evidenceAdapterIn) { in.Signer = nil }, EnvTrustKeyDir},
		"the Reconciler":     {func(in *evidenceAdapterIn) { in.Classifier = nil }, EnvPackManifest},
		"the Trust login":    {func(in *evidenceAdapterIn) { in.Trust = nil }, EnvTrustDSNDir},
		"the evidence login": {func(in *evidenceAdapterIn) { in.Evidence = nil }, EnvEvidenceDSNDir},
		"the read bound":     {func(in *evidenceAdapterIn) { in.ReadTimeout = 0 }, EnvReadTimeoutMS},
		"the trust db bound": {func(in *evidenceAdapterIn) { in.DBTimeout = 0 }, EnvTrustDBTimeout},
		"the seal bound":     {func(in *evidenceAdapterIn) { in.SealTimeout = 0 }, EnvSealTimeoutMS},
		"the record bound":   {func(in *evidenceAdapterIn) { in.RecordTimeout = 0 }, EnvEvidenceRecordTimeout},
	} {
		t.Run(name, func(t *testing.T) {
			in := eaIn(t)
			tc.cut(&in)
			router, gaps := buildEvidenceAdapters(in)
			if router != nil || !slices.Contains(gaps, tc.want) {
				t.Errorf("router %v, gaps %v; want no router and %s named", router, gaps, tc.want)
			}
		})
	}
}

func TestWithNoAdapterSettingsThereIsNoRouterAndNoGapHere(t *testing.T) {
	in := eaIn(t)
	in.Settings = nil
	if router, gaps := buildEvidenceAdapters(in); router != nil || len(gaps) != 0 {
		t.Errorf("router %v, gaps %v; want neither (the settings gap is named by A1000)", router, gaps)
	}
}
