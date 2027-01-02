package sandbox

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"regexp"
	"time"
)

// SBX-02 (REQ-ENV-006; AGENT-21, AGENT-13; design v3.2 section 10): a readiness attestation made by Decurrent's own run is stored and signed, and it is read back as proof only when it verifies: the signature, the
// expiry, the deployment and the configuration it was made for. A store or signer that is not set leaves the attestation returned and unsigned, and nothing reads that back. The key of the signer is a Founder
// decision; this package holds no key and makes none.

// AttestationLabel is the label of the signed bytes: the label, a 0x00 byte, then the JSON of the body.
const AttestationLabel = "decurrent/sandbox-attestation/v1"

// AttestationBody is what is signed. Its fields are fixed and in this order; the parts are the four results and nothing else.
type AttestationBody struct {
	ID           string `json:"id"`
	WorkspaceID  string `json:"workspace_id"`
	DeploymentID string `json:"deployment_id"`
	ConfigHash   string `json:"config_hash"`
	IssuedAt     string `json:"issued_at"`
	ExpiresAt    string `json:"expires_at"`
	Read         Status `json:"read"`
	Ask          Status `json:"ask"`
	Act          Status `json:"act"`
	Unknown      Status `json:"unknown"`
}

// SignedAttestation is a body, the key id that signed it and the signature.
type SignedAttestation struct {
	Body AttestationBody
	KID  string
	Sig  []byte
}

// AttestationSigner signs the bytes of an attestation. The key is not this package's.
type AttestationSigner interface {
	Sign(ctx context.Context, msg []byte) (sig []byte, kid string, err error)
}

// AttestationVerifier checks a signature against the public key of a key id. An unknown key id is false.
type AttestationVerifier interface {
	Verify(kid string, msg, sig []byte) bool
}

// AttestationStore keeps signed attestations, one workspace's at a time: Load finds only the workspace's own.
type AttestationStore interface {
	Save(ctx context.Context, a SignedAttestation) error
	Load(ctx context.Context, workspaceID, id string) (SignedAttestation, bool, error)
}

// AttestationStores are the three ports together. All three must be set for an attestation to be stored and read back.
type AttestationStores struct {
	Store    AttestationStore
	Signer   AttestationSigner
	Verifier AttestationVerifier
}

func (a AttestationStores) ready() bool {
	return a.Store != nil && a.Signer != nil && a.Verifier != nil
}

func attestationBytes(b AttestationBody) ([]byte, error) {
	raw, err := json.Marshal(b)
	if err != nil {
		return nil, err
	}
	return append(append([]byte(AttestationLabel), 0), raw...), nil
}

var attestationID = regexp.MustCompile(`^att_[0-9a-f]{24}$`)

func (s *server) storeAttestation(ctx context.Context, dep Deployment, at Attestation, run ReadinessRun) (SignedAttestation, error) {
	var n [12]byte
	if _, err := rand.Read(n[:]); err != nil {
		return SignedAttestation{}, err
	}
	b := AttestationBody{ID: "att_" + hex.EncodeToString(n[:]), WorkspaceID: dep.WorkspaceID, DeploymentID: dep.ID, ConfigHash: dep.ConfigHash,
		IssuedAt: at.IssuedAt.UTC().Format(time.RFC3339), ExpiresAt: at.ExpiresAt.UTC().Format(time.RFC3339), Read: run.Read, Ask: run.Ask, Act: run.Act, Unknown: run.Unknown}
	msg, err := attestationBytes(b)
	if err != nil {
		return SignedAttestation{}, err
	}
	sig, kid, err := s.d.Attestations.Signer.Sign(ctx, msg)
	if err != nil {
		return SignedAttestation{}, err
	}
	signed := SignedAttestation{Body: b, KID: kid, Sig: sig}
	if err := s.d.Attestations.Store.Save(ctx, signed); err != nil {
		return SignedAttestation{}, err
	}
	return signed, nil
}

// readAttestation reads one back. It says verified only when every check holds, and names the first that does not.
func (s *server) readAttestation(w http.ResponseWriter, r *http.Request, sess Session) {
	id, depID := r.URL.Query().Get("id"), r.URL.Query().Get("deployment_id")
	if depID == "" {
		badBody(w)
		return
	}
	dep, ok := s.open(w, r, sess, depID)
	if !ok {
		return
	}
	if !attestationID.MatchString(id) {
		badBody(w)
		return
	}
	if !s.d.Attestations.ready() {
		unavailable(w, "Attestations are not stored here.")
		return
	}
	a, found, err := s.d.Attestations.Store.Load(r.Context(), dep.WorkspaceID, id)
	if err != nil {
		unavailable(w, "The attestation could not be read.")
		return
	}
	if !found {
		notFound(w)
		return
	}
	reason := ""
	msg, merr := attestationBytes(a.Body)
	exp, perr := time.Parse(time.RFC3339, a.Body.ExpiresAt)
	switch {
	case merr != nil || !s.d.Attestations.Verifier.Verify(a.KID, msg, a.Sig):
		reason = "signature"
	case perr != nil || !s.d.Clock.Now().Before(exp):
		reason = "expired"
	case a.Body.DeploymentID != dep.ID || a.Body.WorkspaceID != dep.WorkspaceID || a.Body.ConfigHash != dep.ConfigHash:
		reason = "configuration"
	case a.Body.Read != StatusPassed || a.Body.Ask != StatusPassed || a.Body.Act != StatusPassed || a.Body.Unknown != StatusPassed:
		reason = "parts"
	}
	out := map[string]any{"attestation_id": a.Body.ID, "deployment_id": dep.ID, "verified": reason == "", "kid": a.KID, "issued_at": a.Body.IssuedAt, "expires_at": a.Body.ExpiresAt,
		"parts": map[string]Status{"read": a.Body.Read, "ask": a.Body.Ask, "act": a.Body.Act, "unknown": a.Body.Unknown}, "sufficient_to_act_alone": false}
	if reason != "" {
		out["reason"] = reason
	}
	write(w, 200, out)
}
