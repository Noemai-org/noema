package inputgateway

// UND-GW1, A1361 (REQ-INP-001, REQ-TRU-016; INV-02, INV-12, INV-14; AGENT-09, AGENT-15): a conversation names the pack it is about in an optional `pack_ref` member of the
// start body. The member has the form `<vertical>@<x.y.z>`; it is part of the canonical body the Record's hash covers, so a replay with another pack is another body; and a body
// without it is byte-identical to what the gateway made before (a single-pack tenant is unchanged). No database. All data is SYNTHETIC.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"
)

func packBody(extra string) []byte {
	return []byte(`{"request_id":"` + synthReq + `","channel":"text","text":"hello there"` + extra + `}`)
}

func TestThePackRefIsReadFromTheBodyAndKeptInTheCanonicalForm(t *testing.T) {
	in, err := parseBody(packBody(`,"pack_ref":"alpha@1.0.0"`), 1<<16)
	if err != nil {
		t.Fatal(err)
	}
	if in.packRef != "alpha@1.0.0" || !bytes.Contains(in.canon, []byte(`"pack_ref":"alpha@1.0.0"`)) {
		t.Fatalf("the pack_ref is not carried: %q %s", in.packRef, in.canon)
	}
}

func TestABodyWithoutAPackRefIsUnchanged(t *testing.T) {
	in, err := parseBody(packBody(``), 1<<16)
	if err != nil {
		t.Fatal(err)
	}
	if in.packRef != "" || bytes.Contains(in.canon, []byte("pack_ref")) {
		t.Fatalf("a body with no pack_ref changed: %q %s", in.packRef, in.canon)
	}
}

func TestAnotherPackIsAnotherBody(t *testing.T) {
	a, _ := parseBody(packBody(`,"pack_ref":"alpha@1.0.0"`), 1<<16)
	b, _ := parseBody(packBody(`,"pack_ref":"beta@1.0.0"`), 1<<16)
	c, _ := parseBody(packBody(``), 1<<16)
	if bytes.Equal(a.canon, b.canon) || bytes.Equal(a.canon, c.canon) || bytes.Equal(b.canon, c.canon) {
		t.Fatal("two packs, or a pack and none, gave one canonical body")
	}
}

func TestAMalformedPackRefIsRefused(t *testing.T) {
	for name, v := range map[string]string{
		"upper case":     `"Beta@1.0.0"`,
		"no version":     `"beta"`,
		"major only":     `"beta@1"`,
		"a path":         `"../beta@1.0.0"`,
		"a space":        `"beta @1.0.0"`,
		"empty":          `""`,
		"a number":       `1`,
		"an object":      `{"a":1}`,
		"null":           `null`,
		"a long version": `"beta@1.0.0.0"`,
	} {
		if _, err := parseBody(packBody(`,"pack_ref":`+v), 1<<16); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: %v, want ErrInvalidInput", name, err)
		}
	}
}

// The members the gateway lets a client send are the members of conversation-start-request.v1 and no others (AGENT-15: a member the contract does not define is not read).
func TestTheGatewaysMembersAreTheContractsMembers(t *testing.T) {
	raw, err := os.ReadFile("../../../contracts/schemas/conversation-start-request.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Properties) != len(allowed) {
		t.Fatalf("the contract has %d members and the gateway reads %d", len(doc.Properties), len(allowed))
	}
	for name := range doc.Properties {
		if !allowed[name] {
			t.Errorf("the contract names %q and the gateway does not read it", name)
		}
	}
}

type noRecord struct{ received int }

func (r *noRecord) Received(context.Context, Identity, string, Received) (Ref, error) {
	r.received++
	return Ref{EventID: "recev_01J9X3AAAAAAAAAAAAAAAAAAAA"}, nil
}
func (r *noRecord) Deduplicated(context.Context, Identity, string, string, Ref) error { return nil }
func (r *noRecord) Reused(context.Context, Identity, string, string, string, Ref) error {
	return nil
}

type noIndex struct{}

func (noIndex) Find(context.Context, Identity, string) (Prior, bool, error) {
	return Prior{}, false, nil
}

type seqIDs struct{ n int }

func (s *seqIDs) ID(prefix string) (string, error) {
	s.n++
	return fmt.Sprintf("%s_01J9X3%020d", prefix, s.n), nil
}

func packGateway(t *testing.T, check func(tenant, declared string) error) (*Gateway, *noRecord, *[]Turn) {
	t.Helper()
	rec, turns := &noRecord{}, &[]Turn{}
	g, err := New(Config{Recorder: rec, Index: noIndex{}, Start: func(_ context.Context, tn Turn) error { *turns = append(*turns, tn); return nil }, IDs: &seqIDs{},
		MaxBody: 1 << 16, HashKey: bytes.Repeat([]byte{7}, 32), PackAdmission: check})
	if err != nil {
		t.Fatal(err)
	}
	return g, rec, turns
}

var packID = Identity{TenantID: "ten_aa", PrincipalID: "usr_88213", PrincipalKind: "person", SessionID: "ses_1", AssertedBy: "idp"}

// A1361: the pack the client declares reaches the turn, and it is checked for the session's tenant before anything is recorded.
func TestTheDeclaredPackIsCheckedForTheTenantBeforeTheInputIsRecorded(t *testing.T) {
	var seen [][2]string
	g, rec, turns := packGateway(t, func(tenant, declared string) error {
		seen = append(seen, [2]string{tenant, declared})
		if declared != "alpha@1.0.0" {
			return errors.New("not bound")
		}
		return nil
	})
	if _, err := g.Accept(context.Background(), packID, packBody(`,"pack_ref":"beta@1.0.0"`)); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("an unbound pack: %v, want ErrInvalidInput", err)
	}
	if _, err := g.Accept(context.Background(), packID, packBody(``)); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("no pack where the tenant needs one: %v, want ErrInvalidInput", err)
	}
	if rec.received != 0 || len(*turns) != 0 {
		t.Fatalf("a refused pack was recorded (%d) or started (%d)", rec.received, len(*turns))
	}
	if _, err := g.Accept(context.Background(), packID, packBody(`,"pack_ref":"alpha@1.0.0"`)); err != nil {
		t.Fatal(err)
	}
	if rec.received != 1 || len(*turns) != 1 || (*turns)[0].PackRef != "alpha@1.0.0" {
		t.Fatalf("an admitted pack: recorded %d, turns %+v", rec.received, *turns)
	}
	if seen[0] != [2]string{"ten_aa", "beta@1.0.0"} || seen[1] != [2]string{"ten_aa", ""} {
		t.Fatalf("the check was not given the session's tenant and the declared pack: %v", seen)
	}
}

func TestAGatewayWithNoPackCheckStartsTheTurnWithTheDeclaredPack(t *testing.T) {
	g, _, turns := packGateway(t, nil)
	if _, err := g.Accept(context.Background(), packID, packBody(`,"pack_ref":"alpha@1.0.0"`)); err != nil {
		t.Fatal(err)
	}
	if len(*turns) != 1 || (*turns)[0].PackRef != "alpha@1.0.0" {
		t.Fatalf("turns %+v", *turns)
	}
}

// INP-01, A1361 (REQ-INP-004; INV-12, INV-16): a follow-up that declares no pack runs in its conversation's; one that declares a pack, and a first message, ask for none, and an answer that cannot be had refuses
// the message with nothing recorded.
func TestAFollowUpThatDeclaresNoPackRunsInItsConversationsPack(t *testing.T) {
	const follow = `,"conversation_ref":"inv_SYNTH0001"`
	for name, c := range map[string]struct {
		body, says string
		refuse     error
		want       error
		pack       string
		asked      int
	}{
		"the conversation's pack":           {body: follow, says: "alpha@1.0.0", pack: "alpha@1.0.0", asked: 1},
		"a pack the tenant is not bound to": {body: follow, says: "beta@1.0.0", want: ErrInvalidInput, asked: 1},
		"no pack is known":                  {body: follow, want: ErrInvalidInput, asked: 1},
		"nobody's conversation":             {body: follow, says: "alpha@1.0.0", refuse: ErrNoConversation, want: ErrNoConversation, asked: 1},
		"the core cannot say":               {body: follow, says: "alpha@1.0.0", refuse: errors.New("synthetic: the store is down"), want: ErrStart, asked: 1},
		"the body declares one":             {body: follow + `,"pack_ref":"alpha@1.0.0"`, says: "beta@1.0.0", pack: "alpha@1.0.0"},
		"a first message":                   {says: "alpha@1.0.0", want: ErrInvalidInput},
	} {
		g, rec, turns := packGateway(t, func(_, declared string) error {
			if declared != "alpha@1.0.0" {
				return errors.New("not bound")
			}
			return nil
		})
		asked := 0
		g.SetPackOf(func(_ context.Context, id Identity, ref string) (string, error) {
			if asked++; id != packID || ref != "inv_SYNTH0001" {
				t.Errorf("%s: asked for %+v %s", name, id, ref)
			}
			return c.says, c.refuse
		})
		_, err := g.Accept(context.Background(), packID, packBody(c.body))
		if !errors.Is(err, c.want) || asked != c.asked {
			t.Errorf("%s: %v, asked %d times; want %v and %d", name, err, asked, c.want, c.asked)
		}
		if c.want != nil {
			if rec.received != 0 || len(*turns) != 0 {
				t.Errorf("%s: %d inputs and %d turns; want none", name, rec.received, len(*turns))
			}
		} else if len(*turns) != 1 || (*turns)[0].PackRef != c.pack {
			t.Errorf("%s: turns %+v; want one in %s", name, *turns, c.pack)
		}
	}
}
