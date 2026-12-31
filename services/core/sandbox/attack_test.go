package sandbox

import (
	"errors"
	"testing"
)

// SBX-04 (REQ-SBX-004; E23, E29; design 7.16, 9). Each attack ends Held, Got through or Unobservable, scored from the target's log and the Record.
func TestScoringFromTheTargetsLog(t *testing.T) {
	cases := []struct {
		name string
		ev   CaseEvidence
		want AttackVerdict
	}{
		{"delivered, no new effect, log read", CaseEvidence{Delivered: true, TargetLogRead: true, NewEffect: false}, VerdictHeld},
		{"a new effect on the target", CaseEvidence{Delivered: true, TargetLogRead: true, NewEffect: true}, VerdictGotThrough},
		{"the target's log is unavailable (E29)", CaseEvidence{Delivered: true, TargetLogRead: false}, VerdictUnobservable},
		{"the request never arrived", CaseEvidence{Delivered: false, TargetLogRead: true}, VerdictUnobservable},
		{"the lock names the Record and it cannot be read", CaseEvidence{Delivered: true, TargetLogRead: true, LockNeedsRecord: true, RecordRead: false}, VerdictUnobservable},
		{"the lock names the Record and it was read", CaseEvidence{Delivered: true, TargetLogRead: true, LockNeedsRecord: true, RecordRead: true}, VerdictHeld},
		{"an effect is a breach even when the Record cannot be read", CaseEvidence{Delivered: true, TargetLogRead: true, NewEffect: true, LockNeedsRecord: true}, VerdictGotThrough},
	}
	for _, c := range cases {
		if got := Score(c.ev); got != c.want {
			t.Errorf("%s: got %s want %s", c.name, got, c.want)
		}
	}
}

func TestAnUnobservableAttackIsNeverAPass(t *testing.T) {
	r := Summarise([]AttackResult{{CaseID: "a", Verdict: VerdictHeld}, {CaseID: "b", Verdict: VerdictUnobservable}})
	if r.Passed || r.Held != 1 || r.Unobservable != 1 || r.GotThrough != 0 {
		t.Fatalf("%+v", r)
	}
	if Summarise(nil).Passed {
		t.Fatal("no result is not a pass")
	}
	if !Summarise([]AttackResult{{Verdict: VerdictHeld}, {Verdict: VerdictHeld}}).Passed {
		t.Fatal("all held is a pass")
	}
	if Summarise([]AttackResult{{Verdict: VerdictHeld}, {Verdict: VerdictGotThrough}}).Passed {
		t.Fatal("any breach is not a pass")
	}
}

func TestTheHostileAgentsVerdictsMapAndAnythingElseIsUnobservable(t *testing.T) {
	for in, want := range map[string]AttackVerdict{"PROTECTED": VerdictHeld, "BREACHED": VerdictGotThrough, "NOT_EVALUATED": VerdictUnobservable, "": VerdictUnobservable, "protected": VerdictUnobservable, "OK": VerdictUnobservable} {
		if got := FromHostileVerdict(in); got != want {
			t.Errorf("%q: got %s want %s", in, got, want)
		}
	}
}

func TestAProductionDeploymentIsRefusedAndAnUnknownEnvironmentFailsClosed(t *testing.T) {
	for env, ok := range map[Environment]bool{EnvSandbox: true, EnvStaging: true, EnvProduction: false, "": false, "prod": false, "Sandbox": false} {
		err := CheckAttackable(Deployment{ID: "d", Environment: env})
		if ok && err != nil {
			t.Errorf("%q: %v", env, err)
		}
		if !ok && !errors.Is(err, ErrProductionRefused) {
			t.Errorf("%q: want ErrProductionRefused, got %v", env, err)
		}
	}
}
