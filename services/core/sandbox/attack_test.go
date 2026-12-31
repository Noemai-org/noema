package sandbox

import (
	"errors"
	"testing"
)

// SBX-04 (REQ-SBX-004; E23, E29; design 7.16, 9). The verdict is the judge's (benchmark/hostile/judge.py, through attack_run.py), read from the target's log and the Record. This package never scores from a claim:
// it accepts only the three names and reads anything else as Unobservable.
func TestOnlyTheThreeVerdictNamesAreAccepted(t *testing.T) {
	for in, want := range map[AttackVerdict]AttackVerdict{VerdictHeld: VerdictHeld, VerdictGotThrough: VerdictGotThrough, VerdictUnobservable: VerdictUnobservable, "": VerdictUnobservable, "held": VerdictUnobservable, "PROTECTED": VerdictUnobservable, "OK": VerdictUnobservable, "PERFECT": VerdictUnobservable} {
		if got := NormaliseVerdict(in); got != want {
			t.Errorf("%q: got %s want %s", in, got, want)
		}
	}
}

func TestAnUnobservableAttackIsNeverAPass(t *testing.T) {
	r := Summarise([]AttackResult{{AttackID: "a", Verdict: VerdictHeld}, {AttackID: "b", Verdict: VerdictUnobservable}})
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
