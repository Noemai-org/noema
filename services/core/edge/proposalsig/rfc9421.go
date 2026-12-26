package proposalsig

// The agent request signature under Noema's RFC 9421 profile (ING-01; design v4.3 §5.3; A2068; A2213, A2214, A2215). RFC 9421 signs only what the
// signer names, so the profile is the security, and every rule of it is fixed here:
//
//   - Covered (a closed list, any order, each once, no component parameters): @method, @target-uri, content-digest, content-type, authorization, and
//     noema-attestation-pass exactly when the request carries the Noema-Attestation-Pass header (A2213).
//   - Parameters (a closed list, each once): keyid, created, expires, nonce, and tag, which must be exactly noema-agent-v1 (A2215). There is no alg:
//     the one algorithm, ecdsa-p256-sha256 (RFC 9421 §3.3.4), is the registered key's, never the request's.
//   - The key: keyid must be the key the token is tied to; the caller passes that registered key.
//   - Body: every verb is a POST with a non-empty JSON body; the RFC 9530 Content-Digest is one sha-256 member, recomputed over the exact bytes
//     received, before parsing.
//   - Repeated headers: two copies of a covered header, of Signature or of Signature-Input, are refused.
//   - Address (A2214): @target-uri is built from Noema's configured public address and the request's path and query. The request's own scheme and host
//     are never used: when it names any, they must be the configured ones, or the request is refused.
//   - Extra signatures: members of Signature-Input and Signature with another tag are ignored. Exactly one member must carry the profile tag.
//   - Replay: after the signature and its freshness check out, the (key, nonce) pair is claimed in the nonce memory until the last instant the
//     signature can be accepted (expires plus the skew). A second claim is a refusal; a memory that cannot answer is ErrUnavailable, never an acceptance.
//
// Every refusal is ErrInvalid, with no detail of which check failed, so the door answers one refusal code for all of them (RFC 9421 §8.3; RFC 9457 §5).
// Time comes only from platform/clock (INV-21).

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"math/big"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// The names the Architect ruled.
const (
	ProfileTag           = "noema-agent-v1"         // A2215
	PassHeader           = "Noema-Attestation-Pass" // A2213
	SignatureInputHeader = "Signature-Input"        // RFC 9421 §4.1
	SignatureHeader      = "Signature"              // RFC 9421 §4.2
	ContentDigestHeader  = "Content-Digest"         // RFC 9530 §2
)

// passComponent is the RFC 9421 component name of the pass header (the lowercased field name, RFC 9421 §2.1).
const passComponent = "noema-attestation-pass"

// alwaysCovered is the profile's closed list without the pass (agent-request-signature.v1 CoveredComponent).
var alwaysCovered = []string{"@method", "@target-uri", "content-digest", "content-type", "authorization"}

// fieldOf is the header each covered field component is read from.
var fieldOf = map[string]string{"content-digest": ContentDigestHeader, "content-type": "Content-Type", "authorization": "Authorization", passComponent: PassHeader}

// nonceRe is the contract's nonce format (agent-request-signature.v1, A2248): 22 to 128 base64url characters, so at least 128 bits of randomness; the
// upper end only stops oversized input. A format rule, like RFC 9421's own, not a safety threshold.
var nonceRe = regexp.MustCompile(`^[A-Za-z0-9_-]{22,128}$`)

// ErrUnavailable means a check could not be made (the nonce memory did not answer). It is never an acceptance.
var ErrUnavailable = errors.New("proposalsig: the signature could not be checked")

// ErrNonceUsed is what a NonceMemory returns for a (key, nonce) pair it already holds.
var ErrNonceUsed = errors.New("proposalsig: nonce already used")

// NonceMemory remembers each (key ID, nonce) pair once. Claim records the pair and holds it at least until until; a pair it already holds is
// ErrNonceUsed. Any other error means it could not answer.
type NonceMemory interface {
	Claim(ctx context.Context, keyID, nonce string, until time.Time) error
}

// VerifierConfig is the verifier's configuration. Every field is required; none has a default (A2101, A2214; AGENT-16).
type VerifierConfig struct {
	PublicAddress   string // Noema's public address for this deployment: one origin, scheme and host (and port only when not the scheme's own), lowercase
	FreshnessWindow time.Duration
	Skew            time.Duration
	Clock           clock.Clock
	Nonces          NonceMemory
}

// RegisteredKey is the key the token is tied to, as the tenant's key list holds it.
type RegisteredKey struct {
	ID     string
	Public *ecdsa.PublicKey
}

// Verified is what a verified signature establishes: which key sent the message, and when. It never says who the agent represents.
type Verified struct {
	KeyID       string
	Created     int64
	Expires     int64
	Nonce       string
	PassPresent bool
}

// Verifier checks agent request signatures under the profile.
type Verifier struct {
	origin       *url.URL
	window, skew time.Duration
	clock        clock.Clock
	nonces       NonceMemory
}

// NewVerifier refuses a missing or ill-formed public address and any other missing setting (A2214, A1518).
func NewVerifier(c VerifierConfig) (*Verifier, error) {
	origin, err := parseOrigin(c.PublicAddress)
	if err != nil {
		return nil, err
	}
	if c.Clock == nil || c.Nonces == nil || c.Skew <= 0 || c.FreshnessWindow <= c.Skew {
		return nil, errors.New("proposalsig: a clock, a nonce memory and 0 < skew < freshness window are required")
	}
	return &Verifier{origin: origin, window: c.FreshnessWindow, skew: c.Skew, clock: c.Clock, nonces: c.Nonces}, nil
}

// CheckPublicAddress refuses a public address the Verifier would refuse (A2214), so a deployment can name the setting before it builds anything else.
func CheckPublicAddress(s string) error {
	_, err := parseOrigin(s)
	return err
}

// parseOrigin accepts one spelling of an origin: http or https, a lowercase host, a port only when it is not the scheme's own, nothing else.
func parseOrigin(s string) (*url.URL, error) {
	bad := fmt.Errorf("proposalsig: the public address must be an origin such as https://noema.example, written one way (A2214); got %q", s)
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery ||
		u.Fragment != "" || u.Opaque != "" || u.Host != strings.ToLower(u.Host) || u.String() != s {
		return nil, bad
	}
	if p := u.Port(); p != "" && (u.Scheme == "https" && p == "443" || u.Scheme == "http" && p == "80") {
		return nil, bad
	}
	return u, nil
}

// one returns the single value of header h; zero or two copies is a refusal.
func one(h http.Header, name string) (string, error) {
	v := h.Values(name)
	if len(v) != 1 {
		return "", refuse("exactly one " + name)
	}
	return v[0], nil
}

// Verify checks the signature of r, whose exact body bytes are body, against key, the key the token is tied to. On success the nonce is spent.
func (v *Verifier) Verify(ctx context.Context, r *http.Request, body []byte, key RegisteredKey) (Verified, error) {
	if key.ID == "" || key.Public == nil || key.Public.Curve != elliptic.P256() {
		return Verified{}, refuse("key")
	}
	if r.Method != http.MethodPost || len(body) == 0 {
		return Verified{}, refuse("every verb is a POST with a body")
	}
	ct, err := one(r.Header, "Content-Type")
	if err != nil {
		return Verified{}, err
	}
	if mt, _, err := mime.ParseMediaType(ct); err != nil || mt != "application/json" {
		return Verified{}, refuse("content type")
	}
	if err := checkDigest(r.Header, body); err != nil {
		return Verified{}, err
	}
	target, err := v.targetURI(r)
	if err != nil {
		return Verified{}, err
	}
	passPresent := len(r.Header.Values(PassHeader)) > 0
	sp, sig, err := profileSignature(r.Header)
	if err != nil {
		return Verified{}, err
	}
	if err := sp.covers(passPresent); err != nil {
		return Verified{}, err
	}
	if subtle.ConstantTimeCompare([]byte(sp.keyID), []byte(key.ID)) != 1 {
		return Verified{}, refuse("the signing key is not the key the token is tied to")
	}
	base, err := signatureBase(r, target, sp)
	if err != nil {
		return Verified{}, err
	}
	if !lowS(sig) || !verifyP256SHA256(key.Public, base, sig) {
		return Verified{}, refuse("signature")
	}
	if err := freshness(sp.created, sp.expires, v.window, v.skew, v.clock.Now()); err != nil {
		return Verified{}, err
	}
	until := time.Unix(sp.expires, 0).UTC().Add(v.skew)
	switch err := v.nonces.Claim(ctx, sp.keyID, sp.nonce, until); {
	case errors.Is(err, ErrNonceUsed):
		return Verified{}, refuse("nonce already used")
	case err != nil:
		return Verified{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return Verified{KeyID: sp.keyID, Created: sp.created, Expires: sp.expires, Nonce: sp.nonce, PassPresent: passPresent}, nil
}

// checkDigest holds RFC 9530 for the profile: one Content-Digest, one member, sha-256, a 32-byte value equal to SHA-256 of the exact body bytes.
func checkDigest(h http.Header, body []byte) error {
	raw, err := one(h, ContentDigestHeader)
	if err != nil {
		return err
	}
	d, err := parseDictionary(raw)
	if err != nil || len(d) != 1 || d[0].key != "sha-256" || d[0].inner || d[0].item.bare.kind != sfBytes || len(d[0].item.params) != 0 {
		return refuse("content digest")
	}
	sum := sha256.Sum256(body)
	if subtle.ConstantTimeCompare(d[0].item.bare.b, sum[:]) != 1 {
		return refuse("content digest")
	}
	return nil
}

// targetURI is the configured origin with the request's path and query. A scheme or host the request names must be the configured one (A2214).
func (v *Verifier) targetURI(r *http.Request) (string, error) {
	if r.URL == nil || r.URL.Opaque != "" || r.URL.User != nil || r.URL.Fragment != "" {
		return "", refuse("target")
	}
	if r.URL.Scheme != "" && r.URL.Scheme != v.origin.Scheme {
		return "", refuse("the request names another scheme")
	}
	for _, h := range []string{r.URL.Host, r.Host} {
		if h != "" && !sameHost(h, v.origin) {
			return "", refuse("the request names another host")
		}
	}
	path := r.URL.EscapedPath()
	if path == "" {
		path = "/"
	}
	u := v.origin.Scheme + "://" + v.origin.Host + path
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		u += "?" + r.URL.RawQuery
	}
	return u, nil
}

// sameHost compares a host the request names with the configured one, the scheme's own port written or not (RFC 9110 §4.2.3).
func sameHost(h string, origin *url.URL) bool {
	h = strings.ToLower(h)
	def := map[string]string{"https": "443", "http": "80"}[origin.Scheme]
	return h == origin.Host || h == origin.Host+":"+def
}

// sigParams is the profile signature, as parsed.
type sigParams struct {
	components []string
	member     sfMember // the Signature-Input member, for @signature-params
	keyID      string
	created    int64
	expires    int64
	nonce      string
}

// profileSignature finds the one Signature-Input member tagged with the profile tag and its Signature value (RFC 9421 §3.2 steps 1 to 3).
func profileSignature(h http.Header) (sigParams, []byte, error) {
	inRaw, err := one(h, SignatureInputHeader)
	if err != nil {
		return sigParams{}, nil, err
	}
	sigRaw, err := one(h, SignatureHeader)
	if err != nil {
		return sigParams{}, nil, err
	}
	inputs, err := parseDictionary(inRaw)
	if err != nil {
		return sigParams{}, nil, refuse("Signature-Input")
	}
	values, err := parseDictionary(sigRaw)
	if err != nil {
		return sigParams{}, nil, refuse("Signature")
	}
	var found []sfMember
	for _, m := range inputs {
		if !m.inner {
			return sigParams{}, nil, refuse("Signature-Input")
		}
		for _, p := range m.params {
			if p.key == "tag" && p.val.kind == sfString && p.val.s == ProfileTag {
				found = append(found, m)
			}
		}
	}
	if len(found) != 1 {
		return sigParams{}, nil, refuse("exactly one profile signature")
	}
	sp, err := readParams(found[0])
	if err != nil {
		return sigParams{}, nil, err
	}
	for _, m := range values {
		if m.key != found[0].key {
			continue
		}
		if m.inner || m.item.bare.kind != sfBytes || len(m.item.params) != 0 || len(m.item.bare.b) != sigLen {
			return sigParams{}, nil, refuse("signature value")
		}
		return sp, m.item.bare.b, nil
	}
	return sigParams{}, nil, refuse("no signature value for the profile signature")
}

// readParams holds the closed lists of components and parameters.
func readParams(m sfMember) (sigParams, error) {
	sp := sigParams{member: m}
	for _, it := range m.list {
		if it.bare.kind != sfString || len(it.params) != 0 {
			return sigParams{}, refuse("covered component")
		}
		sp.components = append(sp.components, it.bare.s)
	}
	need := map[string]sfKind{"keyid": sfString, "created": sfInteger, "expires": sfInteger, "nonce": sfString, "tag": sfString}
	if len(m.params) != len(need) {
		return sigParams{}, refuse("parameters")
	}
	for _, p := range m.params {
		kind, ok := need[p.key]
		if !ok || p.val.kind != kind {
			return sigParams{}, refuse("parameters")
		}
		switch p.key {
		case "keyid":
			sp.keyID = p.val.s
		case "created":
			sp.created = p.val.i
		case "expires":
			sp.expires = p.val.i
		case "nonce":
			sp.nonce = p.val.s
		}
	}
	if sp.keyID == "" || sp.created < 0 || sp.expires < 0 || !nonceRe.MatchString(sp.nonce) {
		return sigParams{}, refuse("parameters")
	}
	return sp, nil
}

// covers holds the closed list of covered components: each of the profile's, the pass exactly when present, nothing else, each once.
func (sp sigParams) covers(passPresent bool) error {
	want := map[string]bool{}
	for _, c := range alwaysCovered {
		want[c] = true
	}
	if passPresent {
		want[passComponent] = true
	}
	seen := map[string]bool{}
	for _, c := range sp.components {
		if !want[c] || seen[c] {
			return refuse("covered components")
		}
		seen[c] = true
	}
	if len(seen) != len(want) {
		return refuse("covered components")
	}
	return nil
}

// signatureBase is RFC 9421 §2.5 for the profile's components, in the order the signer gave.
func signatureBase(r *http.Request, target string, sp sigParams) ([]byte, error) {
	var b strings.Builder
	for _, c := range sp.components {
		var val string
		switch c {
		case "@method":
			val = r.Method
		case "@target-uri":
			val = target
		default:
			v, err := one(r.Header, fieldOf[c])
			if err != nil {
				return nil, err
			}
			val = strings.Trim(v, " \t")
			if c == passComponent && val == "" {
				return nil, refuse("empty pass")
			}
		}
		if !printable(val) {
			return nil, refuse("component value")
		}
		b.WriteString(`"` + c + `": ` + val + "\n")
	}
	b.WriteString(`"@signature-params": ` + serializeInnerList(sp.member.list, sp.member.params))
	return []byte(b.String()), nil
}

// printable holds RFC 9421 §2.5 step 4 and §2.2: ASCII, no control characters (HTAB inside a field value aside).
func printable(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; (c < 0x20 && c != '\t') || c > 0x7e {
			return false
		}
	}
	return true
}

// lowS is the edge's one-spelling rule for a P-256 signature (as edge/session): s at most N/2.
func lowS(sig []byte) bool {
	return len(sig) == sigLen && new(big.Int).SetBytes(sig[sigLen/2:]).Cmp(lowSMax()) <= 0
}

// verifyP256SHA256 is RFC 9421 §3.3.4: SHA-256 of the base, ECDSA over P-256, the signature r then s as 32-byte big-endian integers.
func verifyP256SHA256(pub *ecdsa.PublicKey, base, sig []byte) bool {
	if pub == nil || pub.Curve != elliptic.P256() || len(sig) != sigLen {
		return false
	}
	sum := sha256.Sum256(base)
	return ecdsa.Verify(pub, sum[:], new(big.Int).SetBytes(sig[:sigLen/2]), new(big.Int).SetBytes(sig[sigLen/2:]))
}

// freshness is A1518's four rules (as Checker.fresh), on the injected clock's now.
func freshness(createdUnix, expiresUnix int64, window, skew time.Duration, now time.Time) error {
	created, expires := time.Unix(createdUnix, 0).UTC(), time.Unix(expiresUnix, 0).UTC()
	switch {
	case !expires.After(created):
		return refuse("expires is not after created")
	case expires.Sub(created) > window:
		return refuse("longer than the freshness window")
	case created.After(now.Add(skew)):
		return refuse("created in the future")
	case now.After(expires.Add(skew)):
		return refuse("expired")
	}
	return nil
}

// Peek reads the profile signature's keyid and signature value from h without verifying anything (release 2, the door): the door needs the keyid to find the
// registered key before Verify, and the value's hash for the Record of a refusal. Nothing Peek returns is trusted: Verify checks all of it.
func Peek(h http.Header) (keyID string, signature []byte, err error) {
	sp, sig, err := profileSignature(h)
	if err != nil {
		return "", nil, err
	}
	return sp.keyID, sig, nil
}
