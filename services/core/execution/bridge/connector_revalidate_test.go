package bridge_test

// SYNTHETIC. GW1 (A1320; REQ-EXE-004; INV-03, INV-17): E7 of a governed write re-reads the target's own state, fresh, and passes only while the version the grant was issued against is the version now.
// Anything that cannot be read, or that names no version to compare, is an error: the grant is void, never passed.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

type stateReader struct {
	token string
	err   error
	asked []string
}

func (s *stateReader) ReadState(_ context.Context, r contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error) {
	s.asked = append(s.asked, string(r.TenantId)+" "+string(r.SubjectRef))
	return contracts.ActionConnectorV1ReadStateResponse{VersionToken: s.token}, s.err
}

func grantOf(versions ...controller.TargetVersion) controller.Grant {
	return controller.Grant{TenantID: "ten_synthetic01", TargetRef: "x.thing:T1", TargetVersions: versions}
}

var governedStep = controller.PlanStep{CapabilityID: "x.cap.make", RevalidationReads: []string{"original.status", "original.amount"}}

func TestTheGovernedRevalidationPassesOnlyWhileTheGrantsVersionIsTheVersionNow(t *testing.T) {
	g := grantOf(controller.TargetVersion{ResourceRef: "x.thing:T1", Source: "t", VersionToken: "v7"})
	r := &stateReader{token: "v7"}
	got, err := bridge.ConnectorRevalidator{Connector: r}.Revalidate(context.Background(), g, governedStep)
	if err != nil || !got.Passed || len(r.asked) != 1 || r.asked[0] != "ten_synthetic01 x.thing:T1" {
		t.Fatalf("got %+v, %v, asked %v", got, err, r.asked)
	}
	r.token = "v8"
	got, err = bridge.ConnectorRevalidator{Connector: r}.Revalidate(context.Background(), g, governedStep)
	if err != nil || got.Passed || len(got.ChangedFacts) != 2 || got.ChangedFacts[0] != "original.status" {
		t.Fatalf("a changed version passed or named nothing: %+v, %v", got, err)
	}
}

func TestTheGovernedRevalidationIsAnErrorWhenItCannotCompare(t *testing.T) {
	for name, tc := range map[string]struct {
		g controller.Grant
		r *stateReader
	}{
		"unreadable":              {grantOf(controller.TargetVersion{ResourceRef: "x.thing:T1", VersionToken: "v7"}), &stateReader{err: errors.New("down")}},
		"no version in the grant": {grantOf(), &stateReader{token: "v7"}},
		"another resource":        {grantOf(controller.TargetVersion{ResourceRef: "x.thing:T2", VersionToken: "v7"}), &stateReader{token: "v7"}},
		"no version now":          {grantOf(controller.TargetVersion{ResourceRef: "x.thing:T1", VersionToken: "v7"}), &stateReader{token: ""}},
	} {
		if got, err := (bridge.ConnectorRevalidator{Connector: tc.r}).Revalidate(context.Background(), tc.g, governedStep); err == nil || got.Passed {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
	if _, err := (bridge.ConnectorRevalidator{}).Revalidate(context.Background(), grantOf(), governedStep); err == nil {
		t.Error("no connector: no error")
	}
}

// A1425: the token is opaque. A 64-character hexadecimal token, one with punctuation and a short one are compared for equality and nothing else; a token that differs in one character voids.
func TestTheGovernedRevalidationTreatsTheTokenAsOpaqueEquality(t *testing.T) {
	long := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	for _, tok := range []string{long, "A:b/c-1_2", "7"} {
		g := grantOf(controller.TargetVersion{ResourceRef: "x.thing:T1", Source: "t", VersionToken: tok})
		got, err := bridge.ConnectorRevalidator{Connector: &stateReader{token: tok}}.Revalidate(context.Background(), g, governedStep)
		if err != nil || !got.Passed {
			t.Errorf("token %q did not pass: %+v, %v", tok, got, err)
		}
		got, err = bridge.ConnectorRevalidator{Connector: &stateReader{token: tok + "x"}}.Revalidate(context.Background(), g, governedStep)
		if err != nil || got.Passed {
			t.Errorf("token %q passed against a changed one: %+v, %v", tok, got, err)
		}
	}
}
