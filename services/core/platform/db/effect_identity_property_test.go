package db_test

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/slotkey"
	"pgregory.net/rapid"
)

// TST (A1054, A1049, A1055; INV-31, INV-03; REQ-EXE-009). SYNTHETIC data only.
//
// A1054: effect identity is independent of agent, channel and wording. The slot key is {family, subject}: the family comes from the capability descriptor and the subject from the
// evidence-resolved subject_ref, never from the request text. INV-31 (UNIQUE (tenant_id, slot_key, slot_epoch), migration 0049) enforces it in the database.
//
// Three agents on three channels, each with its own wording of one correction, resolve to one (tenant, slot_key, epoch) with at most one effect.
//
// Both halves are production code: the key comes from slotkey.Derive (A1086) and the reservation is effect_slot_reserve with the unique key, run on a migrated PostgreSQL.

type correction struct {
	Agent   string // the principal that asks
	Channel string // the ingress channel
	Text    string // the wording of the request
}

type slotIdentity struct {
	Tenant  string
	SlotKey string
	Epoch   int
}

// identityOf is the identity of an effect: tenant, slot key and epoch, and nothing else.
func identityOf(tenant, slotKey string, epoch int) slotIdentity {
	return slotIdentity{Tenant: tenant, SlotKey: slotKey, Epoch: epoch}
}

// slotKeyFor is the production derivation (slotkey.Derive) as each request reaches it. The request is accepted and never passed on: Derive has no argument it could arrive by.
func slotKeyFor(_ correction, family, subjectRef string) string {
	key, err := slotkey.Derive(family, subjectRef)
	if err != nil {
		panic(fmt.Sprintf("slotkey.Derive(%q, %q): %v", family, subjectRef, err))
	}
	return key
}

// requestLeaksIntoKey reports whether the key carries the agent, channel or wording of the request (A1054 (d)). base is the evidence-resolved part of the key (family and subject_ref):
// a token that already sits inside it is not the request's doing, and an empty token is in every string, so neither counts.
func requestLeaksIntoKey(base, key string, r correction) bool {
	for _, token := range []string{r.Agent, r.Channel, r.Text} {
		if token == "" || strings.Contains(strings.ToLower(base), strings.ToLower(token)) {
			continue
		}
		if strings.Contains(strings.ToLower(key), strings.ToLower(token)) {
			return true
		}
	}
	return false
}

var effectSeq atomic.Int64

func next(prefix string) string { return fmt.Sprintf("%s%d", prefix, effectSeq.Add(1)) }

// subjectOf is the subject of one run: its unique number, a mark that ends the number, then the drawn text. Without the mark a drawn digit continues the number.
func subjectOf(unique, drawn string) string { return unique + "_" + drawn }

// The regression of the failure in CI on noema#1688 (tests (0), job 159207009218): run 1 that draws "2" and run 12 that draws nothing named one subject, so the second run found the slot taken and counted no holder.
func TestTwoRunsNeverNameOneSubjectWhateverTheyDraw(t *testing.T) {
	seen := map[string]string{}
	for run := 1; run <= 120; run++ {
		for _, drawn := range []string{"", "0", "2", "12", "x", "0x", "_", "_2", "-2"} {
			for _, subject := range []string{subjectOf(fmt.Sprintf("SUBJ%d", run), drawn), subjectOf(fmt.Sprintf("SUBJ%d", run), drawn) + "x"} { // the property also reserves the subject with an x
				by := fmt.Sprintf("run %d", run)
				if first, there := seen[subject]; there && first != by {
					t.Fatalf("%s and %s both name the subject %q", first, by, subject)
				}
				seen[subject] = by
			}
		}
	}
}

var correctionWords = []string{"please", "correct", "the", "failed", "charge", "on", "this", "item", "again", "now"}

// wording draws a paraphrase of one correction: a random subset of the words, in a random order, in random casing, with extra words.
func wording(t *rapid.T, label string) string {
	words := []string{}
	for i, w := range correctionWords {
		if rapid.Bool().Draw(t, fmt.Sprintf("%s keep %d", label, i)) {
			words = append(words, w)
		}
	}
	for i := rapid.IntRange(0, 3).Draw(t, label+" extras"); i > 0; i-- {
		words = append(words, rapid.StringMatching(`[a-z]{2,8}`).Draw(t, label+" extra"))
	}
	for i := len(words) - 1; i > 0; i-- {
		j := rapid.IntRange(0, i).Draw(t, label+" swap")
		words[i], words[j] = words[j], words[i]
	}
	for i, w := range words {
		switch rapid.IntRange(0, 2).Draw(t, label+" case") {
		case 1:
			words[i] = strings.ToUpper(w)
		case 2:
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, rapid.SampledFrom([]string{" ", "  ", ", ", " - "}).Draw(t, label+" sep"))
}

// threeRequests draws three agents on three channels with three different wordings.
func threeRequests(t *rapid.T) [3]correction {
	agents := rapid.SliceOfNDistinct(rapid.StringMatching(`agt_[a-z0-9]{3,10}`), 3, 3, func(s string) string { return s }).Draw(t, "agents")
	channels := rapid.SliceOfNDistinct(rapid.SampledFrom([]string{"api", "mcp", "web", "chat", "email", "voice"}), 3, 3, func(s string) string { return s }).Draw(t, "channels")
	var rs [3]correction
	seen := map[string]bool{}
	for i := range rs {
		text := wording(t, fmt.Sprintf("wording %d", i))
		for seen[text] { // three DIFFERENT wordings
			text += " " + rapid.StringMatching(`[a-z]{3}`).Draw(t, "disambiguate")
		}
		seen[text] = true
		rs[i] = correction{Agent: agents[i], Channel: channels[i], Text: text}
	}
	return rs
}

var capsByAgent = [3]string{revCap, refCap, "x.cap.third_remedy"}
var decisionsByAgent = [3]string{"dec_1", "dec_2", "dec_3"}

// A1054 (a), (b), (c), (d): one correction, three agents, three channels, three wordings: one (tenant, slot_key, epoch), at most one effect; another subject or tenant is another slot.
func TestA1054ThreeAgentsOnThreeChannelsResolveOneCorrectionToOneEffectSlot(t *testing.T) {
	w := newSlotWorld(t)
	rapid.Check(t, func(rt *rapid.T) {
		family := rapid.SampledFrom([]string{"orig", "fam.alpha", "fam-b"}).Draw(rt, "family")
		subject := subjectOf(next("SUBJ"), rapid.StringMatching(`[A-Za-z0-9_-]{0,12}`).Draw(rt, "subject")) // the evidence-resolved subject_ref, unique per run so the shared database never collides
		rs := threeRequests(rt)
		order := rapid.SampledFrom([][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}}).Draw(rt, "arrival order")

		// (d) wording, agent and channel never enter the key: the key of every request equals the key of the others and of an empty request.
		want := slotKeyFor(correction{}, family, subject)
		for _, r := range rs {
			if got := slotKeyFor(r, family, subject); got != want {
				rt.Fatalf("(d) the key depends on the request %+v: %q, want %q", r, got, want)
			}
			if requestLeaksIntoKey(family+":"+subject, want, r) {
				rt.Fatalf("(d) the key %q carries the agent, channel or wording of %+v", want, r)
			}
		}

		// Each agent resolves and reserves, in the drawn order, through the production reservation (INV-31).
		var ids [3]slotIdentity
		taken, held := 0, 0
		for _, i := range order {
			key := slotKeyFor(rs[i], family, subject)
			grant := next("grt_p")
			res, err := w.reserve(t, w.execA, key, capsByAgent[i], "lk_"+grant, grant, decisionsByAgent[i])
			if err != nil {
				rt.Fatalf("reserve for %+v: %v", rs[i], err)
			}
			ids[i] = identityOf("ten_a", key, res.Epoch)
			if res.Taken {
				taken++
				if res.Result != "REMEDY_SLOT_TAKEN" {
					rt.Fatalf("(b) a second holder must be refused as REMEDY_SLOT_TAKEN: %+v", res)
				}
			} else {
				held++
			}
		}
		// (a) the same (tenant, slot_key, epoch) for all three.
		if ids[0] != ids[1] || ids[1] != ids[2] {
			rt.Fatalf("(a) the identities differ: %+v", ids)
		}
		// (b) at most one effect: exactly one holder, the others refused, one row in the database.
		if held != 1 || taken != 2 {
			rt.Fatalf("(b) %d holders and %d refused, want 1 and 2", held, taken)
		}
		if n := w.rows(t, want); n != 1 {
			rt.Fatalf("(b) %d slot rows for one correction, want 1", n)
		}

		// (c) another slot family on the same subject is another key: two kinds of correction never block each other.
		if slotKeyFor(rs[0], family+".other", subject) == want {
			rt.Fatalf("(c) another family gives the same key %q", want)
		}

		// (c) negative controls: another subject is another slot, another tenant is another slot, so the property cannot pass because every key is the same.
		other := subject + "x"
		otherKey := slotKeyFor(rs[0], family, other)
		if otherKey == want {
			rt.Fatalf("(c) another subject gives the same key %q", want)
		}
		grant := next("grt_p")
		res, err := w.reserve(t, w.execA, otherKey, capsByAgent[0], "lk_"+grant, grant, decisionsByAgent[0])
		if err != nil || res.Taken || res.Epoch != 1 {
			rt.Fatalf("(c) another subject must get a slot of its own: %+v %v", res, err)
		}
		grantB := next("grt_pb")
		resB, err := w.reserve(t, w.execB, want, capsByAgent[0], "lk_"+grantB, grantB, "dec_b1")
		if err != nil || resB.Taken || resB.Epoch != 1 {
			rt.Fatalf("(c) another tenant must get a slot of its own for the same key: %+v %v", resB, err)
		}
		if idB := identityOf("ten_b", want, resB.Epoch); idB == ids[0] {
			rt.Fatalf("(c) another tenant has the same identity: %+v", idB)
		}
		if identityOf("ten_a", otherKey, 1) == ids[0] {
			rt.Fatalf("(c) another subject has the same identity")
		}
		if n := w.rows(t, want); n != 2 { // ten_a's and ten_b's, which are two slots
			rt.Fatalf("(c) the rows of the key across both tenants: %d, want 2", n)
		}
	})
}

// A1054, INV-31: the epoch is part of the identity. After the slot is released on authoritative evidence, the same correction by three other agents resolves to the NEXT epoch, once, and that identity is not the first.
func TestA1054TheEpochSeparatesTwoCorrectionsOfOneSubjectAndEachIsOneEffect(t *testing.T) {
	w := newSlotWorld(t)
	rapid.Check(t, func(rt *rapid.T) {
		family := rapid.SampledFrom([]string{"orig", "fam.alpha"}).Draw(rt, "family")
		subject := next("EPO")
		rs := threeRequests(rt)
		key := slotKeyFor(rs[0], family, subject)

		first := slotIdentity{}
		for i := range rs {
			grant := next("grt_e")
			res, err := w.reserve(t, w.execA, key, capsByAgent[i], "lk_"+grant, grant, decisionsByAgent[i])
			if err != nil {
				rt.Fatalf("reserve: %v", err)
			}
			if got := identityOf("ten_a", key, res.Epoch); i == 0 {
				first = got
			} else if got != first || !res.Taken {
				rt.Fatalf("(a)(b) the second and third agent meet the first one's slot: %+v vs %+v, taken=%v", got, first, res.Taken)
			}
		}
		if err := w.advance(w.execA, t, key, 1, "DISPATCHED"); err != nil {
			rt.Fatalf("advance: %v", err)
		}
		w.released(t, key, 1, next("fnd_e"), next("dec_e"), next("grt_er"))

		second := slotIdentity{}
		for i := range rs {
			key2 := slotKeyFor(rs[(i+1)%3], family, subject) // other agents, other wordings, same subject
			grant := next("grt_e")
			res, err := w.reserve(t, w.execA, key2, capsByAgent[i], "lk_"+grant, grant, decisionsByAgent[i])
			if err != nil {
				rt.Fatalf("reserve after release: %v", err)
			}
			got := identityOf("ten_a", key2, res.Epoch)
			if i == 0 {
				second = got
				if res.Taken || res.Epoch != 2 {
					rt.Fatalf("after a release the next correction holds epoch 2: %+v", res)
				}
			} else if got != second || !res.Taken {
				rt.Fatalf("(a)(b) the later agents meet the epoch-2 slot: %+v vs %+v taken=%v", got, second, res.Taken)
			}
		}
		if second == first || second.Epoch == first.Epoch {
			rt.Fatalf("(c) the epoch is part of the identity: %+v vs %+v", second, first)
		}
		if n := w.rows(t, key); n != 2 {
			rt.Fatalf("one row per epoch, got %d", n)
		}
	})
}
