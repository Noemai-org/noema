package accounts_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/accounts"
)

type provisioner struct{ n int }

func (p *provisioner) NewWorkspace(context.Context) (string, error) {
	p.n++
	return "ten_01JNEWWORKSPACE0000000000" + string(rune('A'+p.n)), nil
}

// OD-P-367: open sign-up is behind a flag that is off unless the Founder turns it on. Off, nothing is provisioned, stored or mailed. On, a stranger gets an invitation into a new
// workspace as its administrator: the address is proved by the link, and a known address gets the same reply and the same work but no usable link.
func TestOpenSignUpIsRefusedWhenOffAndMakesAnAdministratorInvitationWhenOn(t *testing.T) {
	ctx := context.Background()
	p := &provisioner{}
	off, _ := with(t, func(d *accounts.Deps) { d.Provisioner = p })
	if err := off.Service.SignUp(ctx, "new@example.invalid"); !errors.Is(err, accounts.ErrRefused) || p.n != 0 || len(off.Mail.Invites) != 0 {
		t.Fatalf("off: %v provisioned %d mailed %d", err, p.n, len(off.Mail.Invites))
	}
	on, _ := with(t, func(d *accounts.Deps) { d.Provisioner = p; d.Settings.OpenSignUp = true })
	if err := on.Service.SignUp(ctx, "new@example.invalid"); err != nil || len(on.Mail.Invites) != 1 {
		t.Fatalf("on: %v mailed %d", err, len(on.Mail.Invites))
	}
	link := on.Mail.Invites[0].Token
	if err := on.Service.AcceptInvite(ctx, link, "a long enough synthetic password"); err != nil {
		t.Fatalf("accept: %v", err)
	}
	a, found, _ := on.Store.ByEmail(ctx, "new@example.invalid")
	if !found || len(a.Roles) != 1 || a.Roles[0] != accounts.RoleAdministrator || a.WorkspaceID == Workspace {
		t.Fatalf("the new account: %+v", a)
	}
	before := len(on.Mail.Invites)
	if err := on.Service.SignUp(ctx, Email); err != nil {
		t.Fatalf("a known address must look the same: %v", err)
	}
	if len(on.Mail.Invites) != before {
		t.Fatal("a known address was mailed a working invitation")
	}
}

func TestSignUpWithoutAProvisionerRefuses(t *testing.T) {
	k, _ := with(t, func(d *accounts.Deps) { d.Settings.OpenSignUp = true })
	if err := k.Service.SignUp(context.Background(), "new@example.invalid"); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("%v", err)
	}
}

// Roles change: an Administrator of the same workspace, a fresh sign-in proof bound to that exact change, an audit line, and the target's sessions end.
func adminKit(t *testing.T) (*kit, *events, accounts.Issued) {
	t.Helper()
	k, ev := with(t, func(d *accounts.Deps) {})
	a := k.Store.Accounts[AccountID]
	a.Roles = []accounts.Role{accounts.RoleAdministrator}
	k.Store.Accounts[AccountID] = a
	k.Store.Accounts["acc_01JTESTOTHER0000000000000B"] = accounts.Account{ID: "acc_01JTESTOTHER0000000000000B", WorkspaceID: Workspace, Email: "other@example.invalid", PasswordHash: "plain$" + Password, Roles: []accounts.Role{accounts.RoleOps}, Verified: true}
	return k, ev, signIn(t, k, accounts.OriginConsole)
}

const other = "acc_01JTESTOTHER0000000000000B"

func proofFor(t *testing.T, k *kit, is accounts.Issued, target string, roles []accounts.Role) accounts.RolesChange {
	t.Helper()
	hash := accounts.RolesActionHash(target, roles)
	p, err := k.Service.FreshSignIn(context.Background(), accounts.FreshRequest{Token: is.Token, Origin: accounts.OriginConsole, Password: Password, Code: SecondCode, ActionHash: hash})
	if err != nil {
		t.Fatalf("fresh: %v", err)
	}
	return accounts.RolesChange{Token: is.Token, Origin: accounts.OriginConsole, Proof: p, TargetAccountID: target, Roles: roles}
}

func TestAnAdministratorChangesRolesWithAFreshProofAndItIsAudited(t *testing.T) {
	k, ev, is := adminKit(t)
	roles := []accounts.Role{accounts.RoleApprover, accounts.RoleAudit}
	if err := k.Service.ChangeRoles(context.Background(), proofFor(t, k, is, other, roles)); err != nil {
		t.Fatalf("change: %v", err)
	}
	got := k.Store.Accounts[other].Roles
	if len(got) != 2 || got[0] != accounts.RoleApprover {
		t.Fatalf("roles: %v", got)
	}
	found := false
	for _, e := range ev.got {
		found = found || strings.HasPrefix(e, "roles_changed:"+AccountID)
	}
	if !found {
		t.Fatalf("no audit event: %v", ev.got)
	}
}

func TestARolesChangeIsRefusedWithoutAdministratorWithAnotherActionsProofAcrossWorkspacesAndOnSelf(t *testing.T) {
	ctx := context.Background()
	k, _, is := adminKit(t)
	roles := []accounts.Role{accounts.RoleAudit}
	good := proofFor(t, k, is, other, roles)

	wrong := good
	wrong.Roles = []accounts.Role{accounts.RoleAdministrator} // a proof for another change
	if err := k.Service.ChangeRoles(ctx, wrong); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("another action's proof: %v", err)
	}
	if err := k.Service.ChangeRoles(ctx, good); err != nil {
		t.Fatalf("the proof must not have been burned by the refusal: %v", err)
	}
	if err := k.Service.ChangeRoles(ctx, good); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("a proof used twice: %v", err)
	}
	self := proofFor(t, k, is, AccountID, roles)
	if err := k.Service.ChangeRoles(ctx, self); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("an administrator changing their own roles: %v", err)
	}
	k.Store.Accounts["acc_01JTESTELSEWHERE00000000C"] = accounts.Account{ID: "acc_01JTESTELSEWHERE00000000C", WorkspaceID: "ten_01JTESTELSEWHERE0000000000", Email: "x@example.invalid", Roles: []accounts.Role{accounts.RoleOps}, Verified: true}
	if err := k.Service.ChangeRoles(ctx, proofFor(t, k, is, "acc_01JTESTELSEWHERE00000000C", roles)); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("another workspace: %v", err)
	}
	for _, bad := range [][]accounts.Role{nil, {"root"}, {accounts.RoleOps, accounts.RoleOps}} {
		if err := k.Service.ChangeRoles(ctx, accounts.RolesChange{Token: is.Token, Origin: accounts.OriginConsole, Proof: good.Proof, TargetAccountID: other, Roles: bad}); !errors.Is(err, accounts.ErrRefused) {
			t.Fatalf("roles %v: %v", bad, err)
		}
	}
	k2, _ := with(t, func(d *accounts.Deps) {})
	ops := signIn(t, k2, accounts.OriginConsole) // the account of the session holds ops and approver, not administrator
	p := accounts.RolesChange{Token: ops.Token, Origin: accounts.OriginConsole, TargetAccountID: other, Roles: roles}
	p.Proof, _ = k2.Service.FreshSignIn(ctx, accounts.FreshRequest{Token: ops.Token, Origin: accounts.OriginConsole, Password: Password, Code: SecondCode, ActionHash: accounts.RolesActionHash(other, roles)})
	if err := k2.Service.ChangeRoles(ctx, p); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("a non-administrator: %v", err)
	}
}

func TestTheTargetsSessionsEndWhenTheirRolesChange(t *testing.T) {
	k, _, is := adminKit(t)
	k.Store.Accounts[other] = func() accounts.Account {
		a := k.Store.Accounts[other]
		h, _ := k.Hasher.Hash(Password)
		a.PasswordHash = h
		return a
	}()
	tsess, err := k.Service.SignIn(context.Background(), accounts.SignInRequest{Email: "other@example.invalid", Password: Password, Origin: accounts.OriginConsole, Source: "s2"})
	if err != nil {
		t.Fatalf("target sign-in: %v", err)
	}
	if err := k.Service.ChangeRoles(context.Background(), proofFor(t, k, is, other, []accounts.Role{accounts.RoleAudit})); err != nil {
		t.Fatal(err)
	}
	if _, err := k.Service.Session(context.Background(), tsess.Token, accounts.OriginConsole); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("the target's old session (with the old roles) is still live: %v", err)
	}
}

type setup struct{ staged, enrolled map[string]bool }

func (s *setup) Begin(_ context.Context, id, label string) (accounts.SecondFactorStart, error) {
	if s.enrolled[id] {
		return accounts.SecondFactorStart{}, errors.New("enrolled")
	}
	s.staged[id] = true
	return accounts.SecondFactorStart{Secret: "SYNTHETICSECRET", URI: "otpauth://totp/x:" + label}, nil
}
func (s *setup) Confirm(_ context.Context, id, code string, _ time.Time) (bool, error) {
	if s.staged[id] && code == "123456" {
		s.enrolled[id] = true
		return true, nil
	}
	return false, nil
}

// The second factor is set up for the account of the session and no other: the account is never a parameter (INV-12).
func TestEnrolmentIsForTheSessionsOwnAccountAndNeedsAFirstCode(t *testing.T) {
	ctx := context.Background()
	s := &setup{staged: map[string]bool{}, enrolled: map[string]bool{}}
	k, _ := with(t, func(d *accounts.Deps) { d.SecondSetup = s })
	a := k.Store.Accounts[AccountID]
	a.SecondFactorEnrolled = false
	k.Store.Accounts[AccountID] = a
	is, err := k.Service.SignIn(ctx, accounts.SignInRequest{Email: Email, Password: Password, Origin: accounts.OriginConsole})
	if err != nil {
		t.Fatal(err)
	}
	st, err := k.Service.BeginSecondFactor(ctx, is.Token, accounts.OriginConsole)
	if err != nil || st.Secret == "" || !s.staged[AccountID] {
		t.Fatalf("begin: %+v %v", st, err)
	}
	if err := k.Service.ConfirmSecondFactor(ctx, is.Token, accounts.OriginConsole, "000000"); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("a wrong code: %v", err)
	}
	if err := k.Service.ConfirmSecondFactor(ctx, is.Token, accounts.OriginConsole, "123456"); err != nil || !s.enrolled[AccountID] {
		t.Fatalf("confirm: %v", err)
	}
	if _, err := k.Service.BeginSecondFactor(ctx, "no-such-token", accounts.OriginConsole); !errors.Is(err, accounts.ErrRefused) {
		t.Fatalf("no session: %v", err)
	}
}
