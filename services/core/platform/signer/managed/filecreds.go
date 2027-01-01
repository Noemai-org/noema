package managed

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"time"
)

// ErrNoCredentialFile is returned when the credential file is missing, not a regular file, readable by others, or not in the format. No error of this package carries what the file holds (A2132).
var ErrNoCredentialFile = errors.New(errPrefix + "the credential file cannot be used")

// FileCredentials is a CredentialSource that reads the credentials of one power's principal from a file the platform mounts and refreshes (A2132): the platform's workload identity or a short-lived
// session writes the file, and it is read again for every signature, so a refreshed credential is used at once and nothing is held in memory between calls. The path is the only thing configured; a
// key never comes from the repository, an image, an environment file or chat. The file is JSON with the members access_key_id, secret_access_key, session_token, issued_at and expires_at (RFC 3339);
// a member the format does not name is refused. A file with an expires_at must carry issued_at, so the age of the credential is known. Whether a credential is acceptable (its end, its age, a long-lived
// key for a real tenant) is decided in one place, Signer.credentials.
type FileCredentials struct{ path string }

// NewFileCredentials names the mounted file. It reads nothing.
func NewFileCredentials(path string) *FileCredentials { return &FileCredentials{path: path} }

type credentialFile struct {
	AccessKeyID     string `json:"access_key_id"`
	SecretAccessKey string `json:"secret_access_key"`
	SessionToken    string `json:"session_token"`
	IssuedAt        string `json:"issued_at"`
	ExpiresAt       string `json:"expires_at"`
}

// maxCredentialFileBytes bounds the read; a credential document is a few hundred bytes. It is a bound on a read, not a safety limit of the product.
const maxCredentialFileBytes = 16 << 10

// Credentials reads the file now.
func (f *FileCredentials) Credentials(ctx context.Context) (Credentials, error) {
	if err := ctx.Err(); err != nil {
		return Credentials{}, err
	}
	fh, err := os.Open(f.path)
	if err != nil {
		return Credentials{}, ErrNoCredentialFile
	}
	defer fh.Close()
	st, err := fh.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0o077 != 0 {
		return Credentials{}, ErrNoCredentialFile
	}
	raw, err := io.ReadAll(io.LimitReader(fh, maxCredentialFileBytes+1))
	if err != nil || len(raw) == 0 || len(raw) > maxCredentialFileBytes {
		return Credentials{}, ErrNoCredentialFile
	}
	var d credentialFile
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil || dec.More() {
		return Credentials{}, ErrNoCredentialFile
	}
	if d.AccessKeyID == "" || d.SecretAccessKey == "" {
		return Credentials{}, ErrNoCredentialFile
	}
	c := Credentials{AccessKeyID: d.AccessKeyID, SecretAccessKey: d.SecretAccessKey, SessionToken: d.SessionToken}
	if d.IssuedAt != "" {
		if c.Issued, err = time.Parse(time.RFC3339, d.IssuedAt); err != nil {
			return Credentials{}, ErrNoCredentialFile
		}
	}
	if d.ExpiresAt != "" {
		if c.Expires, err = time.Parse(time.RFC3339, d.ExpiresAt); err != nil || c.Issued.IsZero() || !c.Expires.After(c.Issued) {
			return Credentials{}, ErrNoCredentialFile
		}
	}
	return c, nil
}
