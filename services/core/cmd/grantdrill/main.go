// Command grantdrill is the SEC-09 key-rotation drill for the Decision Grant key (REQ-SEC-005, INV-03, INV-25), on simulated time. Since SEC-20 the key is Trust's Ed25519 key: the drill
// signs with the Signer that trust/custody opens and verifies with the registry that Execution loads from the public key directory.
//
//	grantdrill --work DIR
//
// DIR is an existing, empty directory (a tmpfs in the Compose job). The command makes two synthetic seeds for the run, writes the three states an operator goes through as key directories (one
// key; the new key and the old; the new key alone, with the old key in the archive of retired public keys), opens each with the same code the core uses (trust/custody.Open for the
// signer, platform/sigverify/keydir.Load for the verifier), runs the drill and removes the files. Nothing but counts is printed: never a key, a file name's content or a grant. It also runs the
// unsafe rule once (the old key retired the moment the new one joins) and requires the drill to see valid grants rejected: a drill that cannot fail proves nothing.
//
// Exit codes: 0 the drill passed (0 valid grants rejected, 0 forged grants accepted, the control detected); 1 it did not; 2 it could not run (a bad argument, a system that cannot check key files).
// All keys and grants are SYNTHETIC; the clock is simulated.
package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/keydir"
	"github.com/Noemai-org/noema/services/core/trust/custody"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/grants/keyfiles"
)

const (
	exitPass   = 0
	exitFailed = 1
	exitCannot = 2

	seedBytes = ed25519.SeedSize
)

func main() { os.Exit(runCommand(os.Args[1:], os.Stdout, os.Stderr)) }

// mount writes the three states as key directories (a signing directory and a public directory each) and opens them as the core does. A state is opened once.
type mount struct {
	dirs   map[string]string
	states map[string]defender
	old    grants.Signer // the signer of the old key, from the first state: it forges with the retired key
}

func writeSeed(dir string, version string, seed []byte) error {
	return os.WriteFile(filepath.Join(dir, "trust.ed25519."+version+".key"), []byte(hex.EncodeToString(seed)+"\n"), 0o400)
}

// newMount writes the three states in a fixed order. On an error it still returns the mount with every directory made so far (Codex P2 on noema#708), so the caller's cleanup removes a
// partial write too; the error says only that it failed. The third state's archive names the old key as retired, with its public key, as an operator's step does.
func newMount(work string, oldSeed, newSeed []byte) (*mount, error) {
	m := &mount{dirs: map[string]string{}, states: map[string]defender{}}
	layout := []struct {
		name string
		keys map[string][]byte
	}{{"one", map[string][]byte{"1": oldSeed}}, {"both", map[string][]byte{"1": oldSeed, "2": newSeed}}, {"new", map[string][]byte{"2": newSeed}}}
	for _, d := range layout {
		dir := filepath.Join(work, d.name)
		if err := os.Mkdir(dir, 0o700); err != nil {
			return m, err
		}
		m.dirs[d.name] = dir
		for _, sub := range []string{"signing", "public"} {
			if err := os.Mkdir(filepath.Join(dir, sub), 0o700); err != nil {
				return m, err
			}
		}
		for version, seed := range d.keys {
			if err := writeSeed(filepath.Join(dir, "signing"), version, seed); err != nil {
				return m, err
			}
		}
	}
	pub := ed25519.NewKeyFromSeed(oldSeed).Public().(ed25519.PublicKey)
	archive := fmt.Sprintf("{\"key_id\":%q,\"public_key\":%q,\"status\":\"RETIRED\"}\n", oldID, hex.EncodeToString(pub))
	if err := os.WriteFile(filepath.Join(m.dirs["new"], "public", "archive.jsonl"), []byte(archive), 0o444); err != nil { // #nosec G306 -- the archive holds only public keys and is read-only on purpose (0444)
		return m, err
	}
	return m, nil
}

// cleanup removes every directory the mount made, whether or not the mount is complete. A nil mount has none.
func (m *mount) cleanup() {
	if m == nil {
		return
	}
	for _, dir := range m.dirs {
		_ = os.RemoveAll(dir)
	}
}

func (m *mount) load(name string) (defender, error) {
	if d, ok := m.states[name]; ok {
		return d, nil
	}
	signing, public := filepath.Join(m.dirs[name], "signing"), filepath.Join(m.dirs[name], "public")
	c, err := custody.Open(context.Background(), custody.Options{SigningDir: signing, PublicDir: public, MaxActive: 2})
	if err != nil {
		return defender{}, err
	}
	reg, err := keydir.Load(sigverify.IdentityTrust, public, keydir.Options{MaxActive: 2})
	if err != nil {
		return defender{}, err
	}
	v, err := grants.NewVerifier(reg)
	if err != nil {
		return defender{}, err
	}
	d := defender{signer: c.Signer(), verifier: v}
	m.states[name] = d
	if name == "one" {
		m.old = d.signer
	}
	return d, nil
}

// ring is the operator's order: the old key alone, then both, then (from retireAt) the new key alone with the old one archived.
func (m *mount) ring(retireAt time.Duration) ringAt {
	return func(at time.Duration) (defender, error) {
		switch {
		case at < overlap:
			return m.load("one")
		case at < retireAt:
			return m.load("both")
		default:
			return m.load("new")
		}
	}
}

func seed() ([]byte, error) {
	b := make([]byte, seedBytes)
	_, err := rand.Read(b)
	return b, err
}

func runCommand(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("grantdrill", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	work := fs.String("work", "", "an existing, empty directory for the synthetic key files")
	if err := fs.Parse(args); err != nil || *work == "" || fs.NArg() != 0 {
		_, _ = fmt.Fprintln(errw, "usage: grantdrill --work DIR (an existing, empty directory)")
		return exitCannot
	}
	entries, err := os.ReadDir(*work)
	if err != nil || len(entries) != 0 {
		_, _ = fmt.Fprintln(errw, "grantdrill: --work must be an existing, empty directory")
		return exitCannot
	}
	oldSeed, e1 := seed()
	newSeed, e2 := seed()
	_, attackerKey, e3 := ed25519.GenerateKey(rand.Reader)
	if err := errors.Join(e1, e2, e3); err != nil {
		_, _ = fmt.Fprintln(errw, "grantdrill: no random source")
		return exitCannot
	}
	m, err := newMount(*work, oldSeed, newSeed)
	defer m.cleanup()
	if err != nil {
		_, _ = fmt.Fprintln(errw, "grantdrill: cannot write the key files")
		return exitCannot
	}
	if _, err := m.load("one"); err != nil {
		if errors.Is(err, keyfiles.ErrUnsupported) {
			_, _ = fmt.Fprintln(errw, "grantdrill: key files cannot be checked on this system")
		} else {
			_, _ = fmt.Fprintln(errw, "grantdrill: the key files cannot be loaded")
		}
		return exitCannot
	}
	safeRetire := overlap + validity // the last grant signed by the old key was issued before the overlap, so it has expired by now
	attacker := func(id string) grants.Signer { return edSigner{id: id, priv: attackerKey} }
	safe, err := run(plan{ring: m.ring(safeRetire), retireAt: safeRetire, old: m.old, attacker: attacker})
	if err != nil {
		_, _ = fmt.Fprintln(errw, "grantdrill: the safe run could not complete")
		return exitCannot
	}
	control, err := run(plan{ring: m.ring(overlap), retireAt: overlap, old: m.old, attacker: attacker})
	if err != nil {
		_, _ = fmt.Fprintln(errw, "grantdrill: the control run could not complete")
		return exitCannot
	}
	_, _ = fmt.Fprintln(out, "grantdrill: SYNTHETIC keys and simulated time")
	_, _ = fmt.Fprintf(out, "safe rule (old key retired after its last grant expired): grants %d (old key %d, new key %d); checks %d; valid grants rejected %d; forgeries tried %d; forgeries accepted %d\n",
		safe.issued, safe.signedOld, safe.signedNew, safe.checks, safe.rejectedValid, safe.tried, safe.forgedAccepted)
	_, _ = fmt.Fprintf(out, "control (old key retired the moment the new one joined): valid grants rejected %d (must be above 0)\n", control.rejectedValid)
	problems := safe.failures()
	if control.rejectedValid == 0 {
		problems = append(problems, "the control rejected nothing: the drill cannot detect the operator mistake")
	}
	for _, p := range problems {
		_, _ = fmt.Fprintln(out, "FAIL:", p)
	}
	if len(problems) != 0 {
		return exitFailed
	}
	_, _ = fmt.Fprintln(out, "PASS: 0 valid grants rejected, 0 forged grants accepted")
	return exitPass
}
