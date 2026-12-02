package anchor

// REQ-AUD-007 (put-only writer, separate read-only verifier), SEC-14 §10 items 2 to 4. SYNTHETIC credentials.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// TestSigV4MatchesAWSsPublishedExample reproduces the signature of AWS's documented example "GET Object with a Range header".
func TestSigV4MatchesAWSsPublishedExample(t *testing.T) {
	empty := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	got := signV4("GET", "/test.txt", nil, map[string]string{
		"host": "examplebucket.s3.amazonaws.com", "range": "bytes=0-9", "x-amz-content-sha256": empty, "x-amz-date": "20130524T000000Z",
	}, empty, "AKIAIOSFODNN7EXAMPLE", "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY", "20130524T000000Z", "us-east-1")
	if !strings.HasSuffix(got, "Signature=f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41") {
		t.Fatalf("signature %s", got)
	}
	if !strings.Contains(got, "Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request") {
		t.Fatalf("scope %s", got)
	}
}

func TestNewS3DerivesTheEndpointAndRefusesBadNames(t *testing.T) {
	good := S3Config{Region: "eu-west-1", Bucket: "noema-anchors", KeyID: "K", Secret: "S", Clock: clock.System{}}
	if _, err := NewS3(good); err != nil {
		t.Fatalf("a good configuration is refused: %v", err)
	}
	for name, mut := range map[string]func(*S3Config){
		"region with a dot": func(c *S3Config) { c.Region = "evil.example.com/x" },
		"region empty":      func(c *S3Config) { c.Region = "" },
		"bucket with slash": func(c *S3Config) { c.Bucket = "a/b" },
		"bucket upper":      func(c *S3Config) { c.Bucket = "Bucket" },
		"bucket short":      func(c *S3Config) { c.Bucket = "ab" },
		"no key id":         func(c *S3Config) { c.KeyID = "" },
		"no secret":         func(c *S3Config) { c.Secret = "" },
		"no clock":          func(c *S3Config) { c.Clock = nil },
	} {
		t.Run(name, func(t *testing.T) {
			c := good
			mut(&c)
			if _, err := NewS3(c); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

func TestPutReturnsTheVersionAndTheObjectIsSigned(t *testing.T) {
	f := newFakeS3(t)
	w := f.writer(t, clock.NewManual(testStart()))
	rc, err := w.Put(tctx(t), "anchors/v1/x.json", []byte(`{"a":1}`))
	if err != nil || rc.VersionID != "v1" {
		t.Fatalf("put: %v %+v", err, rc)
	}
	if f.count() != 1 {
		t.Fatalf("stored %d", f.count())
	}
}

func TestPutWithAWrongSecretIsRefused(t *testing.T) {
	f := newFakeS3(t)
	w := f.client(t, writerID, "not-the-secret", clock.NewManual(testStart()))
	if _, err := w.Put(tctx(t), "k.json", []byte("{}")); err == nil || f.count() != 0 {
		t.Fatalf("a wrongly signed put was accepted: %v", err)
	}
}

func TestPutWithoutAVersionIDIsAnError(t *testing.T) {
	f := newFakeS3(t)
	f.noVersion = true
	w := f.writer(t, clock.NewManual(testStart()))
	if _, err := w.Put(tctx(t), "k.json", []byte("{}")); err == nil {
		t.Fatal("an anchor that cannot be addressed by version was reported as stored")
	}
}

func TestPutServerErrorIsAnErrorWithoutTheBody(t *testing.T) {
	f := newFakeS3(t)
	f.failPuts = 1
	w := f.writer(t, clock.NewManual(testStart()))
	_, err := w.Put(tctx(t), "k.json", []byte("{}"))
	if err == nil || strings.Contains(err.Error(), "ServiceUnavailable") || !strings.Contains(err.Error(), "503") {
		t.Fatalf("error %v", err)
	}
}

func TestWriterCannotReadOrListAndVerifierCannotWrite(t *testing.T) {
	f := newFakeS3(t)
	clk := clock.NewManual(testStart())
	if _, err := f.writer(t, clk).Put(tctx(t), "anchors/v1/a.json", []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.writer(t, clk).List(tctx(t), "anchors/"); err == nil {
		t.Fatal("the put-only writer listed the store")
	}
	if _, err := f.writer(t, clk).Get(tctx(t), "anchors/v1/a.json", "v1"); err == nil {
		t.Fatal("the put-only writer read the store")
	}
	if _, err := f.reader(t, clk).Put(tctx(t), "anchors/v1/b.json", []byte("{}")); err == nil || f.count() != 1 {
		t.Fatal("the read-only verifier wrote to the store")
	}
}

func TestListFollowsEveryPageAndGetReadsAVersion(t *testing.T) {
	f := newFakeS3(t)
	clk := clock.NewManual(testStart())
	w := f.writer(t, clk)
	for _, k := range []string{"anchors/v1/a.json", "anchors/v1/b.json", "anchors/v1/c.json", "anchors/v1/c.json", "anchors/v1/d.json", "other/e.json"} {
		if _, err := w.Put(tctx(t), k, []byte(k)); err != nil {
			t.Fatal(err)
		}
	}
	r := f.reader(t, clk)
	got, err := r.List(tctx(t), "anchors/v1/")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 {
		t.Fatalf("listed %d versions, want 5 (c.json twice): %+v", len(got), got)
	}
	body, err := r.Get(tctx(t), got[0].Key, got[0].VersionID)
	if err != nil || string(body) != "anchors/v1/a.json" {
		t.Fatalf("get: %v %q", err, body)
	}
	if _, err := r.Get(tctx(t), "anchors/v1/a.json", "v999"); err == nil {
		t.Fatal("a missing version was read")
	}
}

func TestEveryCallHasATimeout(t *testing.T) {
	f := newFakeS3(t)
	w := f.writer(t, clock.NewManual(testStart()))
	ctx, cancel := context.WithTimeout(tctx(t), time.Nanosecond)
	defer cancel()
	time.Sleep(time.Millisecond)
	if _, err := w.Put(ctx, "k.json", []byte("{}")); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("an expired context was not honoured: %v", err)
	}
	if _, err := w.Put(context.Background(), "k.json", []byte("{}")); err == nil || !strings.Contains(err.Error(), "deadline") {
		t.Fatalf("a context with no deadline was accepted: %v", err)
	}
}

// A redirect is never followed: the signed request, and so the credential's signature, goes to the one host derived from the region.
func TestARedirectIsNotFollowed(t *testing.T) {
	var hit bool
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit = true }))
	defer other.Close()
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer redirector.Close()
	s, err := newS3At(S3Config{Region: testRegion, Bucket: testBucket, KeyID: writerID, Secret: writerSecret, Clock: clock.NewManual(testStart())}, redirector.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put(tctx(t), "k.json", []byte("{}")); err == nil || hit {
		t.Fatalf("a redirect was followed or accepted: err %v, other host hit %v", err, hit)
	}
}
