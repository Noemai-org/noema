package managed

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer"
)

// TransportConfig is what a Transport needs. No member has a default, and the endpoint is a setting: it is https, with no user information, query or fragment and no path (A2146).
type TransportConfig struct {
	Region     string
	Endpoint   string
	Settings   Settings
	Creds      CredentialSource
	RealTenant bool
	Clock      clock.Clock
	// HTTP is the client; nil means a default one. Its redirect policy is replaced: a redirect is never followed.
	HTTP *http.Client
}

// Transport sends one signed request to the key service and sorts the answer. It is the one place that checks a credential, signs a request (Signature Version 4, service "kms") and classifies a
// failure, so the signer (platform/signer/managed) and the key-management client (platform/signer/awskms) cannot differ on any of it. It makes ONE attempt: whether to retry is the caller's, because a
// call that creates something must never be sent twice. It is safe for concurrent use.
type Transport struct {
	cfg    TransportConfig
	base   *url.URL
	client *http.Client
}

// Reply is the result of one request. Kind is empty for a 200, and then Data is the answer. Retry says whether a second attempt of the same request could succeed.
type Reply struct {
	Kind  signer.Failure
	Retry bool
	Data  []byte
}

// ValidRegion is true for a region name such as "eu-west-1".
func ValidRegion(r string) bool { return regionRe.MatchString(r) }

// ValidEndpoint refuses an endpoint that is not https, or that carries anything but a host and a port.
func ValidEndpoint(endpoint string) (*url.URL, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" || (u.Path != "" && u.Path != "/") || strings.Contains(endpoint, "?") || strings.Contains(endpoint, "#") {
		return nil, errors.New(errPrefix + "the endpoint is not an https URL with a host and nothing else")
	}
	if p := u.Port(); p != "" {
		for _, c := range p {
			if c < '0' || c > '9' {
				return nil, errors.New(errPrefix + "the endpoint's port is not a number")
			}
		}
	}
	return u, nil
}

// NewTransport builds a Transport. It refuses a missing or unusable member.
func NewTransport(c TransportConfig) (*Transport, error) {
	switch {
	case !regionRe.MatchString(c.Region):
		return nil, errors.New(errPrefix + "the region is not a region name")
	case c.Creds == nil:
		return nil, errors.New(errPrefix + "there is no credential source")
	case c.Clock == nil:
		return nil, errors.New(errPrefix + "the signer needs a clock")
	case c.RealTenant && c.Settings.Label == "SYNTHETIC":
		return nil, errors.New(errPrefix + "a real tenant does not run on settings labelled SYNTHETIC")
	}
	if err := c.Settings.check(); err != nil {
		return nil, err
	}
	base, err := ValidEndpoint(c.Endpoint)
	if err != nil {
		return nil, err
	}
	hc := &http.Client{}
	if c.HTTP != nil {
		copied := *c.HTTP
		hc = &copied
	}
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Transport{cfg: c, base: base, client: hc}, nil
}

// credentials returns the credentials for one request, or the failure that refuses them. A real tenant takes short-lived credentials only: an end, a session token, an age inside the setting.
// The source is asked every time and nothing is kept (A2132).
func (t *Transport) credentials(ctx context.Context) (Credentials, signer.Failure) {
	c, err := t.cfg.Creds.Credentials(ctx)
	if err != nil {
		return Credentials{}, signer.FailureUnavailable
	}
	if c.AccessKeyID == "" || c.SecretAccessKey == "" {
		return Credentials{}, signer.FailureDenied
	}
	now := t.cfg.Clock.Now()
	if !c.Expires.IsZero() && !c.Expires.After(now) {
		return Credentials{}, signer.FailureDenied
	}
	if t.cfg.RealTenant && (c.SessionToken == "" || c.Expires.IsZero() || c.Expires.Sub(now) > t.cfg.Settings.CredentialMaxAge) {
		return Credentials{}, signer.FailureDenied
	}
	// A2132: a credential issued in the future is not one the platform issued; for a real tenant one issued longer ago than the required age setting is stale.
	if !c.Issued.IsZero() && (c.Issued.After(now) || (t.cfg.RealTenant && now.Sub(c.Issued) > t.cfg.Settings.CredentialMaxAge)) {
		return Credentials{}, signer.FailureDenied
	}
	return c, ""
}

// Do sends one request: target is the X-Amz-Target value, body the JSON body.
func (t *Transport) Do(ctx context.Context, target string, body []byte) Reply {
	if err := ctx.Err(); err != nil {
		return Reply{Kind: signer.FailureCancelled}
	}
	creds, kind := t.credentials(ctx)
	if kind != "" {
		return Reply{Kind: kind, Retry: kind == signer.FailureUnavailable}
	}
	cctx, cancel := context.WithTimeout(ctx, t.cfg.Settings.CallTimeout)
	defer cancel()
	sum := sha256.Sum256(body)
	payload := hex.EncodeToString(sum[:])
	amzDate := t.cfg.Clock.Now().UTC().Format("20060102T150405Z")
	hdrs := map[string]string{"content-type": "application/x-amz-json-1.1", "host": t.base.Host, "x-amz-date": amzDate, "x-amz-target": target}
	if creds.SessionToken != "" {
		hdrs["x-amz-security-token"] = creds.SessionToken
	}
	auth := signV4(v4Request{Method: http.MethodPost, Path: "/", Headers: hdrs, PayloadHash: payload, KeyID: creds.AccessKeyID, Secret: creds.SecretAccessKey, AmzDate: amzDate,
		Region: t.cfg.Region, Service: "kms"})
	target0 := *t.base
	target0.Path = "/"
	req, err := http.NewRequestWithContext(cctx, http.MethodPost, target0.String(), bytes.NewReader(body))
	if err != nil {
		return Reply{Kind: signer.FailureUnavailable}
	}
	for k, v := range hdrs {
		if k != "host" {
			req.Header.Set(k, v)
		}
	}
	req.Header.Set("Authorization", auth)
	resp, err := t.client.Do(req)
	if err != nil {
		return classifyTransport(ctx, cctx)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes+1))
	if err != nil {
		return classifyTransport(ctx, cctx)
	}
	if cctx.Err() != nil {
		// The call's own deadline (or the caller's cancellation) ended before the answer was complete: whatever arrived with it is not an answer to this call. The race is real: the transport can hand
		// back a response that the other side wrote as the connection closed.
		return classifyTransport(ctx, cctx)
	}
	if len(data) > maxAnswerBytes {
		return Reply{Kind: signer.FailureBadSignature}
	}
	return classifyStatus(resp.StatusCode, data)
}

func classifyTransport(parent, call context.Context) Reply {
	if parent.Err() != nil {
		return Reply{Kind: signer.FailureCancelled}
	}
	if errors.Is(call.Err(), context.DeadlineExceeded) {
		return Reply{Kind: signer.FailureTimeout, Retry: true}
	}
	return Reply{Kind: signer.FailureUnavailable, Retry: true}
}

func classifyStatus(status int, data []byte) Reply {
	switch {
	case status == http.StatusOK:
		return Reply{Data: data}
	case status >= 500:
		return Reply{Kind: signer.FailureUnavailable, Retry: true}
	case status >= 300 && status < 400:
		return Reply{Kind: signer.FailureUnavailable}
	}
	var e struct {
		Type string `json:"__type"`
	}
	_ = json.Unmarshal(data, &e)
	t := e.Type
	if i := strings.LastIndexAny(t, "#"); i >= 0 {
		t = t[i+1:]
	}
	switch {
	case strings.HasPrefix(t, "Throttling"), t == "TooManyRequestsException", t == "RequestLimitExceeded", t == "LimitExceededException":
		return Reply{Kind: signer.FailureThrottled, Retry: true}
	case strings.HasPrefix(t, "AccessDenied"), t == "UnrecognizedClientException", t == "InvalidSignatureException", t == "IncompleteSignature", t == "ExpiredTokenException",
		t == "InvalidClientTokenId", t == "MissingAuthenticationToken":
		return Reply{Kind: signer.FailureDenied}
	case t == "DisabledException", t == "KMSInvalidStateException", t == "NotFoundException", t == "KeyUnavailableException", t == "InvalidKeyUsageException":
		return Reply{Kind: signer.FailureKeyDisabled}
	case t == "ValidationException":
		return Reply{Kind: signer.FailureOversize}
	case t == "KMSInternalException", t == "DependencyTimeoutException":
		return Reply{Kind: signer.FailureUnavailable, Retry: true}
	}
	return Reply{Kind: signer.FailureUnavailable}
}
