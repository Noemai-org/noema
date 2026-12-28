package anchor

// SYNTHETIC test doubles. The fake store models what SEC-14 proved of an S3 Object Lock bucket in COMPLIANCE mode: a put-only writer, a read-only
// verifier, versions kept for ever, no delete for anyone. It checks every SigV4 signature, so a wrongly signed request fails here.

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	testRegion   = "eu-west-1"
	testBucket   = "synthetic-anchor-bucket"
	writerID     = "SYNTHETICWRITER"
	writerSecret = "synthetic-writer-secret"
	readerID     = "SYNTHETICREADER"
	readerSecret = "synthetic-reader-secret"
	testTenant   = "ten_Aaaa1111"
)

type stored struct {
	key, version string
	body         []byte
}

type fakeS3 struct {
	srv *httptest.Server
	mu  sync.Mutex
	// objects are every version ever stored, in order.
	objects []stored
	// failPuts makes the next n puts answer 503.
	failPuts int
	// noVersion makes puts answer 200 without a version ID.
	noVersion bool
	pageSize  int
	puts      int
	denied    []string
}

func newFakeS3(t *testing.T) *fakeS3 {
	t.Helper()
	f := &fakeS3{pageSize: 2}
	f.srv = httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeS3) secretFor(id string) string {
	switch id {
	case writerID:
		return writerSecret
	case readerID:
		return readerSecret
	}
	return ""
}

func (f *fakeS3) handle(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	auth := r.Header.Get("Authorization")
	id := ""
	if i := strings.Index(auth, "Credential="); i >= 0 {
		id, _, _ = strings.Cut(auth[i+len("Credential="):], "/")
	}
	secret := f.secretFor(id)
	hdrs := map[string]string{"host": r.Host, "x-amz-content-sha256": r.Header.Get("x-amz-content-sha256"), "x-amz-date": r.Header.Get("x-amz-date")}
	query := map[string]string{}
	for k, v := range r.URL.Query() {
		query[k] = v[0]
	}
	want := signV4(r.Method, r.URL.Path, query, hdrs, r.Header.Get("x-amz-content-sha256"), id, secret, r.Header.Get("x-amz-date"), testRegion)
	if secret == "" || auth != want {
		f.denied = append(f.denied, "signature")
		http.Error(w, "<Error><Code>SignatureDoesNotMatch</Code></Error>", http.StatusForbidden)
		return
	}
	prefix := "/" + testBucket + "/"
	switch {
	case r.Method == http.MethodPut && id == writerID && strings.HasPrefix(r.URL.Path, prefix):
		f.puts++
		if f.failPuts > 0 {
			f.failPuts--
			http.Error(w, "<Error><Code>ServiceUnavailable</Code></Error>", http.StatusServiceUnavailable)
			return
		}
		v := fmt.Sprintf("v%d", len(f.objects)+1)
		f.objects = append(f.objects, stored{key: strings.TrimPrefix(r.URL.Path, prefix), version: v, body: body})
		if !f.noVersion {
			w.Header().Set("x-amz-version-id", v)
		}
		w.WriteHeader(http.StatusOK)
	case r.Method == http.MethodGet && id == readerID && r.URL.Path == "/"+testBucket && r.URL.Query().Has("versions"):
		f.list(w, r)
	case r.Method == http.MethodGet && id == readerID && strings.HasPrefix(r.URL.Path, prefix):
		key, vid := strings.TrimPrefix(r.URL.Path, prefix), r.URL.Query().Get("versionId")
		for _, o := range f.objects {
			if o.key == key && o.version == vid {
				_, _ = w.Write(o.body)
				return
			}
		}
		http.Error(w, "<Error><Code>NoSuchVersion</Code></Error>", http.StatusNotFound)
	default:
		// The writer cannot read or list, the verifier cannot write, nobody can delete.
		f.denied = append(f.denied, r.Method+" by "+id)
		http.Error(w, "<Error><Code>AccessDenied</Code></Error>", http.StatusForbidden)
	}
}

type listResult struct {
	XMLName             xml.Name      `xml:"ListVersionsResult"`
	IsTruncated         bool          `xml:"IsTruncated"`
	NextKeyMarker       string        `xml:"NextKeyMarker,omitempty"`
	NextVersionIDMarker string        `xml:"NextVersionIdMarker,omitempty"`
	Versions            []listVersion `xml:"Version"`
}

type listVersion struct {
	Key       string `xml:"Key"`
	VersionID string `xml:"VersionId"`
	IsLatest  bool   `xml:"IsLatest"`
}

func (f *fakeS3) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var all []stored
	for _, o := range f.objects {
		if strings.HasPrefix(o.key, q.Get("prefix")) {
			all = append(all, o)
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].key < all[j].key })
	start := 0
	if km := q.Get("key-marker"); km != "" {
		for i, o := range all {
			if o.key == km && o.version == q.Get("version-id-marker") {
				start = i + 1
			}
		}
	}
	end := start + f.pageSize
	res := listResult{}
	if end < len(all) {
		res.IsTruncated, res.NextKeyMarker, res.NextVersionIDMarker = true, all[end-1].key, all[end-1].version
	} else {
		end = len(all)
	}
	for _, o := range all[start:end] {
		res.Versions = append(res.Versions, listVersion{Key: o.key, VersionID: o.version, IsLatest: true})
	}
	out, _ := xml.Marshal(res)
	w.Header().Set("Content-Type", "application/xml")
	_, _ = w.Write(out)
}

func (f *fakeS3) client(t *testing.T, id, secret string, clk clock.Clock) *S3 {
	t.Helper()
	s, err := newS3At(S3Config{Region: testRegion, Bucket: testBucket, KeyID: id, Secret: secret, HTTP: f.srv.Client(), Clock: clk}, f.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (f *fakeS3) writer(t *testing.T, clk clock.Clock) *S3 {
	return f.client(t, writerID, writerSecret, clk)
}
func (f *fakeS3) reader(t *testing.T, clk clock.Clock) *S3 {
	return f.client(t, readerID, readerSecret, clk)
}

func (f *fakeS3) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.objects)
}

// The publisher's doubles.

type fakeHeads struct {
	heads map[string]Head
	err   error
}

func (h *fakeHeads) Tenants(context.Context) ([]string, error) {
	var ids []string
	for id := range h.heads {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids, h.err
}

func (h *fakeHeads) Head(_ context.Context, id string) (Head, bool, error) {
	if h.err != nil {
		return Head{}, false, h.err
	}
	hd, ok := h.heads[id]
	return hd, ok, nil
}

type fakeAlerts struct {
	missed []Missed
	err    error
}

func (a *fakeAlerts) AnchorMissed(_ context.Context, m Missed) error {
	a.missed = append(a.missed, m)
	return a.err
}

type fakeMetrics struct{ counts map[string]int }

func (m *fakeMetrics) Anchor(kind, result string) {
	if m.counts == nil {
		m.counts = map[string]int{}
	}
	m.counts[kind+"/"+result]++
}

type waits struct{ ds []time.Duration }

func (w *waits) wait(_ context.Context, d time.Duration) error {
	w.ds = append(w.ds, d)
	return nil
}

var testConfig = Config{Interval: time.Hour, Attempts: 4, AttemptTimeout: 5 * time.Second, Backoff: time.Second, MaxBackoff: 3 * time.Second}

func testStart() time.Time { return time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC) }

func hash(n int) string { return fmt.Sprintf("sha256:%064x", n) }

// chainRows builds a self-consistent chain of n events for the tenant with the real hash function.
func chainRows(t *testing.T, tenant string, n int, salt string) []chain.Row {
	t.Helper()
	var rows []chain.Row
	prev := chain.GenesisHash(tenant)
	for i := 1; i <= n; i++ {
		body := map[string]any{"seq": i, "tenant_id": tenant, "prev_hash": prev, "salt": salt}
		h, err := chain.Hash(prev, body)
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, chain.Row{Seq: int64(i), PrevHash: prev, Hash: h})
		prev = h
	}
	return rows
}

// tctx is a context with a deadline: every call in this package needs one.
func tctx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return c
}

// verifyRows checks that rows link from genesis, which is all a rewrite that recomputes its hashes keeps.
func verifyRows(rows []chain.Row) error {
	prev := ""
	for i, r := range rows {
		if i == 0 {
			prev = chain.GenesisHash(testTenant)
		}
		if r.PrevHash != prev || r.Seq != int64(i+1) {
			return fmt.Errorf("row %d does not link", i+1)
		}
		prev = r.Hash
	}
	return nil
}
