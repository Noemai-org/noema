package anchor

import (
	"context"
	"net/http"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// S3Config configures one S3 identity: the put-only writer or the read-only verifier.
type S3Config struct {
	Region string
	Bucket string
	KeyID  string
	Secret string
	HTTP   *http.Client
	Clock  clock.Clock
}

// S3 talks plain S3 with SigV4, standard library only. The endpoint is derived from the region and nothing else.
type S3 struct{}

// NewS3 builds a client for https://s3.<region>.amazonaws.com.
func NewS3(c S3Config) (*S3, error) { return nil, errNotBuilt }

// Put stores body at key and returns its version ID.
func (s *S3) Put(ctx context.Context, key string, body []byte) (Receipt, error) {
	return Receipt{}, errNotBuilt
}

// List lists every version under prefix with ListObjectVersions, following the pagination.
func (s *S3) List(ctx context.Context, prefix string) ([]Version, error) { return nil, errNotBuilt }

// Get reads one version.
func (s *S3) Get(ctx context.Context, key, versionID string) ([]byte, error) { return nil, errNotBuilt }

// signV4 returns the Authorization header value of an AWS Signature Version 4 request for S3. headers are the headers to sign, names in lower case.
func signV4(method, path string, query, headers map[string]string, payloadHash, keyID, secret, amzDate, region string) string {
	return ""
}

// newS3At is NewS3 for a test endpoint (path-style, any scheme). It is not exported: no caller outside this package's tests names an endpoint.
func newS3At(c S3Config, endpoint string) (*S3, error) { return nil, errNotBuilt }
