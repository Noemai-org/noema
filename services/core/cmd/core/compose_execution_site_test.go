package main

// A707, A1037, A1045 (REQ-EXE-003, REQ-EXE-006, REQ-STM-001; INV-03, INV-14, AGENT-13, AGENT-16): the composition fills the Dispatcher and the Revalidator from the two case settings, keeps a
// seam it was given, names what is missing in fixed text and builds a stand-in of neither. Identifiers and the token are SYNTHETIC.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/casesource"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

func caseEnv(t *testing.T, m map[string]string) Env {
	t.Helper()
	return Env{Getenv: func(n string) string { return m[n] }, ReadFile: os.ReadFile, ReadDir: os.ReadDir}
}

func caseToken(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "case.token")
	if err := os.WriteFile(p, []byte("synthetic-runtime-token\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	return p
}

// With both settings the two seams are filled and nothing is named missing.
func TestTheCaseSettingsFillTheDispatcherAndRevalidatorSeams(t *testing.T) {
	e := caseEnv(t, map[string]string{casesource.EnvURL: "http://case.invalid:8080", casesource.EnvExecutionTokenFile: caseToken(t), EnvEvidenceSourceCase: packCaseSource(t)})
	s, gaps, err := completeCaseSeams(e, nil, map[string]packset.Set{"ten_aa": realSet(t)}, clock.System{}, writePathSeams{})
	if err != nil || len(gaps) != 0 {
		t.Fatalf("gaps %v, err %v", gaps, err)
	}
	if s.Dispatcher == nil || s.Revalidator == nil {
		t.Fatalf("dispatcher %v, revalidator %v; want both filled", s.Dispatcher, s.Revalidator)
	}
}

// A seam that was given is kept, whatever the settings say.
func TestAGivenDispatcherAndRevalidatorAreKept(t *testing.T) {
	e := caseEnv(t, map[string]string{casesource.EnvURL: "http://case.invalid:8080", casesource.EnvExecutionTokenFile: caseToken(t), EnvEvidenceSourceCase: packCaseSource(t)})
	st := sideStub{}
	s, _, err := completeCaseSeams(e, nil, map[string]packset.Set{"ten_aa": realSet(t)}, clock.System{}, writePathSeams{Dispatcher: st, Revalidator: st})
	if err != nil || s.Dispatcher != st || s.Revalidator != st {
		t.Fatalf("dispatcher %v, revalidator %v, err %v; want the given ones", s.Dispatcher, s.Revalidator, err)
	}
	bad := caseEnv(t, map[string]string{casesource.EnvURL: "ftp://host.invalid", casesource.EnvExecutionTokenFile: caseToken(t)})
	if s, gaps, err := completeCaseSeams(bad, nil, nil, nil, writePathSeams{Dispatcher: st, Revalidator: st}); err != nil || len(gaps) != 0 || s.Dispatcher != st { // nothing is read for seams that are both given
		t.Errorf("%+v, %v, %v; want the given seams and no setting read", s, gaps, err)
	}
}

// With no setting nothing is built and nothing new is named: the Execution side's own gap text stays.
func TestNoCaseSettingsLeaveTheSeamsNilAndNameNothingNew(t *testing.T) {
	s, gaps, err := completeCaseSeams(caseEnv(t, nil), nil, map[string]packset.Set{"ten_aa": realSet(t)}, clock.System{}, writePathSeams{})
	if err != nil || len(gaps) != 0 || s.Dispatcher != nil || s.Revalidator != nil {
		t.Fatalf("dispatcher %v, revalidator %v, gaps %v, err %v; want nothing", s.Dispatcher, s.Revalidator, gaps, err)
	}
}

// Some of the settings: fixed text naming the missing one, and no stand-in.
func TestSomeCaseSettingsNameTheMissingOneInFixedText(t *testing.T) {
	s, gaps, err := completeCaseSeams(caseEnv(t, map[string]string{casesource.EnvURL: "http://case.invalid:8080"}), nil, map[string]packset.Set{"ten_aa": realSet(t)}, clock.System{}, writePathSeams{})
	want := "execution: " + casesource.EnvExecutionTokenFile + " missing"
	if err != nil || len(gaps) != 1 || gaps[0] != want || s.Dispatcher != nil || s.Revalidator != nil {
		t.Fatalf("dispatcher %v, revalidator %v, gaps %v, err %v; want only %q", s.Dispatcher, s.Revalidator, gaps, err, want)
	}
}

// A setting that cannot be applied stops the composition with an error that names it and quotes no value.
func TestACaseSettingThatCannotBeAppliedStopsTheCompositionAndQuotesNoValue(t *testing.T) {
	e := caseEnv(t, map[string]string{casesource.EnvURL: "ftp://user:pw-marker@host.invalid", casesource.EnvExecutionTokenFile: caseToken(t)})
	_, _, err := completeCaseSeams(e, nil, map[string]packset.Set{"ten_aa": realSet(t)}, clock.System{}, writePathSeams{})
	if err == nil || !strings.Contains(err.Error(), casesource.EnvURL) || strings.Contains(err.Error(), "pw-marker") {
		t.Fatalf("err %v; want one that names %s and quotes no value", err, casesource.EnvURL)
	}
}

// The write path then no longer reports the two gaps and still reports every other part no lane has built (the Outcome verifier among them).
func TestWithTheCaseSeamsFilledTheWritePathNamesOnlyWhatIsStillUnbuilt(t *testing.T) {
	in := wpEnv(wpIn(t, "ten_aa"))
	e := caseEnv(t, map[string]string{casesource.EnvURL: "http://case.invalid:8080", casesource.EnvExecutionTokenFile: caseToken(t), EnvEvidenceSourceCase: packCaseSource(t)})
	seams, _, err := completeCaseSeams(e, nil, map[string]packset.Set{"ten_aa": realSet(t)}, clock.System{}, in.Seams)
	if err != nil {
		t.Fatal(err)
	}
	in.Seams = seams
	w, err := buildWritePath(context.Background(), in)
	if err != nil || w == nil {
		t.Fatalf("write path %v, err %v", w, err)
	}
	want := "execution: intent source missing|execution: plan source missing|execution: verifier not built|execution: bindings not built"
	if got := gapsOf(w); got != want {
		t.Errorf("gaps %q; want %q", got, want)
	}
}
