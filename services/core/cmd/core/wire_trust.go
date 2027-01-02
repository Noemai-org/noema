package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/keydir"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/trust/custody"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// wire_trust.go builds the orchestrator's Trust and Bindings (STM-01 follow-up; REQ-TRU-009, REQ-RCV-003; INV-03, INV-12, INV-25, INV-29): the Trust adapter of noema#710 over the
// Postgres readers of trustpg, each reading as the tenant's own trust_rw login (the files of EnvTrustDSNDir, the same directory the payload reader uses), and the dispatch count
// over the Record reader. Trust's signing keys (Ed25519, trust.ed25519.<N>; SEC-20) come only from the directory EnvGrantSigningKeyDir names, through the loader the caller passes (trust/custody),
// and their public halves go to the directory EnvGrantPublicKeyDir names: never from the environment, never with a default, never logged. Every item is required: a missing one is an error that names it, and nothing is left open. Nothing is
// dialled here.
//
// The intake service is built here with all 15 ports (REQ-TRU-002): Dispatches from the Record reader, the other 14 from TrustAdapters. Trust evaluates through that service.
// It is built with T11's rate check too (REQ-TRU-012): Rates over TrustAdapters.RateLimits and the tenant's own Trust login.

const (
	// EnvTrustDBTimeout is how long one read of the Trust readers may take, in whole milliseconds (A330: the _MS suffix). Required, no default (AGENT-16).
	EnvTrustDBTimeout = "NOEMA_TRUST_DB_TIMEOUT_MS"
	// EnvTrustReconcileTimeout is how long one call of the Reconciler adapter may take, in whole milliseconds. Required, no default (AGENT-16).
	EnvTrustReconcileTimeout = "NOEMA_TRUST_RECONCILE_TIMEOUT_MS"
	// EnvGrantSigningKeyDir names the directory of Trust's private signing keys, trust.ed25519.<N>.key at mode 0400 (SEC-20; SoT §47.4; INV-29). Only Trust's composition reads it, through trust/custody;
	// no Execution or Outcome code is given it.
	EnvGrantSigningKeyDir = "NOEMA_GRANT_SIGNING_KEY_DIR"
	// EnvGrantPublicKeyDir names the directory of Trust's public keys and the archive of its retired keys: what Execution and Outcome read, and all they read of Trust's identity (SEC-20). Trust's
	// composition writes the public halves of its signing keys there at start (custody.Open); the archive is the operator's (docs/security/key-management.md).
	EnvGrantPublicKeyDir = "NOEMA_GRANT_PUBLIC_KEY_DIR"
	// EnvGrantKeyMaxActive is how many grant keys may be mounted at once: the rotation overlap (REQ-SEC-005). A positive integer with no default.
	EnvGrantKeyMaxActive = "NOEMA_GRANT_KEY_MAX_ACTIVE"
	// EnvRetiredGrantKeyDir is the HMAC grant-key directory of the builds before SEC-20. It is removed, never read: a process that is still given it refuses to start, so a stack that was not
	// migrated fails loudly and never falls back to a shared secret (SoT §47.4: the HMAC path is removed completely).
	EnvRetiredGrantKeyDir = "NOEMA_GRANT_KEY_DIR"
)

// refuseRetiredGrantSetting is the error of a process that is still given EnvRetiredGrantKeyDir. It names the setting and never a value.
func refuseRetiredGrantSetting(env Env) error {
	if env.Getenv(EnvRetiredGrantKeyDir) != "" {
		return errors.New("cmd/core: " + EnvRetiredGrantKeyDir + " is removed: grants are signed with Trust's Ed25519 keys (" + EnvGrantSigningKeyDir + ", " + EnvGrantPublicKeyDir + "); the HMAC keys are not read (SEC-20)")
	}
	return nil
}

// KeyLoader opens Trust's signing keys (trust/custody.Open): it loads the private keys of signingDir, publishes their public halves into publicDir and returns the Signer. Its errors never hold key
// material. Only Trust's composition holds a KeyLoader.
type KeyLoader func(signingDir, publicDir string, maxActive int) (grants.Signer, error)

// VerifierLoader loads what Execution holds of Trust's identity: the verifying registry of the public key directory, as an authoriser and nothing else (keydir.Load). It is given the public
// directory only. Its errors never hold key material.
type VerifierLoader func(publicDir string, maxActive int) (controller.KeyVerifier, error)

// TrustParts is what buildTrust makes. Dispatches is for the intake's Ports; Keys is for the Decision Record writer's issuer and signer. It is all or nothing: on an error every
// field is zero.
type TrustParts struct {
	Trust      orchestrator.Trust
	Bindings   orchestrator.Bindings
	Dispatches intake.Dispatches
	Signer     grants.Signer
	Service    *intake.Service
	// Logins is the one set of per-tenant Trust logins buildTrust opened, kept so the composition shares it (the confirmation route, recovery) and never opens a second (A798).
	Logins map[string]*pgxpool.Pool
	// Refusals records the refusals with no admitted intent (A2156), kept so the Outcome watch's round closes their periods. Nil when the wiring built none.
	Refusals *trustport.RefusalAdapter
}

// TrustAdapters are the intake ports buildTrust does not build itself (every port of intake.Ports but Dispatches, which it builds from the Record reader), the service clock
// and the pack version. Each is required: checkTrustAdapters names the first one that is missing, and a typed nil inside an interface counts as missing (INV-03, AGENT-16: no
// quiet nil, no default). The final main.go builds each from its adapter package and passes it here.
type TrustAdapters struct {
	Intents       intake.Intents
	Writes        intake.Writes
	Capabilities  intake.Capabilities
	Scope         intake.Scope
	Authority     intake.Authority
	Candidates    intake.Candidates
	Ownership     intake.Ownership
	Evidence      intake.Evidence
	Reconciler    intake.Reconciler
	Policies      intake.Policies
	Clocks        intake.Clocks
	Confirmations intake.Confirmations
	Planner       intake.Planner
	Recorder      intake.Recorder
	// RateLimits is the rate each capability's descriptor declares, in the pack of the session's tenant (REQ-TRU-012; A1161: the per-principal rate limit is
	// connected in production). buildTrustOver makes T11's Rates over it and the tenant's own Trust login; Trust is never built without it.
	RateLimits  trustport.TenantRateLimits
	Clock       clock.Clock
	PackVersion string
}

// loadGrantSigner is the production KeyLoader: custody.Open (SEC-20, INV-29). The final main.go passes it.
func loadGrantSigner(signingDir, publicDir string, maxActive int) (grants.Signer, error) {
	c, err := custody.Open(context.Background(), custody.Options{SigningDir: signingDir, PublicDir: publicDir, MaxActive: maxActive})
	if err != nil {
		return nil, err
	}
	return c.Signer(), nil
}

// loadGrantVerifier is the production VerifierLoader: the registry of Trust's public keys (SEC-20). It reads the public directory and nothing else.
func loadGrantVerifier(publicDir string, maxActive int) (controller.KeyVerifier, error) {
	reg, err := keydir.Load(trustSigningIdentity, publicDir, keydir.Options{MaxActive: maxActive})
	if err != nil {
		return nil, err
	}
	return reg, nil
}

// trustSigningIdentity is the identity of Trust's grant keys (key IDs trust.ed25519.<N>).
const trustSigningIdentity = sigverify.IdentityTrust

// checkTrustAdapters returns an error that names the first missing adapter, in the order of the struct's fields (unsetAdapters has the rule).
func checkTrustAdapters(a TrustAdapters) error {
	if names := unsetAdapters(a); len(names) > 0 {
		return errors.New("cmd/core: the Trust service needs the " + names[0] + " adapter: it is not configured")
	}
	return nil
}

// buildTrust builds the parts and returns them with a function that closes every pool opened (safe to call more than once, and returned with an error too).
func buildTrust(ctx context.Context, env Env, records reconstruct.TenantDBs, adapters TrustAdapters, loadKeys KeyLoader) (TrustParts, func(), error) {
	noop := func() {}
	if err := checkTrustAdapters(adapters); err != nil {
		return TrustParts{}, noop, err
	}
	timeout, signer, err := trustSettings(env, records, loadKeys)
	if err != nil {
		return TrustParts{}, noop, err
	}
	loginPool, closer, err := loginPools(ctx, env, EnvTrustDSNDir)
	if err != nil {
		return TrustParts{}, noop, err
	}
	parts, err := buildTrustOver(records, adapters, timeout, signer, loginPool)
	if err != nil {
		closer()
		return TrustParts{}, noop, err
	}
	parts.Logins = loginPool
	return parts, closer, nil
}

// buildTrustOver builds the parts over a set of Trust logins the caller opened and closes (the composition opens one set and shares it, so a second lazy set is never made). It opens no
// pool and reads no environment: the bound and the signer come from trustSettings.
func buildTrustOver(records reconstruct.TenantDBs, adapters TrustAdapters, timeout time.Duration, signer grants.Signer, loginPool map[string]*pgxpool.Pool) (TrustParts, error) {
	pools, err := trustpg.NewPools(loginPool)
	if err != nil {
		return TrustParts{}, fmt.Errorf("cmd/core: %s: %w", EnvTrustDSNDir, err)
	}
	intents, err := trustpg.NewIntents(pools, timeout)
	if err != nil {
		return TrustParts{}, err
	}
	recs, err := trustpg.NewRecords(pools, timeout)
	if err != nil {
		return TrustParts{}, err
	}
	keyDispatches, err := trustpg.NewKeyDispatches(recordDBs{records})
	if err != nil {
		return TrustParts{}, err
	}
	dispatches, err := trustport.NewDispatches(keyDispatches, orchestrator.PERDMaxDispatchesPerKey)
	if err != nil {
		return TrustParts{}, err
	}
	rates, err := trustport.NewTenantRates(trustport.PoolsOf(loginPool), adapters.RateLimits, timeout)
	if err != nil {
		return TrustParts{}, fmt.Errorf("cmd/core: the rate check (RateLimits): %w", err)
	}
	modeSettings, err := modegate.NewSettings(loginPool, timeout) // A2285: a capability nobody enabled is refused on the Record, not only in a log line
	if err != nil {
		return TrustParts{}, err
	}
	svc := &intake.Service{
		Ports: intake.Ports{
			Intents: adapters.Intents, Writes: adapters.Writes, Capabilities: adapters.Capabilities, Scope: adapters.Scope, Authority: adapters.Authority,
			Candidates: adapters.Candidates, Ownership: adapters.Ownership, Evidence: adapters.Evidence, Reconciler: adapters.Reconciler, Policies: adapters.Policies,
			Clocks: adapters.Clocks, Confirmations: adapters.Confirmations, Planner: adapters.Planner, Recorder: adapters.Recorder, Dispatches: dispatches,
		},
		Rates:       rates, // every write (TRU-11, A1726)
		Clock:       adapters.Clock,
		PackVersion: adapters.PackVersion,
		Modes:       modeSettings,
	}
	port := trustport.Port{Evaluator: svc, Intents: intents, Records: recs}
	return TrustParts{Trust: port, Bindings: port, Dispatches: dispatches, Signer: signer, Service: svc}, nil
}

// trustSettings checks every setting Trust needs and opens its signing keys: the Record reader, the key loader, the three directories and the two numbers, each required with no default
// (AGENT-16). A missing or invalid one is an error that names it, and nothing is dialled. buildTrust uses it, and so does the composition while the adapters are not yet built, so
// that a bad setting stops the process whether or not Trust can be plugged yet.
func trustSettings(env Env, records reconstruct.TenantDBs, loadKeys KeyLoader) (time.Duration, grants.Signer, error) {
	switch {
	case records == nil:
		return 0, nil, errors.New("cmd/core: the Trust adapter counts dispatches from the Record and needs the Record reader (" + EnvRecordReadDSNDir + ")")
	case loadKeys == nil:
		return 0, nil, errors.New("cmd/core: the Trust adapter needs the grant key loader: it is not configured")
	case env.Getenv(EnvTrustDSNDir) == "":
		return 0, nil, errors.New("cmd/core: the Trust adapter needs " + EnvTrustDSNDir)
	case env.Getenv(EnvGrantSigningKeyDir) == "":
		return 0, nil, errors.New("cmd/core: the Trust adapter needs " + EnvGrantSigningKeyDir)
	case env.Getenv(EnvGrantPublicKeyDir) == "":
		return 0, nil, errors.New("cmd/core: the Trust adapter needs " + EnvGrantPublicKeyDir)
	}
	if err := refuseRetiredGrantSetting(env); err != nil {
		return 0, nil, err
	}
	ms, err := strconv.Atoi(env.Getenv(EnvTrustDBTimeout))
	if err != nil || ms < 1 {
		return 0, nil, fmt.Errorf("cmd/core: %s must be a positive whole number of milliseconds", EnvTrustDBTimeout)
	}
	maxActive, err := parseKeyOverlap(EnvGrantKeyMaxActive, env.Getenv(EnvGrantKeyMaxActive))
	if err != nil {
		return 0, nil, err
	}
	signer, err := loadKeys(env.Getenv(EnvGrantSigningKeyDir), env.Getenv(EnvGrantPublicKeyDir), maxActive) // its errors never repeat a key's contents
	if err != nil {
		return 0, nil, fmt.Errorf("cmd/core: %s: Trust's signing keys cannot be opened: %w", EnvGrantSigningKeyDir, err)
	}
	if absent(signer) {
		return 0, nil, fmt.Errorf("cmd/core: %s: the loader returned no signer", EnvGrantSigningKeyDir)
	}
	return time.Duration(ms) * time.Millisecond, signer, nil
}

// recordDBs adapts the Record reader's pools to trustpg.RecordDBs: the same pools, so a count is read as the session's tenant.
type recordDBs struct{ r reconstruct.TenantDBs }

func (d recordDBs) For(tenantID string) (trustpg.TxBeginner, error) {
	b, err := d.r.For(tenantID)
	if err != nil {
		return nil, err
	}
	return b, nil
}
