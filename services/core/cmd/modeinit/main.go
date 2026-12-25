// Command modeinit gives a tenant its initial capability modes, once, without a code change (TRU-22, P1; REQ-TRU-017, REQ-AUD-001, REQ-SEC-004; INV-12; SoT v1.18 §39: "a capability is inactive until
// enabled"; docs/design/operator-role.md). It is the provisioning path; it is not a way round the audit trail.
//
//	modeinit --tenant ID --operator-key-dir DIR --operator-issuer ISSUER --operator-max-lifetime-seconds N --operator-skew-seconds N \
//	  [--operator-stepup-max-age-seconds N --operator-stepup-allowed-amr LIST --operator-stepup-possession-amr LIST] --dsn-file FILE --key-dir DIR --key-max-active N --pack-dir DIR --pack-manifest FILE --pack-max-bytes N --evidence-dir DIR --modes-file FILE
//
// It reads a JSON array of mode-change-request.v1 and gives each capability it names its first setting through the SAME store an operator uses (modestore.Seed, which is modestore.Set for a capability that
// has no setting), under the SAME rules (modes.Decide: the caps, no GOVERNED on a real tenant without a committed evidence record, no raise while the kill switch is on), and writes the
// SAME Record event (CONFIG_CHANGED, written by `admin`) by the operator whose token was verified for that setting. Nothing here sets a mode a file does not name: there is no default mode, never GOVERNED by default, and loading a pack
// activates nothing. A capability that already has a setting is left exactly as it is, so provisioning never overrides an operator.
//
// Before the modes it records, once, that the tenant's handoffs stay in the operator console (handoffs.go; TRU-25, A2046), by the operator of the first setting and with the same kind of event. A tenant that has a setting
// keeps it, and a mode that is refused afterwards does not undo it.
//
// Who sets the modes (INV-12, A2209): the operator whose token the command verified, never a name it was given. Standard input holds one operator token for each setting of the file, one on a line and in the
// file's order: the tokens the mode route takes, from the same identity provider, each for this tenant and exactly that setting, once only. The person, the permission and the strength of the login are what the
// token says. The step-up policy is the Founders' data and has no default: with none, every raise is refused. All the tokens are verified before anything is opened, and one that is refused stops the run.
//
// Running it also takes the tenant's admin emitter login (a DSN file, mode 0400) and the admin signing keys, as the ops process holds them. The tenant's class, real or synthetic, is NOT set here: it is
// provisioning data only the migrating role writes (migration 0106), so a run cannot make its own tenant synthetic.
//
// Nothing secret is an argument: the DSN and the keys are files and the tokens are on standard input. Output: on success one JSON line with two counts and nothing else. When the exit code is not 0, nothing on stdout and a fixed sentence on
// stderr that names no path, DSN or value. Exit codes: 0 done (or already done); 1 refused by the rules (the sentence names the capability and the closed refusal code); 2 usage or a modes file that
// cannot be used; 3 the command could not run.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modesource"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/grants/keyfiles"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
)

const (
	exitDone    = 0
	exitRefused = 1
	exitUsage   = 2
	exitFailure = 3

	// runTimeout bounds the whole run and opTimeout one change. Operating limits of this command, not safety thresholds.
	runTimeout = 2 * time.Minute
	opTimeout  = 30 * time.Second

	adminIdentity = "admin"
	dsnMaxBytes   = 4096
)

func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }

// openFunc opens the store of one run and the way to close what it opened. A test passes its own.
type openFunc func(ctx context.Context, s settings) (*modestore.Store, func(), error)

func run(args []string, in io.Reader, out, errw io.Writer) int {
	return runWith(args, in, out, errw, outside{open: openStore, readSeeds: readSeedFile, clock: clock.System{}})
}

// outside is what a run reads the world through.
type outside struct {
	open      openFunc
	readSeeds func(string) ([]byte, error)
	clock     clock.Clock
}

// say writes one diagnostic line. The exit code and the result line carry the outcome, so a failed write is reported nowhere else (it is the last channel).
func say(errw io.Writer, line string) { _, _ = fmt.Fprintln(errw, line) }

func runWith(args []string, in io.Reader, out, errw io.Writer, w outside) int {
	s, ok := parseArgs(args)
	if !ok {
		say(errw, "modeinit: "+usage)
		return exitUsage
	}
	// The whole file is read and checked before anything is opened: a file with one bad item sets nothing.
	raw, err := w.readSeeds(s.modesFile)
	if err != nil {
		say(errw, "modeinit: the modes file cannot be used")
		return exitUsage
	}
	seeds, err := parseSeeds(raw)
	if err != nil {
		say(errw, "modeinit: the modes file cannot be used: it must be one JSON array of mode-change-request.v1 with an expected_version of 0 and the default segment, each capability once")
		return exitUsage
	}
	settingsOf, code := identify(s, seeds, in, errw, w.clock)
	if code != exitDone {
		return code
	}
	return seed(s.tenant, settingsOf, out, errw, func(ctx context.Context) (*modestore.Store, func(), error) { return w.open(ctx, s) })
}

// identify verifies the operator token of every setting. Nothing is open yet.
func identify(s settings, seeds []contracts.ModeChangeRequestV1, in io.Reader, errw io.Writer, clk clock.Clock) ([]proven, int) {
	ver, err := newVerifier(s.identity, clk)
	if err != nil {
		say(errw, "modeinit: the operator token settings cannot be used; nothing was changed")
		return nil, exitUsage
	}
	tokens, err := readTokens(in)
	if err != nil || len(tokens) != len(seeds) {
		say(errw, "modeinit: standard input must hold one operator token for each setting of the modes file, one on a line; nothing was changed")
		return nil, exitUsage
	}
	out, refused, err := prove(ver, s.tenant, seeds, tokens)
	if err != nil {
		say(errw, fmt.Sprintf("modeinit: the operator token for %s was refused; nothing was changed", refused))
		return nil, exitRefused
	}
	return out, exitDone
}

// seed makes the settings, each by the operator its token shows.
func seed(tenant string, settingsOf []proven, out, errw io.Writer, open func(context.Context) (*modestore.Store, func(), error)) int {
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()
	store, closeStore, err := open(ctx)
	if err != nil {
		say(errw, "modeinit: the store cannot be opened; nothing was changed")
		return exitFailure
	}
	defer closeStore()
	corr, err := ids.New(clock.System{}, nil).ID("corr")
	if err != nil {
		say(errw, "modeinit: no correlation ID could be made; nothing was changed")
		return exitFailure
	}
	if len(settingsOf) > 0 { // an empty file sets nothing, and nobody is there to have set it
		if err := provisionHandoffs(ctx, store, tenant, settingsOf[0].op.PrincipalID, corr); err != nil {
			say(errw, "modeinit: where the tenant's handoffs stay could not be recorded; no mode was set")
			return exitFailure
		}
	}
	var seeded, already int
	for _, one := range settingsOf {
		req := one.req
		r, err := modes.RequestOf(req)
		if err != nil {
			say(errw, "modeinit: the modes file cannot be used")
			return exitUsage
		}
		_, err = store.Seed(ctx, corr, one.op, r)
		var ref *modes.Refusal
		switch {
		case err == nil:
			seeded++
		case errors.As(err, &ref) && ref.Code == modes.CodeAlreadySet:
			already++
		case errors.As(err, &ref):
			say(errw, fmt.Sprintf("modeinit: %s was refused: %s (%d seeded before it; where the handoffs stay is recorded)", req.CapabilityId, ref.Code, seeded))
			return exitRefused
		default:
			say(errw, fmt.Sprintf("modeinit: %s could not be set; the run stopped (%d seeded before it; where the handoffs stay is recorded)", req.CapabilityId, seeded))
			return exitFailure
		}
	}
	if _, err := fmt.Fprintf(out, "{\"seeded\":%d,\"already_set\":%d}\n", seeded, already); err != nil {
		say(errw, "modeinit: the result could not be written")
		return exitFailure
	}
	return exitDone
}

// oneTenant gives the store the admin login of the one tenant of the run, and no other tenant's.
type oneTenant struct {
	tenant string
	pool   *pgxpool.Pool
}

func (o oneTenant) For(tenantID string) (modestore.Beginner, error) {
	if tenantID != o.tenant {
		return nil, errors.New("modeinit: no login for this tenant")
	}
	return o.pool, nil
}

// openStore builds the real store from the files of the arguments: the tenant's admin DSN (read by the checked secret reader: a regular file the process owns, mode 0400, no link), the admin signing keys,
// the pack, the committed evidence records. No error carries a DSN, a path or a key.
func openStore(ctx context.Context, s settings) (*modestore.Store, func(), error) {
	raw, err := keyfiles.ReadFile(s.dsnFile, dsnMaxBytes)
	if err != nil {
		return nil, nil, errors.New("the DSN file cannot be used as a secret")
	}
	cfg, err := pgxpool.ParseConfig(strings.TrimSpace(string(raw))) // dropped on purpose: its error can quote the DSN
	if err != nil {
		return nil, nil, errors.New("the DSN does not parse")
	}
	ring, err := signing.LoadRing(adminIdentity, s.keyDir, signing.Options{MaxActive: s.keyMaxActive})
	if err != nil {
		return nil, nil, errors.New("the admin signing keys cannot be loaded")
	}
	facts, err := modesource.LoadPacks(s.packs)
	if err != nil {
		return nil, nil, err
	}
	ev, err := modesource.LoadEvidence(os.DirFS(s.evidenceDir))
	if err != nil {
		return nil, nil, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, nil, errors.New("the pool cannot be made")
	}
	clk := clock.System{}
	logins := oneTenant{tenant: s.tenant, pool: pool}
	src, err := modesource.New(modesource.Config{Logins: logins, Packs: facts, Evidence: ev, PolicyCap: modegate.PolicyModeCap, Clock: clk, Timeout: opTimeout})
	if err != nil {
		pool.Close()
		return nil, nil, err
	}
	app := &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: map[string]chain.Signer{adminIdentity: ring}}
	return &modestore.Store{Logins: logins, Appender: app, Sources: src, Clock: clk, Timeout: opTimeout}, pool.Close, nil
}
