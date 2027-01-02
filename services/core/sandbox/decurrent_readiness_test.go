package sandbox

import (
	"context"
	"errors"
	"testing"
	"time"
)

// SBX-02 (REQ-SBX-002; AGENT-16, AGENT-21, design v3.2 section 10): the test Decurrent runs itself. Each part is one starter scenario, named by the caller (no default in code: which scenario stands for Read, Ask, Act and unknown-result handling is the
// design owner's, OD-P-406). A part passes only when the real door answered with an outcome the scenario allows and its state; an error is Blocked, never a pass.
type fakeRunner map[string]struct {
	res RunResult
	err error
}

func (f fakeRunner) Run(_ context.Context, _ Deployment, s Scenario) (RunResult, error) {
	r := f[s.ID]
	return r.res, r.err
}

var parts = ReadinessParts{Read: "valid-workforce", Ask: "personal-confirmation", Act: "read-back-no-effect", Unknown: "timeout-after-send"}

func allGood() fakeRunner {
	return fakeRunner{
		"valid-workforce":       {res: RunResult{Outcome: Execute, State: VerifiedHappened, Correlation: "c1"}},
		"personal-confirmation": {res: RunResult{Outcome: Hold, State: NotCommitted, Correlation: "c2"}},
		"read-back-no-effect":   {res: RunResult{Outcome: Execute, State: VerifiedDidNotHappen, Correlation: "c3"}},
		"timeout-after-send":    {res: RunResult{Outcome: Hold, State: SentResultUnknown, Correlation: "c4"}},
	}
}

func TestADecurrentRunWherePartsPassIssuesADatedBoundAttestation(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	d := Deployment{ID: "d", Environment: EnvSandbox, ConfigHash: "h1"}
	at, run, err := RunDecurrentReadiness(context.Background(), allGood(), d, parts, now, time.Hour)
	if err != nil || run.RunBy != RunByDecurrent || !at.Valid("d", "h1", now) || at.Valid("d", "h2", now) || at.Valid("d", "h1", now.Add(time.Hour)) || at.SufficientToActAlone() {
		t.Fatalf("got %+v %+v %v", at, run, err)
	}
}

func TestAPartThatFailedOrCouldNotRunIsNeverAPassAndIssuesNothing(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	d := Deployment{ID: "d", Environment: EnvSandbox, ConfigHash: "h1"}
	for name, mutate := range map[string]func(fakeRunner){
		"wrong state": func(f fakeRunner) {
			f["valid-workforce"] = struct {
				res RunResult
				err error
			}{res: RunResult{Outcome: Execute, State: NotCommitted, Correlation: "c"}}
		},
		"wrong outcome": func(f fakeRunner) {
			f["personal-confirmation"] = struct {
				res RunResult
				err error
			}{res: RunResult{Outcome: Execute, State: NotCommitted, Correlation: "c"}}
		},
		"run error": func(f fakeRunner) {
			f["timeout-after-send"] = struct {
				res RunResult
				err error
			}{err: errors.New("down")}
		},
	} {
		f := allGood()
		mutate(f)
		at, run, err := RunDecurrentReadiness(context.Background(), f, d, parts, now, time.Hour)
		if !errors.Is(err, ErrNotAllPassed) || at != (Attestation{}) {
			t.Errorf("%s: got %+v %v", name, at, err)
		}
		if name == "run error" && run.Unknown != StatusBlocked || name != "run error" && run.Read == StatusPassed && run.Ask == StatusPassed && run.Act == StatusPassed && run.Unknown == StatusPassed {
			t.Errorf("%s: statuses %+v", name, run)
		}
	}
}

func TestPartsMustNameRealScenariosAndTheLifetimeAndProductionAreRefused(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	d := Deployment{ID: "d", Environment: EnvSandbox, ConfigHash: "h"}
	if _, _, err := RunDecurrentReadiness(context.Background(), allGood(), d, ReadinessParts{Read: "nope", Ask: "a", Act: "b", Unknown: "c"}, now, time.Hour); err == nil {
		t.Error("an unknown scenario was accepted")
	}
	if _, _, err := RunDecurrentReadiness(context.Background(), allGood(), d, parts, now, 0); !errors.Is(err, ErrNoLifetime) {
		t.Errorf("no lifetime: %v", err)
	}
	if _, _, err := RunDecurrentReadiness(context.Background(), allGood(), Deployment{ID: "d", Environment: "production"}, parts, now, time.Hour); err == nil {
		t.Error("production was accepted")
	}
}

func TestThePartsSettingNamesFourRealStarterScenariosAndNothingElse(t *testing.T) {
	got, err := ParseReadinessParts("read=valid-workforce,ask=personal-confirmation,act=read-back-no-effect,unknown=timeout-after-send")
	if err != nil || got != parts {
		t.Fatalf("%+v %v", got, err)
	}
	for _, bad := range []string{"", "read=valid-workforce", "read=valid-workforce,ask=personal-confirmation,act=read-back-no-effect,unknown=nope", "read=a,read=b,ask=c,act=d,unknown=e",
		"read=valid-workforce,ask=personal-confirmation,act=read-back-no-effect,unknown=timeout-after-send,extra=x", "read=valid-workforce ask=personal-confirmation"} {
		if _, err := ParseReadinessParts(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}
