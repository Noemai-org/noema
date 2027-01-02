// Command qualsign prepares, signs and verifies the records the Founder signs (SEC-21, A2010; OD-P-158: signing is human-only, so this tool is run by the Founder and never by an agent). Standard library only.
//
//	qualsign bytes  -kind K -in body.jcs [-out message.bin]       the exact bytes that are signed: tag || body, with their SHA-256 and length
//	qualsign sign   -kind K -key FILE -key-id ID -in body.jcs      the signature, 128 lowercase hex characters, on standard output
//	qualsign pub    -key FILE -key-id ID                           the public key, 64 hex characters (publish this; it is not secret)
//	qualsign verify -kind K -pub FILE -in body.jcs -sig HEX        VERIFIED and exit 0, or a refusal and exit 1
//
// The key is a file holding the 32-byte Ed25519 seed as 64 hex characters, mode 0400 or 0600, read once and never printed. Signing goes through the Signer interface, which is the shape of a key service: a file
// signer and a managed-key signer are two implementations of it.
package main

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"
)

// tags is the table of what may be signed. A kind with no entry is refused. The label is byte-exact, including its newline: it is the domain separation of the signature (signing.QualificationTag in the core).
var tags = map[string]string{
	"connector-qualification": "noema/connector-qualification/v2\n",
	"soak-qualification":      "noema/soak-qualification/v1\n",
	"model-qualification":     "noema/model-qualification/v1\n",
	"release-attestation":     "noema/release-attestation/v1\n",
}

var sigRe = regexp.MustCompile(`^[0-9a-f]{128}$`)

func message(kind string, body []byte) ([]byte, error) {
	tag, ok := tags[kind]
	if !ok {
		return nil, fmt.Errorf("no signing tag is defined for %q", kind)
	}
	return append([]byte(tag), body...), nil
}

// Signer is the shape of a key service: it signs a message and names its key. It never returns the key.
type Signer interface {
	KeyID() string
	Sign(ctx context.Context, msg []byte) ([]byte, error)
}

type fileSigner struct {
	id   string
	priv ed25519.PrivateKey
}

func (f *fileSigner) KeyID() string { return f.id }

func (f *fileSigner) Sign(ctx context.Context, msg []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return ed25519.Sign(f.priv, msg), nil
}

func readRegular(path string) ([]byte, os.FileMode, error) {
	st, err := os.Lstat(path) // #nosec G703 -- the path is the file the Founder names on the command line; the tool only reads it
	if err != nil {
		return nil, 0, err
	}
	if !st.Mode().IsRegular() {
		return nil, 0, errors.New("not a regular file")
	}
	raw, err := os.ReadFile(path) // #nosec G304,G703 -- the path is the key file the Founder names on the command line
	return raw, st.Mode().Perm(), err
}

func loadFileKey(path, id string) (Signer, error) {
	raw, mode, err := readRegular(path)
	if err != nil {
		return nil, fmt.Errorf("key file: %w", err)
	}
	if mode&0o077 != 0 {
		return nil, errors.New("key file: readable by group or others (mode must be 0400 or 0600)")
	}
	seed, err := hex.DecodeString(strings.TrimSuffix(string(raw), "\n"))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("key file: not a 32-byte seed in hex")
	}
	return &fileSigner{id: id, priv: ed25519.NewKeyFromSeed(seed)}, nil
}

func sign(ctx context.Context, s Signer, kind string, body []byte) (string, error) {
	msg, err := message(kind, body)
	if err != nil {
		return "", err
	}
	sig, err := s.Sign(ctx, msg)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(sig), nil
}

func verify(pub []byte, kind string, body []byte, sigHex string) bool {
	msg, err := message(kind, body)
	if err != nil || len(pub) != ed25519.PublicKeySize || !sigRe.MatchString(sigHex) {
		return false
	}
	sig, err := hex.DecodeString(sigHex)
	return err == nil && ed25519.Verify(pub, msg, sig)
}

func run(args []string, out, errw io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errw, "usage: qualsign bytes|sign|verify (see the runbook)")
		return 2
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	fs.SetOutput(errw)
	kind := fs.String("kind", "", "what is signed (connector-qualification)")
	in := fs.String("in", "", "the body: canonical JSON, exactly the bytes after the tag")
	outFile := fs.String("out", "", "bytes: write the message here")
	keyFile := fs.String("key", "", "sign: the seed file")
	keyID := fs.String("key-id", "", "sign: the key ID, for example qualification.ed25519.1")
	pubFile := fs.String("pub", "", "verify: the public key file, 64 hex characters")
	sigHex := fs.String("sig", "", "verify: the signature")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if args[0] == "pub" {
		s, err := loadFileKey(*keyFile, *keyID)
		if err != nil {
			fmt.Fprintf(errw, "qualsign: %v\n", err)
			return 2
		}
		fmt.Fprintln(out, hex.EncodeToString(s.(*fileSigner).priv.Public().(ed25519.PublicKey)))
		return 0
	}
	body, _, err := readRegular(*in)
	if err != nil {
		fmt.Fprintf(errw, "qualsign: body: %v\n", err)
		return 2
	}
	switch args[0] {
	case "bytes":
		msg, err := message(*kind, body)
		if err != nil {
			fmt.Fprintf(errw, "qualsign: %v\n", err)
			return 2
		}
		if *outFile != "" {
			if err := os.WriteFile(*outFile, msg, 0o600); err != nil { // #nosec G703 -- the output path is named by the Founder on the command line
				fmt.Fprintf(errw, "qualsign: %v\n", err)
				return 2
			}
		}
		fmt.Fprintf(out, "message: length %d, sha256 %x\n", len(msg), sha256.Sum256(msg))
		return 0
	case "sign":
		s, err := loadFileKey(*keyFile, *keyID)
		if err != nil {
			fmt.Fprintf(errw, "qualsign: %v\n", err)
			return 2
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		sig, err := sign(ctx, s, *kind, body)
		if err != nil {
			fmt.Fprintf(errw, "qualsign: %v\n", err)
			return 2
		}
		fmt.Fprintln(out, sig)
		return 0
	case "verify":
		raw, _, err := readRegular(*pubFile)
		pub, derr := hex.DecodeString(strings.TrimSuffix(string(raw), "\n"))
		if err != nil || derr != nil {
			fmt.Fprintln(errw, "qualsign: the public key file is not 64 hex characters")
			return 2
		}
		if !verify(pub, *kind, body, *sigHex) {
			fmt.Fprintln(errw, "qualsign: NOT VERIFIED")
			return 1
		}
		fmt.Fprintln(out, "VERIFIED")
		return 0
	}
	fmt.Fprintf(errw, "qualsign: unknown command %q\n", args[0])
	return 2
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
