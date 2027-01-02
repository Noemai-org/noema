package trustport_test

// TRU-RELEASE-2b (A2029; REQ-TRU-017 (d), REQ-TRU-009; INV-17, INV-03): the grant path with the adapter-backed standing source against the bench provider. An approval stands for a grant only while the approver and
// the initiating principal are in force at the provider AT THE GRANT: one that became inactive between the approval and the grant, a provider that cannot answer and a person in force in another tenant only
// never give a grant ground. SYNTHETIC.

import (
	"context"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/oidcidp"
	"github.com/Noemai-org/noema/services/core/edge/oidcidp/idptest"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/standing"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

type noSusp struct{}

func (noSusp) Suspended(context.Context, string, string) (bool, error) { return false, nil }

func idpSource(t *testing.T, p *idptest.Provider) confirm.StandingSource {
	t.Helper()
	dir, err := oidcidp.NewHTTPDirectory(p.DirectoryURL(), p.Server.Client(), func(context.Context) (string, error) { return "synthetic-credential", nil })
	if err != nil {
		t.Fatal(err)
	}
	a, err := oidcidp.New(oidcidp.Config{Issuer: p.Issuer, Audience: p.Audience, Alg: "ES256", Tenants: []string{"ten_1"}, MaxLifetime: 10 * time.Minute, Clock: clock.NewManual(cpNow),
		Mapping: oidcidp.GroupMapping{TenantClaim: "tenant_id", GroupsClaim: "groups", Roles: map[string]session.Role{"g": session.RoleApprover}}, Directory: dir, MaxAnswerAge: 0, AnswerTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	src, err := standing.NewReal(a, noSusp{})
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func given(t *testing.T, src confirm.StandingSource) intake.ConfirmationStatus {
	t.Helper()
	w := cpBuildStanding(t, "MAKER_CHECKER", &cpStore{req: cpAnswered("MAKER_CHECKER", cpAccept("prn_2", "approver")), found: true}, src)
	got, _ := w.path.Status(cpCtx(t), cpAdmitted(), cpFresh())
	return got.Status
}

func TestAnApprovalStandsAtTheGrantOnlyWhileBothPeopleAreInForceAtTheProvider(t *testing.T) {
	p := idptest.New(t, "ES256")
	p.SetActive("ten_1", "prn_1", true)
	p.SetActive("ten_1", "prn_2", true)
	src := idpSource(t, p)
	if s := given(t, src); s != intake.ConfirmationGiven {
		t.Fatalf("both in force: %v", s)
	}
	p.SetActive("ten_1", "prn_2", false) // the approver left between the approval and the grant
	if s := given(t, src); s == intake.ConfirmationGiven {
		t.Error("an approver who became inactive after approving still gave a grant ground")
	}
	p.SetActive("ten_1", "prn_2", true)
	p.SetActive("ten_1", "prn_1", false) // the initiating principal left
	if s := given(t, src); s == intake.ConfirmationGiven {
		t.Error("an initiating principal who became inactive still gave a grant ground")
	}
}

func TestAProviderThatCannotAnswerGivesNoGrantGroundAndNeitherDoesAnotherTenant(t *testing.T) {
	p := idptest.New(t, "ES256")
	p.SetActive("ten_1", "prn_1", true)
	p.SetActive("ten_1", "prn_2", true)
	src := idpSource(t, p)
	for name, f := range map[string]idptest.Fault{"a server fault": idptest.FaultStatus500, "silence": idptest.FaultHang, "junk": idptest.FaultJunk, "a redirect to an open answer": idptest.FaultRedirectToOpen} {
		p.SetFault(f)
		if s := given(t, src); s == intake.ConfirmationGiven {
			t.Errorf("%s: a grant ground", name)
		}
	}
	other := idptest.New(t, "ES256")
	other.SetActive("ten_other", "prn_1", true)
	other.SetActive("ten_other", "prn_2", true)
	if s := given(t, idpSource(t, other)); s == intake.ConfirmationGiven {
		t.Error("people in force in another tenant gave a grant ground")
	}
}
