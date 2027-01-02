package connect_test

// PGE-02 (REQ-PGE-003; design v3.4 sections 8.3A and 8.3C; tests E52, E53, E55, E56, E57 and the 8.3C matrix). The rules of the connect flow on top of the connection rules:
// login to record, invitations, consent binding, Record first, Device Sign-In off by default. Pure: every store is a port; this file's fake is the reference. SYNTHETIC values.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/personpage/connect"
	"github.com/Noemai-org/noema/services/core/personpage/connection"
)

var t0 = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

type fake struct {
	records      map[string][]string // subject -> eligible records
	keyOwner     map[string]string   // key thumbprint -> person
	invites      map[string]*connect.Invitation
	conns        map[string]connection.Connection
	events       []connect.Event
	failAppend   bool
	blocked      map[string]bool
	ceilingAllow []string
	device       bool
}

func newFake() *fake {
	return &fake{records: map[string][]string{}, keyOwner: map[string]string{}, invites: map[string]*connect.Invitation{}, conns: map[string]connection.Connection{}, blocked: map[string]bool{}, ceilingAllow: []string{"look_orders", "look_profile", "change_orders"}}
}

func (f *fake) Lookup(_ context.Context, _, subject string) ([]string, error) {
	return f.records[subject], nil
}
func (f *fake) KeyOwner(_ context.Context, key string) (string, bool, error) {
	p, ok := f.keyOwner[key]
	return p, ok, nil
}
func (f *fake) Invitation(_ context.Context, digest string) (*connect.Invitation, error) {
	return f.invites[digest], nil
}
func (f *fake) Vet(a connect.Agent) error {
	if f.blocked[a.Key] {
		return connect.ErrRefused
	}
	return nil
}
func (f *fake) Ceiling(_ string) connection.Ceiling {
	return connection.Ceiling{Allowed: f.ceilingAllow}
}
func (f *fake) DeviceSignIn(_ string) bool { return f.device }

// Commit is the one atomic step: the Record event, the invitation's use, the key's binding and the connection, all or nothing.
func (f *fake) Commit(_ context.Context, ev connect.Event, c connection.Connection, digest string, key string) error {
	if f.failAppend {
		return errors.New("record unavailable")
	}
	if digest != "" {
		inv := f.invites[digest]
		if inv == nil || inv.State != connect.InvitationIssued {
			return connect.ErrRefused
		}
		inv.State = connect.InvitationConsumed
		inv.ConsumedBy = c.Ref
	}
	f.events = append(f.events, ev)
	f.keyOwner[key] = c.Person
	f.conns[c.Ref] = c
	return nil
}
func (f *fake) Append(_ context.Context, ev connect.Event) error {
	if f.failAppend {
		return errors.New("record unavailable")
	}
	f.events = append(f.events, ev)
	return nil
}
func (f *fake) CountMismatch(_ context.Context, digest string) (int, error) {
	f.invites[digest].Mismatches++
	return f.invites[digest].Mismatches, nil
}
func (f *fake) named(n string) int {
	c := 0
	for _, e := range f.events {
		if e.Name == n {
			c++
		}
	}
	return c
}

func offer() connection.Offer {
	return connection.Offer{Look: []string{"look_orders", "look_profile"}, Change: []string{"change_orders"}, Sensitive: []string{"sensitive_pay"}}
}

func flow(f *fake) *connect.Flow {
	return connect.New(connect.Config{MismatchAlertCount: 2, ConsentFreshness: 15 * time.Minute}, connect.Ports{Records: f, Keys: f, Invites: f, Vet: f.Vet, Ceilings: f.Ceiling, Device: f.DeviceSignIn, Store: f, Record: f})
}

func agent(key string) connect.Agent {
	return connect.Agent{ID: "https://agent.example/agent.json", Key: key, Publisher: "work.publisher:P1", Deployment: "work.deployment:D1"}
}

func req(subject string, a connect.Agent) connect.Request {
	return connect.Request{Tenant: "work.tenant:T1", Subject: subject, Entry: connect.EntryAgentFirst, Agent: a, Offer: offer(), PolicyVersion: "1"}
}

func choice() connection.Choice { return connection.Choice{Look: []string{"look_orders"}} }

func TestLoginToRecordNeedsExactlyOneEligibleRecord(t *testing.T) { // E52
	for name, recs := range map[string][]string{"none": nil, "several": {"work.person:A", "work.person:B"}} {
		f := newFake()
		f.records["sub-1"] = recs
		if _, err := flow(f).Begin(context.Background(), req("sub-1", agent("k1")), t0); !errors.Is(err, connect.ErrRefused) {
			t.Fatalf("%s: %v", name, err)
		}
		if len(f.conns) != 0 {
			t.Fatalf("%s: a connection exists", name)
		}
	}
	f := newFake()
	f.records["sub-1"] = []string{"work.person:A"}
	c, err := flow(f).Begin(context.Background(), req("sub-1", agent("k1")), t0)
	if err != nil || c.Person != "work.person:A" {
		t.Fatalf("%v %+v", err, c)
	}
}

func TestTheRequestHasNoWayToNameARecordAndTheAgentCannotSupplyOne(t *testing.T) { // E52: the person never picks a record; the agent never supplies the mapping
	f := newFake()
	f.records["sub-1"] = []string{"work.person:A"}
	r := req("sub-1", agent("k1"))
	r.Agent.ClaimedUser = "work.person:B" // the pseudonymous user ID in the agent's session is not an identity
	c, err := flow(f).Begin(context.Background(), r, t0)
	if err != nil || c.Person != "work.person:A" {
		t.Fatalf("the agent's claim changed the person: %v %+v", err, c)
	}
}

func invite(f *fake, handle string, kind connect.InvitationKind, person string, exp time.Time) string {
	d := connect.Digest(handle)
	f.invites[d] = &connect.Invitation{Ref: "work.invitation:I-" + handle, Tenant: "work.tenant:T1", Kind: kind, Person: person, State: connect.InvitationIssued, ExpiresAt: exp}
	return d
}

func TestAGETNeverConsumesAnInvitationAndItIsStoredOnlyAsADigest(t *testing.T) { // E53
	f := newFake()
	d := invite(f, "handle-1", connect.InvitationBound, "work.person:A", t0.Add(time.Hour))
	fl := flow(f)
	for i := 0; i < 3; i++ {
		if _, err := fl.Peek(context.Background(), "handle-1", t0); err != nil {
			t.Fatal(err)
		}
	}
	if f.invites[d].State != connect.InvitationIssued {
		t.Fatal("a prefetch consumed the invitation")
	}
	if d == "handle-1" || len(d) != 64 {
		t.Fatalf("the handle is not stored as a digest: %q", d)
	}
}

func TestUnknownExpiredRevokedAndUsedInvitationsGiveOneIdenticalRefusal(t *testing.T) { // E53, design 8.3A
	f := newFake()
	invite(f, "expired", connect.InvitationBound, "work.person:A", t0.Add(-time.Minute))
	rev := invite(f, "revoked", connect.InvitationBound, "work.person:A", t0.Add(time.Hour))
	f.invites[rev].State = connect.InvitationRevoked
	used := invite(f, "used", connect.InvitationOpen, "", t0.Add(time.Hour))
	f.invites[used].State = connect.InvitationConsumed
	fl := flow(f)
	var first error
	for _, h := range []string{"nope", "expired", "revoked", "used"} {
		_, err := fl.Peek(context.Background(), h, t0)
		if !errors.Is(err, connect.ErrRefused) {
			t.Fatalf("%s: %v", h, err)
		}
		if first == nil {
			first = err
		} else if err.Error() != first.Error() {
			t.Fatalf("%s answers differently", h)
		}
	}
}

func TestABoundInvitationOpenedByAnotherSignedInPersonIsRefusedAndAlertsAfterARepeat(t *testing.T) { // E53, 8.3C.6
	f := newFake()
	f.records["sub-a"] = []string{"work.person:A"}
	f.records["sub-b"] = []string{"work.person:B"}
	d := invite(f, "h1", connect.InvitationBound, "work.person:A", t0.Add(time.Hour))
	fl := flow(f)
	r := req("sub-b", agent("k1"))
	r.Entry, r.Invitation = connect.EntryBoundInvitation, "h1"
	for i := 0; i < 2; i++ {
		if _, err := fl.Begin(context.Background(), r, t0); !errors.Is(err, connect.ErrRefused) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	if f.invites[d].State != connect.InvitationIssued || f.named("SECURITY_ALERT") != 1 {
		t.Fatalf("state %s, alerts %d", f.invites[d].State, f.named("SECURITY_ALERT"))
	}
	ra := req("sub-a", agent("k1"))
	ra.Entry, ra.Invitation = connect.EntryBoundInvitation, "h1"
	if _, err := fl.Begin(context.Background(), ra, t0); err != nil {
		t.Fatalf("the rightful person was locked out: %v", err)
	}
}

func TestAnInvitationIsUsedOnceAndOnlyInTheFinalStep(t *testing.T) { // E53
	f := newFake()
	f.records["sub-a"] = []string{"work.person:A"}
	d := invite(f, "h1", connect.InvitationBound, "work.person:A", t0.Add(time.Hour))
	fl := flow(f)
	r := req("sub-a", agent("k1"))
	r.Entry, r.Invitation = connect.EntryBoundInvitation, "h1"
	c, err := fl.Begin(context.Background(), r, t0)
	if err != nil {
		t.Fatal(err)
	}
	if f.invites[d].State != connect.InvitationIssued {
		t.Fatal("Begin consumed the invitation")
	}
	conn, err := fl.Complete(context.Background(), c, choice(), t0)
	if err != nil || f.invites[d].State != connect.InvitationConsumed || f.invites[d].ConsumedBy != conn.Ref {
		t.Fatalf("%v %s", err, f.invites[d].State)
	}
	if _, err := fl.Complete(context.Background(), c, choice(), t0); !errors.Is(err, connect.ErrRefused) {
		t.Fatalf("a replay connected again: %v", err)
	}
	if len(f.conns) != 1 {
		t.Fatalf("%d connections", len(f.conns))
	}
}

func TestRevokingAnInvitationAfterUseDoesNotDisconnectTheAgent(t *testing.T) { // 8.3C.6
	f := newFake()
	f.records["sub-a"] = []string{"work.person:A"}
	d := invite(f, "h1", connect.InvitationBound, "work.person:A", t0.Add(time.Hour))
	fl := flow(f)
	r := req("sub-a", agent("k1"))
	r.Entry, r.Invitation = connect.EntryBoundInvitation, "h1"
	c, _ := fl.Begin(context.Background(), r, t0)
	conn, _ := fl.Complete(context.Background(), c, choice(), t0)
	if err := connect.RevokeInvitation(f.invites[d]); err == nil {
		t.Fatal("an used invitation changed state")
	}
	if f.conns[conn.Ref].State != connection.StateActive {
		t.Fatal("the connection changed")
	}
}

func TestTheConsentIsVoidedWhenAnythingItIsBoundToChanges(t *testing.T) { // E55, 8.3C.2
	cases := map[string]func(*fake){
		"ceiling narrowed":    func(f *fake) { f.ceilingAllow = []string{"look_profile"} },
		"publisher blocked":   func(f *fake) { f.blocked["k1"] = true },
		"person record moved": func(f *fake) { f.records["sub-a"] = []string{"work.person:Z"} },
		"two records now":     func(f *fake) { f.records["sub-a"] = []string{"work.person:A", "work.person:Z"} },
	}
	for name, change := range cases {
		f := newFake()
		f.records["sub-a"] = []string{"work.person:A"}
		fl := flow(f)
		c, err := fl.Begin(context.Background(), req("sub-a", agent("k1")), t0)
		if err != nil {
			t.Fatal(err)
		}
		change(f)
		if _, err := fl.Complete(context.Background(), c, choice(), t0); err == nil {
			t.Fatalf("%s: connected", name)
		}
		if len(f.conns) != 0 || len(f.keyOwner) != 0 {
			t.Fatalf("%s: something was connected or bound", name)
		}
	}
}

func TestAConsentThatIsTooOldIsVoided(t *testing.T) { // the consent window is a configured value
	f := newFake()
	f.records["sub-a"] = []string{"work.person:A"}
	fl := flow(f)
	c, _ := fl.Begin(context.Background(), req("sub-a", agent("k1")), t0)
	if _, err := fl.Complete(context.Background(), c, choice(), t0.Add(16*time.Minute)); !errors.Is(err, connect.ErrConsentVoided) {
		t.Fatalf("%v", err)
	}
}

func TestAChoiceOutsideTheOfferOrAboveTheCeilingIsRefusedAtTheFinalStep(t *testing.T) { // the person's authority is never exceeded
	f := newFake()
	f.records["sub-a"] = []string{"work.person:A"}
	fl := flow(f)
	c, _ := fl.Begin(context.Background(), req("sub-a", agent("k1")), t0)
	if _, err := fl.Complete(context.Background(), c, connection.Choice{Sensitive: []string{"sensitive_pay"}}, t0); err == nil {
		t.Fatal("a sensitive grant above the ceiling connected")
	}
	if len(f.conns) != 0 {
		t.Fatal("a connection exists")
	}
}

func TestARecordAppendFailureLeavesNothingConnected(t *testing.T) { // E55, 8.3C.3
	f := newFake()
	f.records["sub-a"] = []string{"work.person:A"}
	d := invite(f, "h1", connect.InvitationBound, "work.person:A", t0.Add(time.Hour))
	fl := flow(f)
	r := req("sub-a", agent("k1"))
	r.Entry, r.Invitation = connect.EntryBoundInvitation, "h1"
	c, _ := fl.Begin(context.Background(), r, t0)
	f.failAppend = true
	if _, err := fl.Complete(context.Background(), c, choice(), t0); !errors.Is(err, connect.ErrNotConnected) {
		t.Fatalf("%v", err)
	}
	if len(f.conns) != 0 || len(f.keyOwner) != 0 || f.invites[d].State != connect.InvitationIssued {
		t.Fatal("a failed append left state behind")
	}
	f.failAppend = false
	if _, err := fl.Complete(context.Background(), c, choice(), t0); err != nil {
		t.Fatalf("the person could not try again: %v", err)
	}
}

func TestAKeyAlreadyBoundToAnotherPersonIsRefusedGenerically(t *testing.T) { // 8.3C.5
	f := newFake()
	f.records["sub-a"] = []string{"work.person:A"}
	f.keyOwner["k1"] = "work.person:OTHER"
	_, err := flow(f).Begin(context.Background(), req("sub-a", agent("k1")), t0)
	if !errors.Is(err, connect.ErrRefused) || err.Error() != connect.ErrRefused.Error() {
		t.Fatalf("%v", err)
	}
}

func TestDeviceSignInIsOffUnlessTheTenantSwitchIsOn(t *testing.T) { // E56
	f := newFake()
	f.records["sub-a"] = []string{"work.person:A"}
	r := req("sub-a", agent("k1"))
	r.Device = true
	if _, err := flow(f).Begin(context.Background(), r, t0); !errors.Is(err, connect.ErrRefused) {
		t.Fatalf("device sign-in worked with the switch off: %v", err)
	}
	f.device = true
	c, err := flow(f).Begin(context.Background(), r, t0)
	if err != nil || !c.Device || !c.ShowAgentBeforeApproval {
		t.Fatalf("%v %+v", err, c)
	}
	conn, err := flow(f).Complete(context.Background(), c, choice(), t0)
	if err != nil || f.events[len(f.events)-1].Device != true || conn.Ref == "" {
		t.Fatalf("the console entry does not record Device Sign-In: %v", err)
	}
}

func TestNothingIsWrittenUntilTheFinalStep(t *testing.T) { // the browser closed after consent; the agent never redeems
	f := newFake()
	f.records["sub-a"] = []string{"work.person:A"}
	_, err := flow(f).Begin(context.Background(), req("sub-a", agent("k1")), t0)
	if err != nil || len(f.conns) != 0 || len(f.events) != 0 || len(f.keyOwner) != 0 {
		t.Fatalf("%v: state was written before the final step", err)
	}
}

func TestTwoPeopleAndTwoAgentsEndToEnd(t *testing.T) { // E57
	f := newFake()
	f.records["sub-a"] = []string{"work.person:A"}
	f.records["sub-b"] = []string{"work.person:B"}
	da := invite(f, "ha", connect.InvitationBound, "work.person:A", t0.Add(time.Hour))
	db := invite(f, "hb", connect.InvitationBound, "work.person:B", t0.Add(time.Hour))
	fl := flow(f)
	ra := req("sub-a", agent("kA"))
	ra.Entry, ra.Invitation = connect.EntryBoundInvitation, "ha"
	rb := req("sub-b", agent("kB"))
	rb.Entry, rb.Invitation = connect.EntryBoundInvitation, "hb"
	ca, err := fl.Begin(context.Background(), ra, t0)
	if err != nil {
		t.Fatal(err)
	}
	cb, err := fl.Begin(context.Background(), rb, t0)
	if err != nil {
		t.Fatal(err)
	}
	// A cannot complete B's invitation.
	cross := req("sub-a", agent("kA"))
	cross.Entry, cross.Invitation = connect.EntryBoundInvitation, "hb"
	if _, err := fl.Begin(context.Background(), cross, t0); !errors.Is(err, connect.ErrRefused) {
		t.Fatalf("A began B's invitation: %v", err)
	}
	connA, err := fl.Complete(context.Background(), ca, choice(), t0)
	if err != nil {
		t.Fatal(err)
	}
	connB, err := fl.Complete(context.Background(), cb, choice(), t0)
	if err != nil {
		t.Fatal(err)
	}
	if f.keyOwner["kA"] != "work.person:A" || f.keyOwner["kB"] != "work.person:B" || f.invites[da].ConsumedBy != connA.Ref || f.invites[db].ConsumedBy != connB.Ref {
		t.Fatal("a key or an invitation crossed")
	}
	// Agent A (key kA) cannot take B's connection: B's consent is bound to kB.
	if ca.Binding.Digest == cb.Binding.Digest || !slices.Equal([]string{ca.Person}, []string{"work.person:A"}) {
		t.Fatal("two consents share a binding")
	}
	// Revoking A's connection stops A at once and leaves B alone.
	d, _, _ := connA.Disconnect(t0)
	if d.Effective(t0).Allows("look_orders") || !connB.Effective(t0).Allows("look_orders") {
		t.Fatal("a revoked connection still acts, or B was affected")
	}
}

func TestEveryFailureReasonIsAFixedLabel(t *testing.T) {
	want := []connect.Reason{connect.ReasonNoSingleRecord, connect.ReasonWrongPerson, connect.ReasonAgentNotApproved, connect.ReasonKeyAlreadyBound, connect.ReasonConsentVoided, connect.ReasonInvitationUnusable, connect.ReasonRecordAppendFailed}
	for _, r := range want {
		if r == "" || string(r) != string(connect.Reason(r)) {
			t.Fatal("empty label")
		}
	}
	f := newFake()
	f.records["sub-1"] = nil
	_, _ = flow(f).Begin(context.Background(), req("sub-1", agent("k1")), t0)
	if f.named("CONNECTION_FAILED") != 1 || f.events[0].Reason != connect.ReasonNoSingleRecord || f.events[0].After != "not_connected" {
		t.Fatalf("%+v", f.events)
	}
}

// SR finding on noema#2091: the raw invitation handle never reaches any Record event, on any failure path (8.3C; the handle is a bearer secret and only its digest is kept).
func TestNoRawInvitationHandleReachesAnyEvent(t *testing.T) {
	const handle = "handle-secret-1"
	cases := map[string]func(*fake){
		"no single record":   func(f *fake) { f.records["sub-1"] = nil },
		"agent not approved": func(f *fake) { f.records["sub-1"] = []string{"work.person:A"}; f.blocked["k1"] = true },
		"unknown invitation": func(f *fake) { f.records["sub-1"] = []string{"work.person:A"} },
		"wrong person (open)": func(f *fake) {
			f.records["sub-1"] = []string{"work.person:A"}
			invite(f, handle, connect.InvitationBound, "work.person:B", t0.Add(time.Hour))
		},
	}
	for name, set := range cases {
		f := newFake()
		set(f)
		r := req("sub-1", agent("k1"))
		r.Entry, r.Invitation = connect.EntryBoundInvitation, handle
		_, _ = flow(f).Begin(context.Background(), r, t0)
		for _, e := range f.events {
			if strings.Contains(e.Invitation, handle) {
				t.Errorf("%s: the raw handle is in the event %+v", name, e)
			}
		}
		if name != "wrong person (open)" && len(f.events) == 0 {
			t.Errorf("%s: no event was written, so the check proved nothing", name)
		}
	}
}
