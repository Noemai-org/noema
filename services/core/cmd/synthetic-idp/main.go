// Command synthetic-idp is the synthetic enterprise identity provider of the POC (PERD REQ-SEC-001; EDG-01): a development and benchmark
// tool, not part of the core image (the image builds ./cmd/core only). `keygen` makes an ES256 key pair; `issue` signs a session token
// the core's verifier accepts. The private key stays in a file only its owner can read and is never printed. Every key and token is
// SYNTHETIC. Time comes from platform/clock (INV-21).
package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// usrID is the PrincipalId of contracts/schemas/common.v1.json, anchored over the whole string (a trailing newline does not match): the sub this IdP mints is a
// usr_ ID so that a session's principal is a valid Intent Object principal_id as it stands (ruling A163, relayed). It is far inside the verifier's 128 bytes, which is
// not changed.
var usrID = regexp.MustCompile(`\Ausr_[0-9A-Za-z]{2,32}\z`)

const (
	privateFile = "private.pem"
	publicFile  = "public.pem"
	sigHalf     = 32
)

func main() {
	if err := run(os.Args[1:], os.Stdout, clock.System{}); err != nil {
		fmt.Fprintln(os.Stderr, "synthetic-idp:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer, clk clock.Clock) error {
	if len(args) == 0 {
		return errors.New("usage: synthetic-idp keygen -dir DIR | issue -key FILE -kid KID -aud AUD -tenant T -principal P -role R [-role R] -ttl D [-iss ISSUER] [-auth-ago D -amr M [-amr M] [-decision-id D -packet-hash H -binding-hash H]] | prepare -dir DIR -kid KID [-person T:usr_S:ROLE[:NAME]]... | serve -profile test|bench ...")
	}
	switch args[0] {
	case "keygen":
		return keygen(args[1:], out)
	case "issue":
		return issue(args[1:], out, clk)
	case "prepare":
		return prepare(args[1:], out, clk)
	case "serve":
		return serve(context.Background(), args[1:], out, clk)
	}
	return fmt.Errorf("unknown subcommand %q", args[0])
}

func keygen(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("keygen", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	dir := fs.String("dir", "", "directory to write private.pem and public.pem into")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dir == "" {
		return errors.New("keygen: -dir is required")
	}
	if err := os.MkdirAll(*dir, 0o700); err != nil {
		return fmt.Errorf("keygen: %w", err)
	}
	priv, pub := filepath.Join(*dir, privateFile), filepath.Join(*dir, publicFile)
	for _, p := range []string{priv, pub} {
		if _, err := os.Stat(p); err == nil {
			return fmt.Errorf("keygen: %s exists; a key is never replaced in place", p)
		}
	}
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return fmt.Errorf("keygen: %w", err)
	}
	pk8, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return fmt.Errorf("keygen: %w", err)
	}
	pkix, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		return fmt.Errorf("keygen: %w", err)
	}
	if err := writeNew(priv, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pk8}), 0o600); err != nil {
		return err
	}
	if err := writeNew(pub, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pkix}), 0o644); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "wrote", pub, "and the private key beside it")
	return err
}

// writeNew creates a file that must not exist, with the given mode.
func writeNew(path string, data []byte, mode os.FileMode) (err error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return fmt.Errorf("keygen: %w", err)
	}
	defer func() {
		if cerr := f.Close(); err == nil && cerr != nil {
			err = fmt.Errorf("keygen: %w", cerr)
		}
	}()
	if _, err = f.Write(data); err != nil {
		return fmt.Errorf("keygen: %w", err)
	}
	return nil
}

// approverAudience is the audience of the separate approval token (A828 item 4): a token an agent credential never receives, carrying auth_time and amr, which Trust reads only from the verified token.
// Only a token for the role approver may have it, and only such a token may carry auth_time and amr.
const approverAudience = "approver"

var amrValue = regexp.MustCompile(`\A[a-z][a-z0-9_-]{1,15}\z`)

// issuerClaim is the form of a named issuer: printable ASCII with no space, at most 256 long.
var issuerClaim = regexp.MustCompile(`\A[!-~]{1,256}\z`)

// maxAuthAge bounds how long before the token's issue time the approver may have authenticated (a step-up an hour ago is not a step-up).
const maxAuthAge = 24 * time.Hour

type roles []string

func (r *roles) String() string     { return strings.Join(*r, ",") }
func (r *roles) Set(v string) error { *r = append(*r, v); return nil }

func issue(args []string, out io.Writer, clk clock.Clock) error {
	fs := flag.NewFlagSet("issue", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	key := fs.String("key", "", "private key file (PKCS#8 PEM)")
	kid := fs.String("kid", "", "key identifier the core knows the public key by")
	aud := fs.String("aud", "", "audience (the core)")
	tenant := fs.String("tenant", "", "tenant")
	principal := fs.String("principal", "", "the principal (becomes sub)")
	ttl := fs.Duration("ttl", 0, "token lifetime")
	issuer := session.Issuer
	fs.Func("iss", "the issuer claim, printable characters with no space (default: the POC's own issuer); the login service's issuer when the core is set to it (A2222)", func(v string) error {
		if !issuerClaim.MatchString(v) {
			return errors.New("-iss is 1 to 256 printable characters with no space")
		}
		issuer = v
		return nil
	})
	authAgo := fs.Duration("auth-ago", -1, "approval token only: how long before now the approver authenticated (becomes auth_time)")
	var methods roles
	fs.Var(&methods, "amr", "approval token only: an authentication method (RFC 8176 style, e.g. pwd, otp, hwk), at least one")
	decision := addDecisionFlags(fs)
	var rs roles
	fs.Var(&rs, "role", "the one role of the token: customer, ops, approver or audit (ruling A1: exactly one)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *key == "" || *kid == "" || *aud == "" || *tenant == "" || !usrID.MatchString(*principal) || len(rs) != 1 || *ttl < time.Second || *ttl > session.CeilingLifetime {
		return errors.New("issue: -key, -kid, -aud, -tenant, -principal, exactly one -role, a -principal that is a usr_ ID (usr_ and 2 to 32 letters or digits) and a -ttl of at least one second and at most 15 minutes are all required")
	}
	for _, r := range rs {
		if _, ok := session.ParseRole(r); !ok {
			return fmt.Errorf("issue: %q is not a role", r)
		}
	}
	claims := map[string]any{}
	if *aud == approverAudience {
		if rs[0] != "approver" {
			return errors.New("issue: the approver audience is for the role approver only; agent credentials never receive it")
		}
		if *authAgo < 0 || *authAgo > maxAuthAge || len(methods) == 0 || len(methods) > 4 {
			return errors.New("issue: an approval token needs -auth-ago (0 to 24h) and one to four -amr values")
		}
		for i, m := range methods {
			if !amrValue.MatchString(m) {
				return errors.New("issue: an -amr value is a short lower-case method name")
			}
			for _, earlier := range methods[:i] {
				if earlier == m {
					return errors.New("issue: an -amr value is given once")
				}
			}
		}
	} else if *authAgo >= 0 || len(methods) > 0 {
		return errors.New("issue: -auth-ago and -amr belong to the approver audience only")
	}
	if err := decision.check(*aud == approverAudience); err != nil {
		return err
	}
	raw, err := os.ReadFile(*key)
	if err != nil {
		return fmt.Errorf("issue: cannot read the key: %w", err)
	}
	blk, _ := pem.Decode(raw)
	if blk == nil || blk.Type != "PRIVATE KEY" {
		return errors.New("issue: the key file is not a PKCS#8 PEM private key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
	if err != nil {
		return errors.New("issue: the key file does not hold a private key")
	}
	priv, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || priv.Curve != elliptic.P256() {
		return errors.New("issue: the key is not an ECDSA P-256 private key")
	}
	now := clk.Now()
	claims["sub"], claims["aud"], claims["iss"], claims["tenant_id"] = *principal, *aud, issuer, *tenant
	claims["roles"], claims["iat"], claims["exp"] = []string(rs), now.Unix(), now.Add(*ttl).Unix()
	if *aud == approverAudience {
		claims["auth_time"], claims["amr"] = now.Add(-*authAgo).Unix(), []string(methods)
		if err := decision.add(claims, clk); err != nil {
			return fmt.Errorf("issue: %w", err)
		}
	}
	tok, err := signJWT(priv, *kid, claims)
	if err != nil {
		return fmt.Errorf("issue: %w", err)
	}
	_, err = fmt.Fprintln(out, tok)
	return err
}
