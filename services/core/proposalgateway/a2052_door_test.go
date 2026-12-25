package proposalgateway

// A2052 (A1835, A1985, A2051; AGENT-13, A154, A184): the Record guard stays unchanged; every reference an agent sends is held to its digit rule at the door, before anything is
// stored. A reference with more than four digits in a row (a ULID-shaped ID included, which the guard exempts as core-minted) is refused before the first Record write: nothing is
// received, no security event is recorded, and neither the gate nor Trust is reached. The answer never repeats the reference. A run of four is still accepted. SYNTHETIC values only.

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// the ULID shape the Record guard exempts as a core-minted ID, holding ten digits in a row
const ulidShaped = "0123456789ABCDEFGHJKMNPQRS"

func TestA2052AReferenceWithALongDigitRunIsRefusedAtTheDoor(t *testing.T) {
	cases := map[string]func(w *world) Inbound{
		"the token's agent, ULID-shaped": func(w *world) Inbound { w.agent.AgentID = "agt_" + ulidShaped; return w.good() },
		"the token's agent":              func(w *world) Inbound { w.agent.AgentID = "agt_AB12345CD"; return w.good() },
		"the token's delegation":         func(w *world) Inbound { w.agent.DelegationRef = "dlg_AB12345CD"; return w.good() },
		"the token's key":                func(w *world) Inbound { w.agent.KeyID = "agk_AB12345CD"; return w.good() },
		"the token's principal":          func(w *world) Inbound { w.agent.ID = "usr_" + ulidShaped; return w.good() },
		"the signature header's key": func(w *world) Inbound {
			return w.signed(w.key, "agk_"+ulidShaped, http.MethodPost, tPath, []byte(tBody))
		},
	}
	for name, mk := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, true)
			in := mk(w)
			_, r := w.propose(in)
			if r == nil || r.Class != contracts.ErrorsV5AgentReasonClassCREDENTIALSREFUSED || r.Status != http.StatusUnauthorized {
				t.Fatalf("refusal %+v; want CREDENTIALS_REFUSED 401", r)
			}
			w.nothingStored(t)
			w.neverRepeats(t, r)
			// a status read is held to the same door
			hdr, err := proposalsig.ParseHeader(in.Header.Values(proposalsig.Header))
			if err != nil {
				t.Fatal(err)
			}
			_, r = w.g.Status(t.Context(), w.signed(w.key, hdr.Kid, http.MethodGet, tPath+"/prp_SYNTH01", nil), "prp_SYNTH01", "corr_SYNTH01") // the same kid the proposal was signed under
			if r == nil || r.Class != contracts.ErrorsV5AgentReasonClassCREDENTIALSREFUSED {
				t.Fatalf("status refusal %+v; want CREDENTIALS_REFUSED", r)
			}
			w.nothingStored(t)
		})
	}
}

// The body's target reference is read only once the signature over the body holds (an unsigned request learns nothing of the contract's rules), and then it is held to the same rule.
func TestA2052ATargetWithALongDigitRunIsRefusedBeforeTheReceipt(t *testing.T) {
	for _, target := range []string{"work.item:IT-12345", "work.item:" + ulidShaped, "work.item:A1B23456C"} {
		w := newWorld(t, true)
		body := strings.Replace(tBody, "work.item:IT-7", target, 1)
		_, r := w.propose(w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, []byte(body)))
		if r == nil || r.Code != "SCHEMA_INVALID" {
			t.Fatalf("%s: refusal %+v; want SCHEMA_INVALID", target, r)
		}
		if len(w.j.got) != 0 || w.a.calls != 0 || w.r.runs != 0 {
			t.Fatalf("%s: the target reached the Record, the gate or Trust", target)
		}
		w.neverRepeats(t, r)
	}
}

// A run of four digits is not a run of more than four: such references are admitted as before.
func TestA2052ARunOfFourIsAdmitted(t *testing.T) {
	w := newWorld(t, true)
	body := strings.Replace(tBody, "work.item:IT-7", "work.item:IT-1234", 1)
	if _, r := w.propose(w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, []byte(body))); r != nil {
		t.Fatalf("refusal %+v; want the proposal admitted", r)
	}
	if len(w.j.got) != 1 {
		t.Fatalf("receipts %d, want 1", len(w.j.got))
	}
}

// nothingStored: no receipt, no security event and no gate refusal was written, and the gate and Trust were not reached.
func (w *world) nothingStored(t *testing.T) {
	t.Helper()
	if len(w.j.got) != 0 || len(w.j.security) != 0 || len(w.a.rejects) != 0 || w.a.calls != 0 || w.r.runs != 0 {
		t.Fatalf("stored: %d receipts, %d security events, %d gate refusals; gate %d, Trust %d", len(w.j.got), len(w.j.security), len(w.a.rejects), w.a.calls, w.r.runs)
	}
}

// neverRepeats: the refusal carries no digit run of the reference it refused (the envelope has only the class, the status and the code).
func (w *world) neverRepeats(t *testing.T, r *Refusal) {
	t.Helper()
	for _, s := range []string{r.Code, string(r.Class)} {
		if strings.ContainsAny(s, "0123456789") {
			t.Fatalf("the refusal %+v holds digits", r)
		}
	}
}
