package awskms_test

// SEC-24 (A2146, A2018; REQ-SEC-005, REQ-AUD-006; INV-29): the test double of the key service speaks the wire form of AWS KMS: the JSON 1.1 protocol with the operation named in X-Amz-Target, the
// member names of the published API, the key spec ECC_NIST_EDWARDS25519 with usage SIGN_VERIFY and the algorithm ED25519_SHA_512 in RAW mode, and the error type names of the service. These tests read the
// double's answers byte for byte, so a client that passes against it is not passing against a shape of its own invention. SYNTHETIC: no account, no key, no ARN with account data.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
	"github.com/Noemai-org/noema/services/core/platform/signer/managed"
)

var t0 = time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
const curveName = "ECC_NIST_EDWARDS25519"

type creds struct{ id, secret, token string }

func (c creds) Credentials(context.Context) (managed.Credentials, error) {
	return managed.Credentials{AccessKeyID: c.id, SecretAccessKey: c.secret, SessionToken: c.token}, nil
}

func ctx5(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	return c
}

func transport(t *testing.T, svc *keyservicetest.Service, id, secret string) *managed.Transport {
	t.Helper()
	tr, err := managed.NewTransport(managed.TransportConfig{Region: "eu-west-1", Endpoint: svc.URL(), HTTP: svc.Client(), Clock: clock.NewManual(t0), Creds: creds{id: id, secret: secret},
		Settings: managed.Settings{Label: "SYNTHETIC", CallTimeout: 500 * time.Millisecond, Attempts: 1, Backoff: time.Millisecond, MaxMessageBytes: 4096, CredentialMaxAge: time.Minute}})
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func call(t *testing.T, tr *managed.Transport, op string, body any) managed.Reply {
	t.Helper()
	b, _ := json.Marshal(body)
	return tr.Do(ctx5(t), "TrentService."+op, b)
}

func decode(t *testing.T, r managed.Reply) map[string]any {
	t.Helper()
	if r.Kind != "" {
		t.Fatalf("the call failed: %q", r.Kind)
	}
	var m map[string]any
	if err := json.Unmarshal(r.Data, &m); err != nil {
		t.Fatalf("the answer is not JSON: %v", err)
	}
	return m
}

func rotationRig(t *testing.T) (*keyservicetest.Service, *managed.Transport) {
	t.Helper()
	svc := keyservicetest.New(t, "wire")
	id, secret := svc.RotationPrincipal("rotation")
	return svc, transport(t, svc, id, secret)
}

// The answer to CreateKey carries KeyMetadata with the published members, and the key is a signing key of the Edwards curve.
func TestCreateKeyAnswersInTheShapeOfTheService(t *testing.T) {
	svc, tr := rotationRig(t)
	svc.SetNow(t0)
	m := decode(t, call(t, tr, "CreateKey", map[string]any{"KeySpec": curveName, "KeyUsage": "SIGN_VERIFY", "Description": "d", "Tags": []map[string]string{{"TagKey": "noema-key-id", "TagValue": "trust.ed25519.1"}}}))
	md, ok := m["KeyMetadata"].(map[string]any)
	if !ok {
		t.Fatalf("no KeyMetadata: %v", m)
	}
	for k, want := range map[string]any{"KeySpec": curveName, "CustomerMasterKeySpec": curveName, "KeyUsage": "SIGN_VERIFY", "KeyState": "Enabled", "Enabled": true,
		"Origin": "AWS_KMS", "KeyManager": "CUSTOMER", "Description": "d"} {
		if md[k] != want {
			t.Errorf("KeyMetadata.%s = %v, want %v", k, md[k], want)
		}
	}
	id, _ := md["KeyId"].(string)
	if len(id) != 36 || strings.Count(id, "-") != 4 {
		t.Errorf("KeyId %q is not shaped like a key ID", id)
	}
	if arn, _ := md["Arn"].(string); arn != "arn:aws:kms:eu-west-1:SYNTHETIC-ACCOUNT:key/"+id {
		t.Errorf("Arn %q", arn)
	}
	if cd, ok := md["CreationDate"].(float64); !ok || int64(cd) != t0.Unix() {
		t.Errorf("CreationDate %v is not the epoch seconds of the creation", md["CreationDate"])
	}
	algs, _ := md["SigningAlgorithms"].([]any)
	has := map[any]bool{}
	for _, a := range algs {
		has[a] = true
	}
	if !has["ED25519_SHA_512"] {
		t.Errorf("SigningAlgorithms %v", algs)
	}
	if svc.KeyTag(id, "noema-key-id") != "trust.ed25519.1" {
		t.Error("the tag was not stored")
	}
}

// KMS refuses a key spec or usage it cannot make for this key family, and an unsigned or unknown operation.
func TestCreateKeyRefusesWhatTheServiceRefuses(t *testing.T) {
	svc, tr := rotationRig(t)
	for name, body := range map[string]map[string]any{
		"wrong usage": {"KeySpec": curveName, "KeyUsage": "ENCRYPT_DECRYPT"},
		"wrong spec":  {"KeySpec": "RSA_2048", "KeyUsage": "SIGN_VERIFY"},
		"empty":       {},
	} {
		r := call(t, tr, "CreateKey", body)
		if r.Kind == "" {
			t.Errorf("%s: accepted", name)
		}
	}
	if svc.KeyCount() != 0 {
		t.Fatalf("%d keys were created by refused requests", svc.KeyCount())
	}
	if r := call(t, tr, "NoSuchOperation", map[string]any{}); r.Kind == "" {
		t.Error("an unknown operation was accepted")
	}
}

// The errors carry the type names of the service, with its status and its content type: the ones the signer sorts.
func TestTheErrorTypesAreTheServicesOwn(t *testing.T) {
	svc, tr := rotationRig(t)
	for _, tc := range []struct {
		fault  keyservicetest.Fault
		status int
		typ    string
		kind   signer.Failure
		retry  bool
	}{
		{keyservicetest.FaultThrottled, 400, "ThrottlingException", signer.FailureThrottled, true},
		{keyservicetest.FaultInternal, 500, "KMSInternalException", signer.FailureUnavailable, true},
		{keyservicetest.FaultKeyUnavailable, 500, "KeyUnavailableException", signer.FailureUnavailable, true},
		{keyservicetest.FaultDenied, 400, "AccessDeniedException", signer.FailureDenied, false},
	} {
		svc.SetFault(tc.fault)
		r := call(t, tr, "DescribeKey", map[string]any{"KeyId": "k"})
		if svc.LastStatus() != tc.status || svc.LastErrorType() != tc.typ || svc.LastContentType() != "application/x-amz-json-1.1" {
			t.Errorf("%v: status %d type %q content type %q", tc.fault, svc.LastStatus(), svc.LastErrorType(), svc.LastContentType())
		}
		if r.Kind != tc.kind || r.Retry != tc.retry {
			t.Errorf("%v: sorted as %q retry=%v, want %q retry=%v", tc.fault, r.Kind, r.Retry, tc.kind, tc.retry)
		}
	}
	svc.SetFault(keyservicetest.FaultNone)
	for _, op := range []string{"DescribeKey", "DisableKey"} {
		if got := rawPost2(t, svc, op, `{"KeyId":"00000000-0000-0000-0000-000000000000"}`, tr); got != "NotFoundException" {
			t.Errorf("%s of a key that is not there: %q", op, got)
		}
	}
}

// Aliases: CreateAlias names a key once; a second use of the name is AlreadyExistsException; a name outside alias/ or under alias/aws/ is refused; UpdateAlias of a missing alias is NotFoundException;
// DescribeKey and Sign take an alias for the key it points at, as the service does.
func TestAliasesBehaveAsTheServiceDoes(t *testing.T) {
	svc, tr := rotationRig(t)
	mk := func() string {
		m := decode(t, call(t, tr, "CreateKey", map[string]any{"KeySpec": curveName, "KeyUsage": "SIGN_VERIFY"}))
		return m["KeyMetadata"].(map[string]any)["KeyId"].(string)
	}
	k1, k2 := mk(), mk()
	if r := call(t, tr, "CreateAlias", map[string]any{"AliasName": "alias/noema-x", "TargetKeyId": k1}); r.Kind != "" {
		t.Fatalf("CreateAlias: %q", r.Kind)
	}
	if got := rawPost2(t, svc, "CreateAlias", `{"AliasName":"alias/noema-x","TargetKeyId":"`+k2+`"}`, tr); got != "AlreadyExistsException" {
		t.Errorf("a second CreateAlias for one name: %q", got)
	}
	for _, bad := range []string{"noema-x", "alias/aws/x", "alias/", "alias/bad name"} {
		if got := rawPost2(t, svc, "CreateAlias", `{"AliasName":"`+bad+`","TargetKeyId":"`+k2+`"}`, tr); got != "ValidationException" {
			t.Errorf("alias name %q: %q", bad, got)
		}
	}
	if got := rawPost2(t, svc, "UpdateAlias", `{"AliasName":"alias/missing","TargetKeyId":"`+k2+`"}`, tr); got != "NotFoundException" {
		t.Errorf("UpdateAlias of a missing alias: %q", got)
	}
	d := decode(t, call(t, tr, "DescribeKey", map[string]any{"KeyId": "alias/noema-x"}))
	if d["KeyMetadata"].(map[string]any)["KeyId"] != k1 {
		t.Error("DescribeKey by alias did not give the aliased key")
	}
	if r := call(t, tr, "UpdateAlias", map[string]any{"AliasName": "alias/noema-x", "TargetKeyId": k2}); r.Kind != "" {
		t.Fatalf("UpdateAlias: %q", r.Kind)
	}
	if target, _ := svc.AliasTarget("alias/noema-x"); target != k2 {
		t.Errorf("the alias points at %q", target)
	}
}

// DisableKey, ScheduleKeyDeletion and the states: a disabled key does not sign (DisabledException); a key pending deletion does not sign (KMSInvalidStateException) and cannot be disabled again;
// scheduling twice is refused; a key that is not there is NotFoundException.
func TestKeyStatesAreTheServicesOwn(t *testing.T) {
	svc, tr := rotationRig(t)
	signingID, signingPW := svc.Principal("signer")
	str := transport(t, svc, signingID, signingPW)
	m := decode(t, call(t, tr, "CreateKey", map[string]any{"KeySpec": curveName, "KeyUsage": "SIGN_VERIFY"}))
	k := m["KeyMetadata"].(map[string]any)["KeyId"].(string)
	sign := func() string {
		return rawPost2(t, svc, "Sign", `{"KeyId":"`+k+`","Message":"`+base64.StdEncoding.EncodeToString([]byte("m"))+`","MessageType":"RAW","SigningAlgorithm":"ED25519_SHA_512"}`, str)
	}
	if got := sign(); got != "" {
		t.Fatalf("a signing principal that the key's policy does not name signed or failed: %q", got)
	}
	_ = svc
	if r := call(t, tr, "DisableKey", map[string]any{"KeyId": k}); r.Kind != "" {
		t.Fatalf("DisableKey: %q", r.Kind)
	}
	if svc.KeyState(k) != "Disabled" {
		t.Fatalf("state %s", svc.KeyState(k))
	}
	if got := sign(); got != "DisabledException" {
		t.Errorf("a disabled key: %q", got)
	}
	if r := call(t, tr, "DisableKey", map[string]any{"KeyId": k}); r.Kind != "" {
		t.Errorf("disabling a disabled key is not an error in the service: %q", r.Kind)
	}
	if got := rawPost2(t, svc, "ScheduleKeyDeletion", `{"KeyId":"`+k+`"}`, tr); got != "ValidationException" {
		t.Errorf("no PendingWindowInDays: %q", got)
	}
	if got := rawPost2(t, svc, "ScheduleKeyDeletion", `{"KeyId":"`+k+`","PendingWindowInDays":7}`, tr); got != "" {
		t.Fatalf("ScheduleKeyDeletion: %q", got)
	}
	if svc.KeyState(k) != "PendingDeletion" || svc.DeletionWindow(k) != 7 {
		t.Fatalf("state %s window %d", svc.KeyState(k), svc.DeletionWindow(k))
	}
	if got := sign(); got != "KMSInvalidStateException" {
		t.Errorf("a key pending deletion: %q", got)
	}
	if got := rawPost2(t, svc, "DisableKey", `{"KeyId":"`+k+`"}`, tr); got != "KMSInvalidStateException" {
		t.Errorf("DisableKey of a key pending deletion: %q", got)
	}
	if got := rawPost2(t, svc, "ScheduleKeyDeletion", `{"KeyId":"`+k+`","PendingWindowInDays":7}`, tr); got != "KMSInvalidStateException" {
		t.Errorf("scheduling twice: %q", got)
	}
	if got := rawPost2(t, svc, "DisableKey", `{"KeyId":"00000000-0000-0000-0000-000000000000"}`, tr); got != "NotFoundException" {
		t.Errorf("a key that is not there: %q", got)
	}
	_ = str
}

// A2015, design note §2.4: the principal that signs cannot manage keys, and the principal that manages keys cannot sign.
func TestThePrincipalsAreSeparated(t *testing.T) {
	svc, rot := rotationRig(t)
	signingID, signingPW := svc.Principal("signer")
	str := transport(t, svc, signingID, signingPW)
	m := decode(t, call(t, rot, "CreateKey", map[string]any{"KeySpec": curveName, "KeyUsage": "SIGN_VERIFY"}))
	k := m["KeyMetadata"].(map[string]any)["KeyId"].(string)
	for _, op := range []string{"CreateKey", "DisableKey", "ScheduleKeyDeletion", "CreateAlias", "UpdateAlias"} {
		if got := rawPost2(t, svc, op, `{"KeyId":"`+k+`","KeySpec":"`+curveName+`","KeyUsage":"SIGN_VERIFY","PendingWindowInDays":7,"AliasName":"alias/x","TargetKeyId":"`+k+`"}`, str); got != "AccessDeniedException" {
			t.Errorf("the signing principal called %s: %q", op, got)
		}
	}
	if got := rawPost2(t, svc, "Sign", `{"KeyId":"`+k+`","Message":"bQ==","MessageType":"RAW","SigningAlgorithm":"ED25519_SHA_512"}`, rot); got != "AccessDeniedException" {
		t.Errorf("the rotation principal signed: %q", got)
	}
	if svc.KeyState(k) != "Enabled" {
		t.Error("the signing principal changed a key")
	}
}

// A2132: a session token is required when the double is told to require it: a request without it, or with another, is refused.
func TestASessionTokenIsRequiredWhereTheDoubleSaysSo(t *testing.T) {
	svc := keyservicetest.New(t, "wire")
	id, secret := svc.RotationPrincipal("rotation")
	svc.RequireSessionToken(id, "tok")
	for tok, ok := range map[string]bool{"tok": true, "": false, "other": false} {
		tr, err := managed.NewTransport(managed.TransportConfig{Region: "eu-west-1", Endpoint: svc.URL(), HTTP: svc.Client(), Clock: clock.NewManual(t0), Creds: creds{id: id, secret: secret, token: tok},
			Settings: managed.Settings{Label: "SYNTHETIC", CallTimeout: time.Second, Attempts: 1, Backoff: time.Millisecond, MaxMessageBytes: 4096, CredentialMaxAge: time.Minute}})
		if err != nil {
			t.Fatal(err)
		}
		r := call(t, tr, "DescribeKey", map[string]any{"KeyId": "x"})
		if (r.Kind != signer.FailureDenied) != ok {
			t.Errorf("token %q: kind %q", tok, r.Kind)
		}
	}
}

// rawPost2 sends the operation through a transport and returns the error type of the answer ("" for a 200). The transport hides it, so the double records the last error type it answered.
func rawPost2(t *testing.T, svc *keyservicetest.Service, op, body string, tr *managed.Transport) string {
	t.Helper()
	r := tr.Do(ctx5(t), "TrentService."+op, []byte(body))
	if r.Kind == "" {
		return ""
	}
	return svc.LastErrorType()
}
