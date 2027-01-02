package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
)

// The files, under the program's own folder. The public folder holds the one file the ops listener reads, <kid>.pem, and never another entry.
const (
	privateDir  = "operator"
	privateFile = "private.pem"
	ttlFile     = "ttl"
	publicDir   = "operator-keys"
	jtiBytes    = 16
	sigHalf     = 32
	othersMayBe = 0o077
)

// makeKey makes the key pair of a stack, once: a key that is there is kept, because a running listener knows it. The lifetime is written anew.
func makeKey(dir string, ttl time.Duration) error {
	priv, pub := filepath.Join(dir, privateDir), filepath.Join(dir, publicDir)
	if err := os.MkdirAll(priv, 0o700); err != nil {
		return fmt.Errorf("init: %w", err)
	}
	key, err := loadKey(dir)
	if errors.Is(err, fs.ErrNotExist) {
		key, err = newKey(filepath.Join(priv, privateFile))
	}
	if err != nil {
		return err
	}
	pkix, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return fmt.Errorf("init: %w", err)
	}
	if err := os.MkdirAll(pub, 0o755); err != nil { // #nosec G301 -- the public half of the key is readable by the listener, which runs as another user; it holds no private key
		return fmt.Errorf("init: %w", err)
	}
	if err := os.Chmod(pub, 0o755); err != nil { // #nosec G302 -- the listener runs as another user, so the public half of the key is world-readable on purpose; it holds no private key
		return fmt.Errorf("init: %w", err)
	}
	if err := replace(priv, filepath.Join(pub, kid+".pem"), pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pkix}), 0o644); err != nil {
		return err
	}
	return replace(priv, filepath.Join(priv, ttlFile), []byte(ttl.String()), 0o600)
}

func newKey(path string) (*ecdsa.PrivateKey, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("init: %w", err)
	}
	pk8, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("init: %w", err)
	}
	return key, replace(filepath.Dir(path), path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pk8}), 0o600)
}

// replace writes a file whole or not at all: it is made in the private folder and moved to its place.
func replace(work, path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(work, "new-*") // 0600
	if err != nil {
		return fmt.Errorf("init: %w", err)
	}
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), mode)
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name()) // the first error is the one that matters
		return fmt.Errorf("init: %w", err)
	}
	return nil
}

func loadKey(dir string) (*ecdsa.PrivateKey, error) {
	path := filepath.Join(dir, privateDir, privateFile)
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("the stack's key cannot be read: %w", err)
	}
	if info.Mode().Perm()&othersMayBe != 0 {
		return nil, errors.New("the stack's key can be read by others than its owner")
	}
	raw, err := os.ReadFile(path) // #nosec G304 -- the path is a file the operator names in the service's own configuration, never taken from a request
	if err != nil {
		return nil, fmt.Errorf("the stack's key cannot be read: %w", err)
	}
	blk, _ := pem.Decode(raw)
	if blk == nil {
		return nil, errors.New("the stack's key file holds no key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
	key, ok := parsed.(*ecdsa.PrivateKey)
	if err != nil || !ok || key.Curve != elliptic.P256() {
		return nil, errors.New("the stack's key file holds no ECDSA P-256 private key")
	}
	return key, nil
}

func readKey(dir string) (*ecdsa.PrivateKey, time.Duration, error) {
	key, err := loadKey(dir)
	if err != nil {
		return nil, 0, err
	}
	raw, err := os.ReadFile(filepath.Join(dir, privateDir, ttlFile)) // #nosec G304 -- the path is under the operator-named key directory; the file name is a constant
	if err != nil {
		return nil, 0, fmt.Errorf("the lifetime of a token cannot be read: %w", err)
	}
	ttl, err := time.ParseDuration(string(raw))
	if err != nil || !lifetimeValid(ttl) {
		return nil, 0, errLifetime
	}
	return key, ttl, nil
}

// claims are those of an operator token (trust/operator).
type claims struct {
	Iss         string   `json:"iss"`
	Aud         string   `json:"aud"`
	Sub         string   `json:"sub"`
	Tenant      string   `json:"tenant_id"`
	JTI         string   `json:"jti"`
	Iat         int64    `json:"iat"`
	Exp         int64    `json:"exp"`
	AuthTime    int64    `json:"auth_time"`
	AMR         []string `json:"amr"`
	Permissions []string `json:"permissions"`
	ActionHash  string   `json:"action_hash"`
}

// sign gives the claims a once-only id and signs them (ES256, the low half of the range, as the core wants it).
func sign(key *ecdsa.PrivateKey, c claims) (string, error) {
	id := make([]byte, jtiBytes)
	if _, err := rand.Read(id); err != nil {
		return "", err
	}
	c.JTI = hex.EncodeToString(id)
	head, err := json.Marshal(map[string]string{"alg": "ES256", "typ": "JWT", "kid": kid})
	if err != nil {
		return "", err
	}
	body, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding
	signing := enc.EncodeToString(head) + "." + enc.EncodeToString(body)
	sum := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, key, sum[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, sigHalf+sigHalf)
	r.FillBytes(sig[:sigHalf])
	session.LowS(s).FillBytes(sig[sigHalf:])
	return signing + "." + enc.EncodeToString(sig), nil
}
