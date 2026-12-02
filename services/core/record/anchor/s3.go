package anchor

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// maxListPages bounds ListObjectVersions; a store that never stops paging is an error, not a loop.
const maxListPages = 10000

// Response size limits. An anchor document is a few hundred bytes.
const (
	maxObjectBytes = 64 << 10
	maxListBytes   = 8 << 20
	maxErrorBytes  = 4 << 10
)

var (
	regionRe = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-[0-9]$`)
	bucketRe = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
)

// S3Config configures one S3 identity: the put-only writer or the read-only verifier. Its credentials are SYNTHETIC in every test.
type S3Config struct {
	Region string
	Bucket string
	KeyID  string
	Secret string
	HTTP   *http.Client
	Clock  clock.Clock
}

// S3 talks plain S3 with SigV4, standard library only (SEC-14 §10 item 4). The endpoint is derived from the region and nothing else, the bucket is
// addressed path-style, and a redirect is never followed, so a credential cannot be sent to another host.
type S3 struct {
	cfg    S3Config
	base   *url.URL
	client *http.Client
}

// NewS3 builds a client for https://s3.<region>.amazonaws.com.
func NewS3(c S3Config) (*S3, error) {
	if !regionRe.MatchString(c.Region) {
		return nil, errors.New(errPrefix + "the region is not an AWS region name")
	}
	return newS3At(c, "https://s3."+c.Region+".amazonaws.com")
}

// newS3At is NewS3 for a given endpoint (path-style, any scheme). It is not exported: no caller outside this package's tests names an endpoint.
func newS3At(c S3Config, endpoint string) (*S3, error) {
	switch {
	case !bucketRe.MatchString(c.Bucket) || strings.Contains(c.Bucket, ".."):
		return nil, errors.New(errPrefix + "the bucket is not a valid bucket name")
	case c.KeyID == "" || c.Secret == "":
		return nil, errors.New(errPrefix + "the store credential is not set")
	case c.Clock == nil:
		return nil, errors.New(errPrefix + "the store client needs a clock")
	}
	base, err := url.Parse(endpoint)
	if err != nil || base.Host == "" {
		return nil, errors.New(errPrefix + "the endpoint is not a URL")
	}
	hc := &http.Client{}
	if c.HTTP != nil {
		copied := *c.HTTP
		hc = &copied
	}
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &S3{cfg: c, base: base, client: hc}, nil
}

// Put stores body at key and returns its version ID. A store that does not return one has not given an address a verifier can use, so it is an error.
func (s *S3) Put(ctx context.Context, key string, body []byte) (Receipt, error) {
	resp, _, err := s.do(ctx, http.MethodPut, "/"+s.cfg.Bucket+"/"+key, nil, body, maxErrorBytes)
	if err != nil {
		return Receipt{}, fmt.Errorf("%sput: %w", errPrefix, err)
	}
	if resp.StatusCode != http.StatusOK {
		return Receipt{}, fmt.Errorf("%sput: the store answered status %d", errPrefix, resp.StatusCode)
	}
	vid := resp.Header.Get("x-amz-version-id")
	if vid == "" {
		return Receipt{}, errors.New(errPrefix + "put: the store gave no version ID")
	}
	return Receipt{VersionID: vid}, nil
}

type versionsPage struct {
	IsTruncated         bool           `xml:"IsTruncated"`
	NextKeyMarker       string         `xml:"NextKeyMarker"`
	NextVersionIDMarker string         `xml:"NextVersionIdMarker"`
	Versions            []versionEntry `xml:"Version"`
}

type versionEntry struct {
	Key       string `xml:"Key"`
	VersionID string `xml:"VersionId"`
}

// List lists every version under prefix with ListObjectVersions, never the default listing, following the pagination.
func (s *S3) List(ctx context.Context, prefix string) ([]Version, error) {
	var out []Version
	keyMarker, versionMarker := "", ""
	for page := 0; page < maxListPages; page++ {
		q := map[string]string{"versions": "", "prefix": prefix}
		if keyMarker != "" {
			q["key-marker"], q["version-id-marker"] = keyMarker, versionMarker
		}
		resp, data, err := s.do(ctx, http.MethodGet, "/"+s.cfg.Bucket, q, nil, maxListBytes)
		if err != nil {
			return nil, fmt.Errorf("%slist: %w", errPrefix, err)
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%slist: the store answered status %d", errPrefix, resp.StatusCode)
		}
		var res versionsPage
		if err := xml.Unmarshal(data, &res); err != nil {
			return nil, fmt.Errorf("%slist: the answer is not a version listing", errPrefix)
		}
		for _, v := range res.Versions {
			out = append(out, Version{Key: v.Key, VersionID: v.VersionID})
		}
		if !res.IsTruncated {
			return out, nil
		}
		if res.NextKeyMarker == "" {
			return nil, errors.New(errPrefix + "list: a truncated listing gave no marker")
		}
		keyMarker, versionMarker = res.NextKeyMarker, res.NextVersionIDMarker
	}
	return nil, errors.New(errPrefix + "list: too many pages")
}

// Get reads one version.
func (s *S3) Get(ctx context.Context, key, versionID string) ([]byte, error) {
	resp, data, err := s.do(ctx, http.MethodGet, "/"+s.cfg.Bucket+"/"+key, map[string]string{"versionId": versionID}, nil, maxObjectBytes)
	if err != nil {
		return nil, fmt.Errorf("%sget: %w", errPrefix, err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%sget: the store answered status %d", errPrefix, resp.StatusCode)
	}
	return data, nil
}

// do sends one signed request and reads at most limit bytes of the answer. The caller needs a deadline.
func (s *S3) do(ctx context.Context, method, path string, query map[string]string, body []byte, limit int64) (*http.Response, []byte, error) {
	if _, ok := ctx.Deadline(); !ok {
		return nil, nil, errors.New("the context needs a deadline")
	}
	sum := sha256.Sum256(body)
	payloadHash := hex.EncodeToString(sum[:])
	amzDate := s.cfg.Clock.Now().UTC().Format("20060102T150405Z")
	hdrs := map[string]string{"host": s.base.Host, "x-amz-content-sha256": payloadHash, "x-amz-date": amzDate}
	auth := signV4(method, path, query, hdrs, payloadHash, s.cfg.KeyID, s.cfg.Secret, amzDate, s.cfg.Region)
	target := *s.base
	target.Path = path
	target.RawPath = uriEncode(path, true)
	target.RawQuery = canonicalQuery(query)
	req, err := http.NewRequestWithContext(ctx, method, target.String(), bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("x-amz-content-sha256", payloadHash)
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("Authorization", auth)
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, nil, err
	}
	if int64(len(data)) > limit {
		return nil, nil, errors.New("the answer is larger than the limit")
	}
	return resp, data, nil
}

// uriEncode percent-encodes s as SigV4 requires: every byte except the unreserved set, and "/" when keepSlash.
func uriEncode(s string, keepSlash bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-', c == '_', c == '.', c == '~', c == '/' && keepSlash:
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// canonicalQuery is the query in SigV4's canonical form: names sorted, names and values encoded.
func canonicalQuery(query map[string]string) string {
	keys := make([]string, 0, len(query))
	for k := range query {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, uriEncode(k, false)+"="+uriEncode(query[k], false))
	}
	return strings.Join(parts, "&")
}

func hmacSHA256(key []byte, msg string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(msg))
	return m.Sum(nil)
}

// signV4 returns the Authorization header value of an AWS Signature Version 4 request for S3. headers are the headers to sign, names in lower case.
func signV4(method, path string, query, headers map[string]string, payloadHash, keyID, secret, amzDate, region string) string {
	date := amzDate[:8]
	names := make([]string, 0, len(headers))
	for n := range headers {
		names = append(names, n)
	}
	sort.Strings(names)
	var canonHeaders strings.Builder
	for _, n := range names {
		canonHeaders.WriteString(n + ":" + strings.Join(strings.Fields(headers[n]), " ") + "\n")
	}
	signed := strings.Join(names, ";")
	canonical := strings.Join([]string{method, uriEncode(path, true), canonicalQuery(query), canonHeaders.String(), signed, payloadHash}, "\n")
	scope := date + "/" + region + "/s3/aws4_request"
	canonSum := sha256.Sum256([]byte(canonical))
	toSign := strings.Join([]string{"AWS4-HMAC-SHA256", amzDate, scope, hex.EncodeToString(canonSum[:])}, "\n")
	k := hmacSHA256(hmacSHA256(hmacSHA256(hmacSHA256([]byte("AWS4"+secret), date), region), "s3"), "aws4_request")
	sig := hex.EncodeToString(hmacSHA256(k, toSign))
	return "AWS4-HMAC-SHA256 Credential=" + keyID + "/" + scope + ", SignedHeaders=" + signed + ", Signature=" + sig
}
