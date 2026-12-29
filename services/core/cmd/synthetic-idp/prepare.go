package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// prepare.go: `synthetic-idp prepare` (A2222): makes, in one directory, the files the core, the console and `serve` read: the key pair, the key set (JWKS), the directory credential, the console client's
// secret, the group-to-role file and the registry of SYNTHETIC people, and, for names given, a self-signed TLS pair. Keys and secrets are made at this step, here and never committed, and a key or
// a secret that exists is never replaced (a rerun keeps them and rewrites only the key set, the group-role file and the registry). Nothing secret is printed. Everything is SYNTHETIC.

const (
	jwksFile       = "jwks.json"
	credentialFile = "directory.credential"
	secretFile     = "client.secret"
	groupRolesFile = "group_roles.json"
	usersFile      = "users.json"
	tlsCertFile    = "tls.crt"
	tlsKeyFile     = "tls.key"
	credentialSize = 32
)

// sessionRoles are the four roles a session may carry (ruling A1), by their wire names.
var sessionRoles = []session.Role{session.RoleEndUser, session.RoleOps, session.RoleApprover, session.RoleAudit}

var kidRe = regexp.MustCompile(`\A[A-Za-z0-9._-]{1,64}\z`)

type listFlag []string

func (l *listFlag) String() string     { return strings.Join(*l, ",") }
func (l *listFlag) Set(v string) error { *l = append(*l, v); return nil }

func prepare(args []string, out io.Writer, clk clock.Clock) error {
	fs := flag.NewFlagSet("prepare", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	dir := fs.String("dir", "", "the directory to write into (created at mode 0700)")
	kid := fs.String("kid", "", "the key identifier of the key set")
	var persons, sans listFlag
	fs.Var(&persons, "person", "a SYNTHETIC person: TENANT:usr_SUBJECT:ROLE[:NAME] (repeatable)")
	fs.Var(&sans, "tls-san", "a name or address the TLS certificate is for (repeatable); with -tls-valid-for")
	validFor := fs.Duration("tls-valid-for", 0, "how long the TLS certificate lives; with -tls-san")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("prepare: %w", err)
	}
	if fs.NArg() != 0 || *dir == "" || !kidRe.MatchString(*kid) {
		return errors.New("prepare: -dir and a -kid of letters, digits, dot, dash and underscore are required")
	}
	if (len(sans) > 0) != (*validFor > 0) {
		return errors.New("prepare: -tls-san and -tls-valid-for are given together or not at all")
	}
	users, err := personsToUsers(persons)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*dir, 0o700); err != nil {
		return fmt.Errorf("prepare: %w", err)
	}
	key, err := ensureKeyPair(*dir)
	if err != nil {
		return err
	}
	jwks, err := json.Marshal(map[string]any{"keys": []any{map[string]any{"kty": "EC", "crv": "P-256", "kid": *kid, "use": "sig", "alg": "ES256",
		"x": base64.RawURLEncoding.EncodeToString(key.X.FillBytes(make([]byte, 32))), "y": base64.RawURLEncoding.EncodeToString(key.Y.FillBytes(make([]byte, 32)))}}})
	if err != nil {
		return fmt.Errorf("prepare: %w", err)
	}
	roleMap := map[string]string{}
	for _, r := range sessionRoles {
		roleMap[string(r)] = string(r) // each role is its own group: the group names of the bench are the role names
	}
	roles, err := json.Marshal(roleMap)
	if err != nil {
		return fmt.Errorf("prepare: %w", err)
	}
	reg, err := json.Marshal(users)
	if err != nil {
		return fmt.Errorf("prepare: %w", err)
	}
	if _, err := ParseUsers(reg); err != nil {
		return err
	}
	if err := ensureSecret(filepath.Join(*dir, credentialFile), 0o644); err != nil {
		return err
	}
	if err := ensureSecret(filepath.Join(*dir, secretFile), 0o600); err != nil {
		return err
	}
	for _, f := range []struct {
		name string
		data []byte
	}{{jwksFile, jwks}, {groupRolesFile, roles}, {usersFile, reg}} {
		if err := replaceFile(filepath.Join(*dir, f.name), append(f.data, '\n'), 0o644); err != nil {
			return err
		}
	}
	if len(sans) > 0 {
		if err := ensureTLS(*dir, sans, *validFor, clk.Now()); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(out, "prepared %s: %s, %s, %s, %s, %s, %s (SYNTHETIC; no secret is printed)\n", *dir, privateFile, jwksFile, credentialFile, secretFile, groupRolesFile, usersFile)
	return err
}

// personsToUsers reads the -person values into a registry.
func personsToUsers(persons []string) (Users, error) {
	u := Users{Label: syntheticLabel, Tenants: map[string]map[string]Person{}}
	for _, p := range persons {
		parts := strings.SplitN(p, ":", 4)
		if len(parts) < 3 {
			return Users{}, errors.New("prepare: a -person is TENANT:usr_SUBJECT:ROLE[:NAME]")
		}
		tenant, sub, role := parts[0], parts[1], parts[2]
		name := sub
		if len(parts) == 4 {
			name = parts[3]
		}
		if _, ok := session.ParseRole(role); !ok {
			return Users{}, errors.New("prepare: a -person's role is one of the four roles of a session")
		}
		if u.Tenants[tenant] == nil {
			u.Tenants[tenant] = map[string]Person{}
		}
		if _, dup := u.Tenants[tenant][sub]; dup {
			return Users{}, errors.New("prepare: a person is given twice")
		}
		u.Tenants[tenant][sub] = Person{Name: name, Active: true, Groups: []string{role}, AMR: []string{"pwd"}}
	}
	return u, nil
}

// ownerOnly refuses a secret file that is not a regular file the group and others cannot touch: a key that others can read has been exposed.
func ownerOnly(path string) error {
	st, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("cannot read %s: %w", filepath.Base(path), err)
	}
	if !st.Mode().IsRegular() || st.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("%s must be a regular file only its owner can touch", filepath.Base(path))
	}
	return nil
}

// loadPrivateKey reads an ECDSA P-256 PKCS#8 PEM private key from a file only its owner can touch.
func loadPrivateKey(path string) (*ecdsa.PrivateKey, error) {
	if err := ownerOnly(path); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read the key: %w", err)
	}
	blk, _ := pem.Decode(raw)
	if blk == nil || blk.Type != "PRIVATE KEY" {
		return nil, errors.New("the key file is not a PKCS#8 PEM private key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
	if err != nil {
		return nil, errors.New("the key file does not hold a private key")
	}
	k, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || k.Curve != elliptic.P256() {
		return nil, errors.New("the key is not an ECDSA P-256 private key")
	}
	return k, nil
}

// ensureKeyPair reads the key pair of the directory, or makes it when neither half exists. A public half that is not the private key's is an error: a key is never replaced in place.
func ensureKeyPair(dir string) (*ecdsa.PrivateKey, error) {
	priv, pub := filepath.Join(dir, privateFile), filepath.Join(dir, publicFile)
	_, errPriv := os.Lstat(priv)
	_, errPub := os.Lstat(pub)
	switch {
	case errPriv != nil && errPub != nil:
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, fmt.Errorf("prepare: %w", err)
		}
		pk8, err := x509.MarshalPKCS8PrivateKey(k)
		if err != nil {
			return nil, fmt.Errorf("prepare: %w", err)
		}
		pkix, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
		if err != nil {
			return nil, fmt.Errorf("prepare: %w", err)
		}
		if err := writeNew(priv, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pk8}), 0o600); err != nil {
			return nil, err
		}
		if err := writeNew(pub, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pkix}), 0o644); err != nil {
			return nil, err
		}
		return k, nil
	case errPriv != nil || errPub != nil:
		return nil, errors.New("prepare: one half of the key pair exists and the other does not; a key is never replaced in place")
	}
	k, err := loadPrivateKey(priv)
	if err != nil {
		return nil, fmt.Errorf("prepare: %w", err)
	}
	raw, err := os.ReadFile(pub)
	if err != nil {
		return nil, fmt.Errorf("prepare: %w", err)
	}
	have, err := session.ParsePublicKeyPEM(raw)
	if err != nil || have.X.Cmp(k.X) != 0 || have.Y.Cmp(k.Y) != 0 {
		return nil, errors.New("prepare: the public key is not the private key's")
	}
	return k, nil
}

// ensureSecret keeps a secret file that exists and makes one of 32 random bytes when it does not. The file holds the secret once, in URL-safe base64, and a newline.
func ensureSecret(path string, mode os.FileMode) error {
	if raw, err := os.ReadFile(path); err == nil {
		if len(bytes.TrimSpace(raw)) < credentialSize {
			return fmt.Errorf("prepare: %s exists and is too short to be a secret", filepath.Base(path))
		}
		return nil
	}
	b := make([]byte, credentialSize)
	if _, err := rand.Read(b); err != nil {
		return fmt.Errorf("prepare: %w", err)
	}
	return writeNew(path, []byte(base64.RawURLEncoding.EncodeToString(b)+"\n"), mode)
}

// replaceFile writes a file next to its place and renames it over, so a reader sees the old file or the new one and never half of one.
func replaceFile(path string, data []byte, mode os.FileMode) error {
	tmp := path + ".new"
	_ = os.Remove(tmp)
	if err := writeNew(tmp, data, mode); err != nil {
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		return fmt.Errorf("prepare: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("prepare: %w", err)
	}
	return nil
}

// ensureTLS makes a self-signed TLS pair for the names given, once: an existing pair is kept.
func ensureTLS(dir string, names []string, life time.Duration, now time.Time) error {
	crtPath, keyPath := filepath.Join(dir, tlsCertFile), filepath.Join(dir, tlsKeyFile)
	_, e1 := os.Lstat(crtPath)
	_, e2 := os.Lstat(keyPath)
	if e1 == nil && e2 == nil {
		return nil
	}
	if e1 == nil || e2 == nil {
		return errors.New("prepare: one half of the TLS pair exists and the other does not")
	}
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return fmt.Errorf("prepare: %w", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return fmt.Errorf("prepare: %w", err)
	}
	sort.Strings(names)
	tpl := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "synthetic-idp SYNTHETIC"}, NotBefore: now.UTC(), NotAfter: now.UTC().Add(life), KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true}
	for _, n := range names {
		if ip := net.ParseIP(n); ip != nil {
			tpl.IPAddresses = append(tpl.IPAddresses, ip)
		} else if n != "" && !hasSpaceOrControl(n) {
			tpl.DNSNames = append(tpl.DNSNames, n)
		} else {
			return errors.New("prepare: a -tls-san is a host name or an address")
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &k.PublicKey, k)
	if err != nil {
		return fmt.Errorf("prepare: %w", err)
	}
	pk8, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return fmt.Errorf("prepare: %w", err)
	}
	if err := writeNew(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pk8}), 0o600); err != nil {
		return err
	}
	return writeNew(crtPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644)
}
