package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig/sign"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// loadQualificationSigner loads the Ed25519 ring of the identity `qualification` from privDir (the composition root of the ops process is the one place that opens these private keys; the lint rule
// signing-ring-load allows a command under cmd/ to do this), publishes the public half of each key into pubDir (the directory the core reads, A2010), reads it back as the core does and signs
// and verifies a probe under the newest key. If the newest key is absent from the directory, is in its archive (retired or revoked) or is another key, it returns no signer: ops does not start with a key
// the core would not trust. Errors never repeat a key.
func loadQualificationSigner(privDir, pubDir string, maxActive int) (*sign.Signer, error) {
	ring, err := signing.LoadRing(qualsig.Identity, privDir, signing.Options{MaxActive: maxActive})
	if err != nil {
		return nil, err
	}
	pubs := ring.PublicKeys()
	for id, pub := range pubs {
		if err := publishPublicKey(pubDir, id, pub); err != nil {
			return nil, err
		}
	}
	ks, err := ring.SignerFor(signing.QualificationTag) // bound to the qualification tag (A2390b): it signs nothing else
	if err != nil {
		return nil, err
	}
	s, err := sign.New(ks, pubs[ks.KeyID()])
	if err != nil {
		return nil, err
	}
	v, err := qualsig.Load(pubDir, maxActive)
	if err != nil {
		return nil, err
	}
	probe := contracts.ConnectorQualificationRecordV1{SchemaVersion: "1.0", ConnectorId: "probe-conn", Command: "probe.cmd", Tier: contracts.ConnectorQualificationRecordV1TierC,
		QualifiedAt: "2026-01-01T00:00:00Z", ValidUntil: "2026-01-02T00:00:00Z", MissingGuarantees: []contracts.ConnectorQualificationRecordV1MissingGuaranteesItem{}, KitRunSha256: contracts.CommonV1Hash("sha256:" + strings.Repeat("0", 64))}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	raw, err := s.Seal(ctx, "probe", probe)
	if err != nil {
		return nil, fmt.Errorf("ops: the qualification signing key does not sign a probe: %w", err)
	}
	var back contracts.ConnectorQualificationRecordV1
	if err := back.UnmarshalJSON(raw); err != nil || v.Verify("probe", &back) != nil {
		return nil, errors.New("ops: the qualification signing key is not one the core's public directory trusts")
	}
	return s, nil
}

// probeTimeout bounds the start-up probe signature of loadQualificationSigner (a file key answers at once; a key service that does not stops the start).
const probeTimeout = 10 * time.Second

// publishStep is called after each step of publishPublicKey. It does nothing; a test replaces it to stop the process at a step, as a crash would (A2225).
var publishStep = func(step string) {}

// publishPublicKey writes `<keyID>.pub` (the public key as 64 lower-case hex characters and a line feed, mode 0444) into dir. A file already there must hold exactly this key, so a restart
// publishes the same key again; another key under the same name, a link or any other file stops the start (never overwritten, A2010).
//
// The file appears whole or not at all (A2225): the key is written to a temporary file in the same directory, flushed, and then linked to its name, which fails if the name is taken. A crash
// at any step leaves either no `.pub` file or the whole one, and at most a temporary file whose name ends in neither `.pub` nor `.key`, so the core's reader (which refuses a malformed `.pub`)
// never sees a partial key and the next start publishes again. A temporary file left by a crash is removed and made again by the next start.
func publishPublicKey(dir, keyID string, pub []byte) error {
	want := []byte(hex.EncodeToString(pub) + "\n")
	path := filepath.Join(dir, keyID+".pub")
	if err := checkPublished(path, keyID, want); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	tmp := filepath.Join(dir, "."+keyID+".publishing")
	// A temporary file left by a crash is mode 0444, which its owner cannot open for writing: it is removed (a link there is removed, never followed) and created afresh.
	if err := os.Remove(tmp); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("ops: the public key of %s cannot be published", keyID)
	}
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o444)
	if err != nil {
		return fmt.Errorf("ops: the public key of %s cannot be published", keyID)
	}
	publishStep("temp-created")
	if _, err := f.Write(want); err != nil {
		_ = f.Close()
		return fmt.Errorf("ops: the public key of %s cannot be written", keyID)
	}
	publishStep("temp-written")
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return fmt.Errorf("ops: the public key of %s cannot be written", keyID)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("ops: the public key of %s cannot be written", keyID)
	}
	publishStep("temp-synced")
	if err := os.Link(tmp, path); err != nil {
		if errors.Is(err, os.ErrExist) {
			// another start published first: it must be exactly this key
			if cerr := checkPublished(path, keyID, want); cerr != nil {
				return cerr
			}
			_ = os.Remove(tmp)
			return nil
		}
		return fmt.Errorf("ops: the public key of %s cannot be published", keyID)
	}
	// The temporary name is shared by every publisher of this key ID, so a second publisher may have replaced the file between this one's sync and its link: what was linked is then the other's key. The
	// published file is read back, and a publisher whose own key is not what stands there fails (A2225; the loser fails, the file is the winner's whole).
	if cerr := checkPublished(path, keyID, want); cerr != nil {
		return cerr
	}
	publishStep("linked")
	if err := os.Remove(tmp); err != nil {
		return fmt.Errorf("ops: the public key of %s cannot be published", keyID)
	}
	publishStep("temp-removed")
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync() // a directory flush is best effort: the link is already whole, and a crash before it is the same as a crash before the link
		_ = d.Close()
	}
	publishStep("dir-synced")
	return nil
}

// checkPublished is nil when path holds exactly want, os.ErrNotExist when nothing stands there, and an error naming the key when a link, another file or another key does.
func checkPublished(path, keyID string, want []byte) error {
	g, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return os.ErrNotExist
	}
	if err != nil {
		return fmt.Errorf("ops: a file stands where the public key of %s goes and is not a regular file", keyID)
	}
	defer func() { _ = g.Close() }() // read-only
	have, err := io.ReadAll(io.LimitReader(g, int64(len(want))+1))
	if err != nil || !bytes.Equal(have, want) {
		return fmt.Errorf("ops: another key already stands under the name of %s", keyID)
	}
	return nil
}

// qualificationProvisioner signs and stores a connector qualification record (EXE-15; REQ-OPS-006, REQ-SEC-004; INV-12, INV-34; A1024, A1046, A2010). It is the one place a qualification record is
// signed: the ops process holds the signing ring, and the core's Execution holds only public keys. The record is first checked against the evidence it carries (connector.Check, with the injected
// clock), so a tier is never raised by a request. It is then sealed, for the tenant of the call, under the newest Ed25519 key and stored through the definer function
// connector_qualification_provision(bytea), as the tenant's own admin emitter login: the tenant is the login's, never an argument, and the database checks that each column is its member of the
// signed bytes. Nothing is signed or stored for a record that fails a check, and nothing is stored from a signer that errors or lies.
//
// It writes no Record event: the chain writer is still on record-event.v3 and refuses the v4 types that name a qualification (CONNECTOR_QUALIFIED). The table is insert-only and carries the
// record's own hash; the event is a follow-up of the chain's move to v4 (see status/EXE-15.md).
type qualificationProvisioner struct {
	Logins  controlplane.Logins
	Signer  *sign.Signer
	Clock   clock.Clock
	Timeout time.Duration
}

var _ opslistener.QualificationProvisioner = (*qualificationProvisioner)(nil)

// Postgres error classes the provisioner tells apart: a unique violation is a record already stored; a check violation is a record the table's own checks refuse (the columns are tied to the
// signed bytes). Any other error, a missing privilege included, is an internal failure and carries no detail to the caller.
const (
	pgUniqueViolation = "23505"
	pgCheckViolation  = "23514"
)

// Provision implements opslistener.QualificationProvisioner. An error carries no tenant, connector or record content (AGENT-13).
func (p *qualificationProvisioner) Provision(ctx context.Context, tenantID string, r contracts.ConnectorQualificationRecordV1, c controlplane.Caller) error {
	if p == nil || p.Logins == nil || p.Signer == nil || p.Clock == nil || p.Timeout <= 0 {
		return errors.New("ops: the qualification provisioner is not configured")
	}
	if c.Role != controlplane.RoleAdmin || c.PrincipalID == "" {
		return controlplane.ErrCaller
	}
	if err := connector.Check(&r, p.Clock.Now()); err != nil {
		return fmt.Errorf("%w: %w", opslistener.ErrQualificationRefused, err)
	}
	b, err := p.Logins.For(tenantID)
	if err != nil {
		return opslistener.ErrQualificationNoTenant
	}
	sealCtx, cancelSeal := context.WithTimeout(ctx, p.Timeout)
	defer cancelSeal()
	raw, err := p.Signer.Seal(sealCtx, tenantID, r)
	if err != nil {
		return fmt.Errorf("ops: the record cannot be sealed: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, p.Timeout)
	defer cancel()
	tx, err := b.Begin(ctx)
	if err != nil {
		return fmt.Errorf("ops: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT connector_qualification_provision($1)`, raw); err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) {
			switch pg.Code {
			case pgUniqueViolation:
				return opslistener.ErrQualificationExists
			case pgCheckViolation:
				return opslistener.ErrQualificationRefused
			}
		}
		return fmt.Errorf("ops: provision: %w", err)
	}
	return tx.Commit(ctx)
}
