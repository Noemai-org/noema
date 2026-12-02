package anchor

// REQ-AUD-007, SEC-14 P1 to P5: the publisher and the checker against the real AWS test bucket (S3 Object Lock, COMPLIANCE). It runs only when the six
// ANCHOR_* variables are set, which is the case in the `anchor-store` Environment (main only, Founder as required reviewer) and nowhere else.
// Everything written is SYNTHETIC and carries a tenant ID made for the run; the bucket's lock keeps it, as designed.

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

func awsEnv(t *testing.T) (region, bucket, wid, wsec, rid, rsec string) {
	t.Helper()
	names := []string{"ANCHOR_REGION", "ANCHOR_BUCKET", "ANCHOR_WRITER_KEY_ID", "ANCHOR_WRITER_SECRET", "ANCHOR_VERIFIER_KEY_ID", "ANCHOR_VERIFIER_SECRET"}
	vals := make([]string, len(names))
	for i, n := range names {
		if vals[i] = os.Getenv(n); vals[i] == "" {
			t.Skipf("%s is not set: the AWS test bucket check runs in the anchor-store Environment only", n)
		}
	}
	return vals[0], vals[1], vals[2], vals[3], vals[4], vals[5]
}

func TestAWSTestBucketRoundTripAndRewriteDetection(t *testing.T) {
	region, bucket, wid, wsec, rid, rsec := awsEnv(t)
	clk := clock.System{}
	w, err := NewS3(S3Config{Region: region, Bucket: bucket, KeyID: wid, Secret: wsec, Clock: clk})
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewS3(S3Config{Region: region, Bucket: bucket, KeyID: rid, Secret: rsec, Clock: clk})
	if err != nil {
		t.Fatal(err)
	}
	tenant := fmt.Sprintf("ten_Rec07%d", time.Now().Unix())
	rows := chainRows(t, tenant, 6, "")
	heads := &fakeHeads{heads: map[string]Head{tenant: {Seq: 6, Hash: rows[5].Hash}}}
	p := &Publisher{Heads: heads, Store: w, Clock: clk, Alerts: &fakeAlerts{}, Metrics: &fakeMetrics{}, Config: testConfig, Wait: Sleep}

	got, err := p.Publish(tctx(t), tenant, KindRunBoundary, "run-rec07")
	if err != nil || got.VersionID == "" {
		t.Fatalf("publish to the AWS test bucket: %v %+v", err, got)
	}
	// P3: the put-only writer reads and lists nothing.
	if _, err := w.List(tctx(t), TenantPrefix(tenant)); err == nil {
		t.Fatal("the put-only writer listed the bucket")
	}
	if _, err := w.Get(tctx(t), got.Key, got.VersionID); err == nil {
		t.Fatal("the put-only writer read an anchor")
	}
	// P4: the verifier, with its own credential, finds the anchor and the live chain matches it.
	res, err := (Checker{Reader: r}).Check(tctx(t), tenant, rows)
	if err != nil || res.Anchors != 1 || len(res.Findings) != 0 {
		t.Fatalf("check the live chain: %v %+v", err, res)
	}
	// A rewrite that is consistent in itself is found against the anchor.
	res, err = (Checker{Reader: r}).Check(tctx(t), tenant, chainRows(t, tenant, 6, "rewritten"))
	if err != nil || len(res.Findings) != 1 || res.Findings[0].Kind != FindingMismatch || res.Findings[0].VersionID != got.VersionID {
		t.Fatalf("check a rewritten chain: %v %+v", err, res)
	}
	// The verifier cannot write.
	if _, err := r.Put(tctx(t), got.Key, []byte("{}")); err == nil {
		t.Fatal("the read-only verifier wrote to the bucket")
	}
}
