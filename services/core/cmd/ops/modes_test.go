package main

// TRU-22 (REQ-TRU-017, REQ-SEC-001, REQ-AUD-001, REQ-SEC-004; INV-12, INV-17; SoT v1.18 §39, BD-17; docs/design/operator-role.md): the mode changer of the ops process, end to end behind the route: a real
// token verifier, the real store and the real sources over a real PostgreSQL with every migration. The hand mutants of the slice each have a test here. All data is SYNTHETIC.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	handoffs "github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modesource"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

func TestMain(m *testing.M) { testpg.Main(m) }

const (
	mTenantA = "ten_aa"
	mTenantB = "ten_bb"
	mIssuer  = "x-operator-idp"
	mKid     = "k1"
	mCap     = "tst.cap.example_write"
	mCorr    = "corr_opsmode0001"
)

var mEpoch = time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)

var mPolicy = operator.Policy{MaxAge: 5 * time.Minute, AllowedAMR: []string{"pwd", "hwk"}, PossessionAMR: []string{"hwk"}}

type mFakePack struct{}

func (mFakePack) Handoff() *packdoc.Handoff {
	return &packdoc.Handoff{Console: true}
}

func (mFakePack) Registered(id string) bool              { return id == mCap }
func (mFakePack) IsProhibited(string) bool               { return false }
func (mFakePack) Governed(string) (string, string, bool) { return "", "", false }
func (mFakePack) Ref() string                            { return "tst@1.0.0" }
func (mFakePack) ManifestSHA256() string                 { return "sha256:" + strings.Repeat("a", 64) }

type mLogins map[string]*pgxpool.Pool

func (l mLogins) For(tenant string) (modestore.Beginner, error) {
	p, ok := l[tenant]
	if !ok {
		return nil, errors.New("synthetic: no admin login")
	}
	return p, nil
}

type mWorld struct {
	t       *testing.T
	admin   *pgxpool.Pool
	clk     *clock.Manual
	key     *ecdsa.PrivateKey
	logins  mLogins
	changer *modeChanger
	n       int
}

func newModeWorld(t *testing.T, pol operator.Policy) *mWorld {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx, admin, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	clk := clock.NewManual(mEpoch)
	w := &mWorld{t: t, admin: admin, clk: clk, logins: mLogins{}}
	var err error
	if w.key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{mTenantA, mTenantB} {
		if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, id); err != nil {
			t.Fatal(err)
		}
		w.logins[id] = testpg.EmitterLogin(t, admin, dsn, id, "admin")
	}
	// tenant A is provisioned as synthetic; tenant B has no class row, so it is a real tenant (the safer reading)
	if _, err := admin.Exec(ctx, `SELECT tenant_class_set($1, 'SYNTHETIC')`, mTenantA); err != nil {
		t.Fatal(err)
	}
	ver, err := operator.NewVerifier(operator.Config{Keys: map[string]*ecdsa.PublicKey{mKid: &w.key.PublicKey}, Issuer: mIssuer, MaxLifetime: 10 * time.Minute, Skew: 30 * time.Second, Policy: pol, Clock: clk})
	if err != nil {
		t.Fatal(err)
	}
	src, err := modesource.New(modesource.Config{Logins: w.logins, Packs: []modesource.Pack{mFakePack{}}, Evidence: mustEvidence(t), PolicyCap: modes.Governed, Clock: clk, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	store := &modestore.Store{RealStanding: true, Logins: w.logins, Appender: &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.All(t, admin, "ops-modes", nil)}, Sources: src, Clock: clk, Timeout: 5 * time.Second, AssistedOpen: true}
	w.changer = newModeChanger(ver, store)
	return w
}

func mustEvidence(t *testing.T) modesource.Evidence {
	t.Helper()
	ev, err := modesource.LoadEvidence(fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	return ev
}

func mb64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// token mints an operator token for the request in the tenant; mutate changes the claims first.
func (w *mWorld) token(tenant string, req contracts.ModeChangeRequestV1, mutate func(map[string]any)) string {
	w.t.Helper()
	w.n++
	h, err := operator.ActionHash(tenant, req)
	if err != nil {
		w.t.Fatal(err)
	}
	c := map[string]any{"iss": mIssuer, "aud": "operator", "sub": "op_synthetic_1", "tenant_id": tenant, "jti": "jti_" + strconv.Itoa(w.n),
		"iat": mEpoch.Unix(), "exp": mEpoch.Add(5 * time.Minute).Unix(), "auth_time": mEpoch.Add(-time.Minute).Unix(), "amr": []string{"pwd", "hwk"}, "permissions": []string{"mode.change"}, "action_hash": h}
	if mutate != nil {
		mutate(c)
	}
	hb, _ := json.Marshal(map[string]any{"alg": "ES256", "kid": mKid, "typ": "JWT"})
	cb, _ := json.Marshal(c)
	signing := mb64(hb) + "." + mb64(cb)
	sum := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, w.key, sum[:])
	if err != nil {
		w.t.Fatal(err)
	}
	n := elliptic.P256().Params().N
	if s.Cmp(new(big.Int).Rsh(n, 1)) > 0 {
		s = new(big.Int).Sub(n, s)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return signing + "." + mb64(sig)
}

func mReq(expected int64, read bool, write string) contracts.ModeChangeRequestV1 {
	return contracts.ModeChangeRequestV1{SchemaVersion: contracts.ModeChangeRequestV1SchemaVersion10, CapabilityId: mCap, ExpectedVersion: expected, ReadEnabled: read, WriteMode: contracts.ModeConfigV1WriteMode(write)}
}

func (w *mWorld) change(tenant, tok string, req contracts.ModeChangeRequestV1) (opslistener.ModeChange, error) {
	w.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return w.changer.Change(ctx, mCorr, tenant, tok, req)
}

func (w *mWorld) count(q string, args ...any) int {
	w.t.Helper()
	var n int
	if err := w.admin.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

func (w *mWorld) versions(tenant string) int {
	return w.count(`SELECT count(*) FROM capability_mode_config WHERE tenant_id = $1`, tenant)
}

func (w *mWorld) events(tenant string) int {
	return w.count(`SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'CONFIG_CHANGED'`, tenant)
}

func (w *mWorld) killSwitch(tenant string, on bool) {
	w.t.Helper()
	if _, err := w.admin.Exec(context.Background(), `UPDATE tenant SET kill_switch = $2 WHERE tenant_id = $1`, tenant, on); err != nil {
		w.t.Fatal(err)
	}
}

func refusedWith(t *testing.T, err error, want modes.Code) {
	t.Helper()
	if modes.CodeOf(err) != want {
		t.Fatalf("err %v, want a refusal with code %s", err, want)
	}
}

func TestOneOperatorWithTheirTokenChangesAModeAndItIsOnTheRecordAsThem(t *testing.T) { // REQ-TRU-017, REQ-AUD-001, BD-17: one action, no second approver
	w := newModeWorld(t, mPolicy)
	req := mReq(0, true, "ASSISTED")
	res, err := w.change(mTenantA, w.token(mTenantA, req, nil), req)
	if err != nil || res.Version != 1 || res.Change != "RAISE" || res.EffectiveMode != "ASSISTED" {
		t.Fatalf("%+v %v", res, err)
	}
	var actor, by string
	if err := w.admin.QueryRow(context.Background(), `SELECT actor, written_by FROM record_event WHERE tenant_id = $1 AND event_type = 'CONFIG_CHANGED'`, mTenantA).Scan(&actor, &by); err != nil {
		t.Fatal(err)
	}
	if actor != "operator:op_synthetic_1" || by != "admin" {
		t.Errorf("actor %q by %q", actor, by)
	}
	// no approval was asked of anyone: no confirmation request exists, and one token was all it took
	if n := w.count(`SELECT count(*) FROM confirmation_request WHERE tenant_id = $1`, mTenantA); n != 0 {
		t.Errorf("%d confirmation requests", n)
	}
}

// Mutant: the operator token of another tenant changes this tenant's mode.
func TestATokenOfAnotherTenantChangesNothing(t *testing.T) { // REQ-SEC-004, INV-12
	w := newModeWorld(t, mPolicy)
	req := mReq(0, true, "ASSISTED")
	tokB := w.token(mTenantB, req, nil)
	if _, err := w.change(mTenantA, tokB, req); !errors.Is(err, operator.ErrNotForThisRequest) {
		t.Fatalf("B's token on A's route: %v", err)
	}
	// a token that names A but was minted for B's action hash is the same refusal
	if _, err := w.change(mTenantA, w.token(mTenantA, req, func(c map[string]any) { h, _ := operator.ActionHash(mTenantB, req); c["action_hash"] = h }), req); !errors.Is(err, operator.ErrNotForThisRequest) {
		t.Fatalf("a hash of B: %v", err)
	}
	// a token that claims B but carries the hash of A's action, presented on A's route, would change B if the claim were not compared with the route
	if _, err := w.change(mTenantA, w.token(mTenantA, req, func(c map[string]any) { c["tenant_id"] = mTenantB }), req); !errors.Is(err, operator.ErrNotForThisRequest) {
		t.Fatalf("a claim of B on A's route: %v", err)
	}
	if w.versions(mTenantA)+w.versions(mTenantB) != 0 || w.events(mTenantA)+w.events(mTenantB) != 0 {
		t.Fatal("a refused token changed something")
	}
}

// Mutant: a replayed jti is accepted.
func TestAReplayedTokenIsRefusedAndWritesNothing(t *testing.T) { // REQ-TRU-017: single-use jti
	w := newModeWorld(t, mPolicy)
	raise := mReq(0, true, "ASSISTED")
	tok := w.token(mTenantA, raise, func(c map[string]any) { c["jti"] = "jti_replay" })
	if _, err := w.change(mTenantA, tok, raise); err != nil {
		t.Fatal(err)
	}
	if _, err := w.change(mTenantA, tok, raise); err == nil {
		t.Fatal("the same token made a second change")
	}
	// the same id on a token for a different change is also refused
	lower := mReq(1, true, "SHADOW")
	tok2 := w.token(mTenantA, lower, func(c map[string]any) { c["jti"] = "jti_replay" })
	_, err := w.change(mTenantA, tok2, lower)
	refusedWith(t, err, modes.CodeTokenReplayed)
	if w.versions(mTenantA) != 1 || w.events(mTenantA) != 1 {
		t.Fatalf("versions %d events %d", w.versions(mTenantA), w.events(mTenantA))
	}
}

// Mutant: a raise without STEP_UP is accepted.
func TestARaiseWithoutAStrongLoginIsRefusedAndALoweringIsNot(t *testing.T) { // REQ-TRU-017, INV-25; design note section 4
	w := newModeWorld(t, mPolicy)
	raise := mReq(0, true, "ASSISTED")
	weak := func(c map[string]any) { c["amr"] = []string{"pwd"} } // no possession factor: SESSION strength
	_, err := w.change(mTenantA, w.token(mTenantA, raise, weak), raise)
	refusedWith(t, err, modes.CodeStepUpRequired)
	stale := func(c map[string]any) { c["auth_time"] = mEpoch.Add(-time.Hour).Unix() }
	_, err = w.change(mTenantA, w.token(mTenantA, raise, stale), raise)
	refusedWith(t, err, modes.CodeStepUpRequired)
	if w.versions(mTenantA) != 0 {
		t.Fatal("a weak login raised a mode")
	}
	if _, err := w.change(mTenantA, w.token(mTenantA, raise, nil), raise); err != nil {
		t.Fatal(err)
	}
	// lowering needs only a valid operator token with the permission
	lower := mReq(1, true, "SHADOW")
	if res, err := w.change(mTenantA, w.token(mTenantA, lower, weak), lower); err != nil || res.Change != "LOWER" {
		t.Fatalf("a lowering with a session-strength login: %+v %v", res, err)
	}
}

// With no policy at all no raise is ever accepted, and a lowering still is.
func TestWithNoStepUpPolicyNoRaiseIsAccepted(t *testing.T) { // AGENT-16, design note section 4
	w := newModeWorld(t, operator.Policy{})
	raise := mReq(0, true, "ASSISTED")
	_, err := w.change(mTenantA, w.token(mTenantA, raise, nil), raise)
	refusedWith(t, err, modes.CodeStepUpRequired)
	off := mReq(0, false, "OFF")
	if _, err := w.change(mTenantA, w.token(mTenantA, off, nil), off); err != nil {
		t.Fatalf("switching a capability off: %v", err)
	}
}

// Mutant: a raise with the kill switch on is accepted.
func TestARaiseWhileTheKillSwitchIsOnIsRefusedAndALoweringIsNot(t *testing.T) { // REQ-EXE-008; design note section 5
	w := newModeWorld(t, mPolicy)
	raise := mReq(0, true, "ASSISTED")
	if _, err := w.change(mTenantA, w.token(mTenantA, raise, nil), raise); err != nil {
		t.Fatal(err)
	}
	w.killSwitch(mTenantA, true)
	up := mReq(1, true, "GOVERNED")
	_, err := w.change(mTenantA, w.token(mTenantA, up, nil), up)
	refusedWith(t, err, modes.CodeKillSwitchOn)
	down := mReq(1, true, "SHADOW")
	if res, err := w.change(mTenantA, w.token(mTenantA, down, nil), down); err != nil || res.Version != 2 {
		t.Fatalf("a lowering with the switch on: %+v %v", res, err)
	}
}

// Mutant: the permission is not checked.
func TestATokenWithoutTheModeChangePermissionChangesNothing(t *testing.T) { // REQ-TRU-017: its own permission, distinct from approver and proposer rights
	w := newModeWorld(t, mPolicy)
	req := mReq(0, true, "ASSISTED")
	for name, perms := range map[string][]string{"none": {}, "approver rights": {"approve"}, "proposer rights": {"propose"}, "a look-alike": {"mode.change "}} {
		_, err := w.change(mTenantA, w.token(mTenantA, req, func(c map[string]any) { c["permissions"] = perms }), req)
		if modes.CodeOf(err) != modes.CodeNotPermitted {
			t.Errorf("%s: %v", name, err)
		}
	}
	if w.versions(mTenantA) != 0 {
		t.Fatal("a token without the permission changed a mode")
	}
}

// Mutant: another kind of token is accepted as an operator token.
func TestAnApproverTokenOrASessionTokenIsNotAnOperatorToken(t *testing.T) { // REQ-TRU-017, INV-25: no second path, no borrowed authority
	w := newModeWorld(t, mPolicy)
	req := mReq(0, true, "ASSISTED")
	for _, aud := range []string{"approver", string(session.RoleEndUser), string(session.RoleOps)} {
		_, err := w.change(mTenantA, w.token(mTenantA, req, func(c map[string]any) { c["aud"] = aud }), req)
		if !errors.Is(err, operator.ErrInvalid) {
			t.Errorf("audience %s: %v", aud, err)
		}
	}
	if w.versions(mTenantA) != 0 {
		t.Fatal("changed")
	}
}

// Mutant: a token for one change is accepted for another.
func TestATokenIsForTheOneChangeItIsBoundTo(t *testing.T) { // REQ-TRU-017: bound to the exact request
	w := newModeWorld(t, mPolicy)
	asked := mReq(0, true, "ASSISTED")
	tok := w.token(mTenantA, asked, nil)
	other := mReq(0, true, "SHADOW")
	if _, err := w.change(mTenantA, tok, other); !errors.Is(err, operator.ErrNotForThisRequest) {
		t.Fatalf("%v", err)
	}
	if w.versions(mTenantA) != 0 {
		t.Fatal("changed")
	}
}

// Mutant: GOVERNED on a real tenant with no evidence is accepted. Tenant B is a real tenant; tenant A is synthetic and needs none.
func TestGovernedOnARealTenantWithNoEvidenceIsRefusedAndThePriorModeStays(t *testing.T) { // SoT §39 "No silent downgrade"; D-25
	w := newModeWorld(t, mPolicy)
	assisted := mReq(0, true, "ASSISTED")
	if _, err := w.change(mTenantB, w.token(mTenantB, assisted, nil), assisted); err != nil {
		t.Fatal(err)
	}
	governed := mReq(1, true, "GOVERNED")
	_, err := w.change(mTenantB, w.token(mTenantB, governed, nil), governed)
	refusedWith(t, err, modes.CodeGovernedEvidence)
	var write string
	if err := w.admin.QueryRow(context.Background(), `SELECT write_mode FROM capability_mode_config WHERE tenant_id = $1 ORDER BY config_version DESC LIMIT 1`, mTenantB).Scan(&write); err != nil || write != "ASSISTED" {
		t.Fatalf("the prior mode is %q (%v)", write, err)
	}
	if w.events(mTenantB) != 1 {
		t.Fatalf("%d events: a refusal wrote one", w.events(mTenantB))
	}
	ga := mReq(0, true, "GOVERNED")
	_, err = w.change(mTenantA, w.token(mTenantA, ga, nil), ga)
	refusedWith(t, err, modes.CodeHandoffDestination) // REQ-TRU-017 (A1855): nowhere to hand over to
	w.setUpHandoffs(mTenantA)
	if res, err := w.change(mTenantA, w.token(mTenantA, ga, nil), ga); err != nil || res.EffectiveMode != "GOVERNED" {
		t.Fatalf("a synthetic tenant: %+v %v", res, err)
	}
}

// setUpHandoffs gives the tenant the console-only setting its set-up gives it (cmd/modeinit; A2046).
func (w *mWorld) setUpHandoffs(tenant string) {
	w.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := w.logins[tenant].Begin(ctx)
	if err != nil {
		w.t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a commit makes it a no-op
	if _, made, err := (&handoffs.Store{Appender: w.changer.store.Appender}).Provision(ctx, tx, tenant, "operator:op_synthetic_1", mCorr); err != nil || !made {
		w.t.Fatal(made, err)
	}
	if err := tx.Commit(ctx); err != nil {
		w.t.Fatal(err)
	}
}

// Mutant: a stale version is accepted.
func TestAStaleVersionIsRefusedAndTheSettingIsTheCurrentOne(t *testing.T) { // REQ-TRU-017: optimistic concurrency
	w := newModeWorld(t, mPolicy)
	first := mReq(0, true, "ASSISTED")
	if _, err := w.change(mTenantA, w.token(mTenantA, first, nil), first); err != nil {
		t.Fatal(err)
	}
	stale := mReq(0, true, "GOVERNED")
	_, err := w.change(mTenantA, w.token(mTenantA, stale, nil), stale)
	refusedWith(t, err, modes.CodeStaleVersion)
	if w.versions(mTenantA) != 1 {
		t.Fatalf("%d versions", w.versions(mTenantA))
	}
}

// Mutant: a default of GOVERNED, or a capability that is on without anyone having set it. Nothing but an operator's change (or the provisioning command's) writes a setting.
func TestNothingIsOnUntilSomeoneSetsIt(t *testing.T) { // SoT §39 "a capability is inactive until enabled"; REQ-TRU-017
	w := newModeWorld(t, mPolicy)
	if w.versions(mTenantA)+w.versions(mTenantB) != 0 || w.events(mTenantA)+w.events(mTenantB) != 0 {
		t.Fatal("a fresh deployment has a setting")
	}
}

// Mutant: loading the pack activates a capability. Building the changer from the real pack, with the real sources, writes nothing.
func TestLoadingThePackActivatesNothing(t *testing.T) { // SoT §39 "loading a pack never activates execution"; REQ-TRU-017
	w := newModeWorld(t, mPolicy)
	packs, err := loadPackFacts(&modeSettings{packs: modesource.PackSettings{Dir: "../../../../packs", Manifest: "fintech/manifest.v3.json", MaxBytes: 1 << 22}})
	if err != nil || len(packs) != 1 {
		t.Fatalf("the pack is not loadable from here: %d %v", len(packs), err)
	}
	pack := packs[0]
	if pack.Ref() == "" {
		t.Fatal("no ref")
	}
	if !pack.Registered(mCap) && pack.IsProhibited(mCap) {
		t.Fatal("a capability that is not in the pack is prohibited")
	}
	if w.versions(mTenantA)+w.versions(mTenantB) != 0 || w.events(mTenantA)+w.events(mTenantB) != 0 {
		t.Fatal("loading the pack wrote a setting")
	}
}
