package accounts

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

func validRoles(roles []Role) bool {
	if len(roles) == 0 || len(roles) > 4 {
		return false
	}
	seen := map[Role]bool{}
	for _, r := range roles {
		if !validRole(r) || seen[r] {
			return false
		}
		seen[r] = true
	}
	return true
}

func isAdministrator(roles []Role) bool {
	for _, r := range roles {
		if r == RoleAdministrator {
			return true
		}
	}
	return false
}

// SignUp is open sign-up (OD-P-367). It is off unless the Founder's flag is on, and with no provisioner it refuses. A stranger gets an invitation into a new workspace as its
// administrator: the address is proved by the link, and no password is taken here. An address that already has an account gets the same reply and the same work, but the
// invitation stored is a decoy that no account can be made from and nothing is mailed. The route limits it per source (5 in an hour, a Founder value).
func (s *Service) SignUp(ctx context.Context, email string) error {
	if !s.d.Settings.OpenSignUp || s.d.Provisioner == nil || s.d.Invites == nil || email == "" || utf8.RuneCountInString(email) > s.d.Settings.MaxEmailLength {
		return ErrRefused
	}
	_, exists, err := s.d.Accounts.ByEmail(ctx, email)
	if err != nil {
		return fmt.Errorf("accounts: read: %w", err)
	}
	workspace, err := s.d.Provisioner.NewWorkspace(ctx)
	if err != nil {
		return fmt.Errorf("accounts: provision: %w", err)
	}
	link, err := s.token()
	if err != nil {
		return err
	}
	rec := InviteRecord{TokenHash: hashToken(link), WorkspaceID: workspace, Email: email, Roles: []Role{RoleAdministrator}, ExpiresAt: s.d.Clock.Now().Add(s.d.Settings.InviteLifetime)}
	if err := s.d.Invites.PutInvite(ctx, rec); err != nil {
		return fmt.Errorf("accounts: invite: %w", err)
	}
	if exists {
		return nil // the stored invitation fails at acceptance because the address is in use; the link is never mailed
	}
	if err := s.d.Mailer.QueueInvite(ctx, InviteMessage{Email: email, Token: link}); err != nil {
		s.d.MailFailed("")
	}
	return nil
}

// RolesChange is one request to change an account's roles. The proof is a fresh sign-in bound to this exact change.
type RolesChange struct {
	Token           string
	Origin          Origin
	Proof           contracts.FreshSignInProofV1
	TargetAccountID string
	Roles           []Role
}

// RolesActionHash is the action hash a proof must carry for a roles change: the hash of the canonical form of the target and the roles, in a fixed order.
func RolesActionHash(targetAccountID string, roles []Role) string {
	names := make([]string, len(roles))
	for i, r := range roles {
		names[i] = string(r)
	}
	sort.Strings(names)
	canon, err := crypto.CanonicalJSON(map[string]any{"action": "accounts.roles.change", "target": targetAccountID, "roles": names})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(canon)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// ChangeRoles changes the roles of an account of the session's own workspace. The session must hold the administrator role, the proof must be a fresh sign-in of the same session
// bound to this change, and an administrator cannot change their own roles (so a workspace keeps an administrator). Every check that does not spend the proof comes before it,
// so a refused change does not burn the proof. The target's sessions end, and the change is audited.
func (s *Service) ChangeRoles(ctx context.Context, c RolesChange) error {
	if !validRoles(c.Roles) || c.TargetAccountID == "" {
		return ErrRefused
	}
	rec, err := s.live(ctx, c.Token, c.Origin)
	if err != nil {
		return err
	}
	if !isAdministrator(rec.Roles) || c.TargetAccountID == rec.AccountID {
		return ErrRefused
	}
	target, found, err := s.d.Accounts.ByID(ctx, c.TargetAccountID)
	if err != nil {
		return fmt.Errorf("accounts: read: %w", err)
	}
	if !found || target.WorkspaceID != rec.WorkspaceID {
		return ErrRefused
	}
	if err := s.VerifyProof(ctx, c.Proof, ProofCheck{SessionID: rec.ID, Origin: c.Origin, ActionHash: RolesActionHash(c.TargetAccountID, c.Roles)}); err != nil {
		return err
	}
	if err := s.d.Accounts.SetRoles(ctx, rec.AccountID, c.TargetAccountID, c.Roles, s.d.Clock.Now()); err != nil {
		return fmt.Errorf("accounts: roles: %w", err)
	}
	s.event("roles_changed", rec.AccountID, fmt.Sprintf("target=%s roles=%v", c.TargetAccountID, c.Roles))
	return nil
}

// BeginSecondFactor stages a second factor for the session's own account. An account that already has one is refused.
func (s *Service) BeginSecondFactor(ctx context.Context, token string, origin Origin) (SecondFactorStart, error) {
	if s.d.SecondSetup == nil {
		return SecondFactorStart{}, ErrRefused
	}
	rec, err := s.live(ctx, token, origin)
	if err != nil {
		return SecondFactorStart{}, err
	}
	acc, found, err := s.d.Accounts.ByID(ctx, rec.AccountID)
	if err != nil {
		return SecondFactorStart{}, fmt.Errorf("accounts: read: %w", err)
	}
	if !found || acc.SecondFactorEnrolled {
		return SecondFactorStart{}, ErrRefused
	}
	st, err := s.d.SecondSetup.Begin(ctx, acc.ID, acc.Email)
	if err != nil {
		return SecondFactorStart{}, ErrRefused
	}
	return st, nil
}

// ConfirmSecondFactor puts the staged second factor in force when the code from the person's app is right.
func (s *Service) ConfirmSecondFactor(ctx context.Context, token string, origin Origin, code string) error {
	if s.d.SecondSetup == nil {
		return ErrRefused
	}
	rec, err := s.live(ctx, token, origin)
	if err != nil {
		return err
	}
	ok, err := s.d.SecondSetup.Confirm(ctx, rec.AccountID, code, s.d.Clock.Now())
	if err != nil {
		return fmt.Errorf("accounts: second factor: %w", err)
	}
	if !ok {
		return ErrRefused
	}
	s.event("second_factor_enrolled", rec.AccountID, "")
	return nil
}
