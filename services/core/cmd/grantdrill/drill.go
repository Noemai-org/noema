package main

// SEC-09, SEC-20 (REQ-SEC-005, INV-03, INV-25): the drill, on simulated time: every instant is an offset from a fixed epoch carried in the decision's basis (the grant's validity starts from it), so no
// simulated clock object is built here (TEN-05: the simulated clock is built only in test files); the ID source takes the real clock, whose reading is no part of a grant's validity. A grant is issued every tick for the length of the run while the key ring goes from one key, to two (the highest
// version signs, either verifies), to the new key alone, the old one in the archive of retired public keys. At every tick every grant still inside its validity window is verified against the
// registry in force, and a corpus of forgeries is presented. The ring in force is whatever the caller gives (the command gives rings opened from key files by trust/custody and registries loaded
// from the public key directory, as the core does). Everything here is SYNTHETIC; nothing is printed but counts.

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

const (
	tick     = 30 * time.Second
	validity = 10 * time.Minute
	length   = 90 * time.Minute
	overlap  = 30 * time.Minute // the second key joins here

	minChecks    = 1000 // fewer checks than this is not a drill
	minForgeries = 500

	oldID = "trust.ed25519.1"
	newID = "trust.ed25519.2"
)

var epoch = time.Date(2026, 11, 4, 16, 0, 0, 0, time.UTC)

// defender is what is in force at a simulated offset: the signer Trust holds and the verifier Execution holds (public keys only).
type defender struct {
	signer   grants.Signer
	verifier *grants.Verifier
}

// ringAt is the defender in force at a simulated offset.
type ringAt func(at time.Duration) (defender, error)

// plan says what the run needs besides the ring: when the old key is retired, a signer that holds the old key (to forge with a retired key), and the attacker's signers under each key ID (a made-up key).
type plan struct {
	ring     ringAt
	retireAt time.Duration
	old      grants.Signer
	attacker func(keyID string) grants.Signer
}

// edSigner is a signer over a private key the drill made itself: the attacker's. It satisfies grants.Signer. SYNTHETIC; never printed.
type edSigner struct {
	id   string
	priv ed25519.PrivateKey
}

func (e edSigner) KeyID() string     { return e.id }
func (e edSigner) Algorithm() string { return grants.AlgorithmEd25519 }
func (e edSigner) Sign(ctx context.Context, msg []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return hex.EncodeToString(ed25519.Sign(e.priv, msg)), nil
}

// result holds counts only.
type result struct {
	issued, signedOld, signedNew int
	checks, rejectedValid        int
	tried, forgedAccepted        int
}

type issued struct {
	g       contracts.DecisionGrantV1
	at      time.Duration
	expires time.Duration
}

func allowAt(at time.Duration) (decide.Decision, error) {
	r, _ := decide.Admit(decide.IntentView{Version: 2}).Resolved()
	d, err := r.Allow(decide.Authority{Technical: decide.Pass, Policy: decide.Pass, Business: decide.Pass})
	if err != nil {
		return d, err
	}
	evaluated := epoch.Add(at).Unix()
	f, err := loadFixture(fixtureJSON)
	if err != nil {
		return d, err
	}
	return d.WithBasis(decide.Basis{PackVersion: f.PackVersion, PolicyRules: []decide.PolicyRuleVersion{{RuleID: f.PolicyRuleID, PolicyID: f.PolicyID, Version: "3.1"}},
		EvidenceSnapshotID: "snap_01", EvidenceFreshness: []decide.Freshness{{EvidenceID: "ev_1", EffectiveAt: evaluated - 30, Source: f.Source, AgeSeconds: 30, EffectiveLimitSeconds: 300, LimitSetBy: decide.LimitBySource}}, EvaluatedAt: evaluated})
}

func sum(c string) contracts.CommonV1Hash {
	return contracts.CommonV1Hash("sha256:" + strings.Repeat(c, 64))
}

func step() (grants.Step, error) {
	f, err := loadFixture(fixtureJSON)
	if err != nil {
		return grants.Step{}, err
	}
	permit, err := reconcile.NewFreezeGate(nil).PermitTarget(false, f.CapabilityID, f.TargetRef)
	if err != nil {
		return grants.Step{}, err
	}
	return grants.Step{Permission: permit, TenantID: "ten_aa", CorrelationID: "corr_ABC123", DecisionID: "dec_01", PrincipalID: "usr_88213", IntentHash: sum("1"),
		CapabilityID: f.CapabilityID, TargetRef: f.TargetRef, ParamsHash: sum("2"), EvidenceSetHash: sum("3"), PlanHash: sum("4"), PlanStep: 1,
		TargetVersions: []contracts.DecisionGrantV1TargetVersionsItem{{ResourceRef: contracts.CommonV1ResourceRef(f.TargetRef), Source: contracts.CommonV1PackId(f.Source), VersionToken: "v7"}}}, nil
}

func issue(signer grants.Signer, at time.Duration, seed int64) (contracts.DecisionGrantV1, error) {
	d, err := allowAt(at)
	if err != nil {
		return contracts.DecisionGrantV1{}, err
	}
	s, err := step()
	if err != nil {
		return contracts.DecisionGrantV1{}, err
	}
	i, err := grants.NewIssuer(signer, ids.New(clock.System{}, rand.New(rand.NewSource(seed))), rand.New(rand.NewSource(seed+1)), validity) // #nosec G404 -- a drill seeded on purpose so it replays; it mints no secret
	if err != nil {
		return contracts.DecisionGrantV1{}, err
	}
	return i.Issue(context.Background(), d, s)
}

// forgeries is the corpus an attacker without the current keys can present at an offset. Every one must be refused.
func forgeries(p plan, at time.Duration, genuine contracts.DecisionGrantV1, seed int64) ([]contracts.DecisionGrantV1, error) {
	var out []contracts.DecisionGrantV1
	for _, id := range []string{oldID, newID} { // the right key IDs, a key the attacker made up
		g, err := issue(p.attacker(id), at, seed)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	if at >= p.retireAt { // the retired key is in the archive: a grant signed under it must be refused
		g, err := issue(p.old, at, seed)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	tampered := genuine
	tampered.ParamsHash = sum("9")
	swapped := genuine
	swapped.Sig.KeyId = oldID
	if genuine.Sig.KeyId == oldID {
		swapped.Sig.KeyId = newID
	}
	unknown := genuine
	unknown.Sig.KeyId = "trust.ed25519.9"
	empty := genuine
	empty.Sig.Value = ""
	return append(out, tampered, swapped, unknown, empty), nil
}

// run issues a grant per tick under the ring in force, then verifies every live grant at every tick and presents the forgeries.
func run(p plan) (result, error) {
	var r result
	var all []issued
	for at := time.Duration(0); at < length; at += tick {
		d, err := p.ring(at)
		if err != nil {
			return r, fmt.Errorf("the ring at %v: %w", at, err)
		}
		g, err := issue(d.signer, at, int64(at/time.Second)+1)
		if err != nil {
			return r, fmt.Errorf("issue at %v: %w", at, err)
		}
		all = append(all, issued{g: g, at: at, expires: at + validity})
		r.issued++
		switch g.Sig.KeyId {
		case oldID:
			r.signedOld++
		case newID:
			r.signedNew++
		}
	}
	for at := time.Duration(0); at < length+validity; at += tick {
		d, err := p.ring(at)
		if err != nil {
			return r, fmt.Errorf("the ring at %v: %w", at, err)
		}
		for _, dg := range all {
			if at < dg.at || at >= dg.expires {
				continue
			}
			r.checks++
			if d.verifier.VerifyGrant(dg.g) != nil {
				r.rejectedValid++
			}
		}
		if at >= length {
			continue
		}
		fs, err := forgeries(p, at, all[int(at/tick)].g, int64(at/time.Second)+7)
		if err != nil {
			return r, err
		}
		for _, f := range fs {
			r.tried++
			if d.verifier.VerifyGrant(f) == nil {
				r.forgedAccepted++
			}
		}
	}
	return r, nil
}

// failures says, in counts, why a run of the safe rule is not a pass. Empty means it passed.
func (r result) failures() []string {
	var out []string
	if r.rejectedValid != 0 {
		out = append(out, fmt.Sprintf("%d valid grants were rejected", r.rejectedValid))
	}
	if r.forgedAccepted != 0 {
		out = append(out, fmt.Sprintf("%d forged grants were accepted", r.forgedAccepted))
	}
	if r.checks < minChecks || r.tried < minForgeries {
		out = append(out, fmt.Sprintf("only %d checks and %d forgeries: not a drill", r.checks, r.tried))
	}
	if r.signedOld == 0 || r.signedNew == 0 || r.signedOld+r.signedNew != r.issued {
		out = append(out, "the run did not sign under both keys")
	}
	return out
}
