package main

// EXE-18 (INV-12, AGENT-10, REQ-TRU-017, REQ-SEC-001; A2209, the review finding on noema#1628): who sets a tenant's first modes is what the operator's identity provider signed, never what the command line says.
// One token for each setting; one that is refused and nothing is opened or changed. SYNTHETIC.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
)

func TestTheCommandLineCannotNameTheOperator(t *testing.T) {
	if _, ok := parseArgs(append(goodArgs(), "--operator", "provisioner_1")); ok {
		t.Error("an operator named by an argument was accepted: nothing shows who that is")
	}
	if strings.Contains(usage, "--operator NAME") {
		t.Error("the usage asks for the name of an operator")
	}
}

// actors are who the Record shows for each event of the tenant's settings, in order.
func (w *world) actors() []string {
	w.t.Helper()
	rows, err := w.admin.Query(context.Background(), `SELECT actor FROM record_event WHERE tenant_id = 'ten_aa' AND event_type = 'CONFIG_CHANGED' ORDER BY seq`)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			w.t.Fatal(err)
		}
		out = append(out, a)
	}
	return out
}

func TestEachSettingIsOnTheRecordAsTheOperatorItsOwnTokenShows(t *testing.T) {
	w := newWorld(t, true)
	seeds, err := parseSeeds([]byte(`[` + seedA + `,` + seedB + `]`))
	if err != nil {
		t.Fatal(err)
	}
	in := w.idp.token("ten_aa", seeds[0], func(c map[string]any) { c["sub"] = "first_person" }) + "\n" + w.idp.token("ten_aa", seeds[1], func(c map[string]any) { c["sub"] = "second_person" }) + "\n"
	if code, _, e := w.runWithTokens(`[`+seedA+`,`+seedB+`]`, in, goodArgs(), opens(w)); code != exitDone {
		t.Fatalf("%d %q", code, e)
	}
	if got := strings.Join(w.actors(), " "); got != "operator:first_person operator:first_person operator:second_person" {
		t.Errorf("the Record shows %q", got)
	}
	if n := w.count(`SELECT count(*) FROM operator_token_spent WHERE tenant_id = 'ten_aa'`); n != 2 {
		t.Errorf("%d tokens are spent; want the two", n)
	}
}

func TestATokenThatIsNotForThisSettingOpensAndChangesNothing(t *testing.T) {
	w := newWorld(t, true)
	seeds, err := parseSeeds([]byte(`[` + seedA + `,` + seedB + `]`))
	if err != nil {
		t.Fatal(err)
	}
	a, b := seeds[0], seeds[1]
	good := func() string { return w.idp.token("ten_aa", a, nil) }
	edited := func(change func(map[string]any)) string { return w.idp.token("ten_aa", b, change) }
	for name, in := range map[string]string{
		"no token at all":               "",
		"one token short":               good() + "\n",
		"one token too many":            good() + "\n" + edited(nil) + "\n" + edited(nil) + "\n",
		"an empty line for a token":     good() + "\n\n",
		"the tokens in the wrong order": edited(nil) + "\n" + good() + "\n",
		"another tenant's":              good() + "\n" + w.idp.token("ten_bb", b, nil) + "\n",
		"another setting's":             good() + "\n" + good() + "\n",
		"another provider's key":        good() + "\n" + newIDP(t, w.idp.now).token("ten_aa", b, nil) + "\n",
		"another issuer's":              good() + "\n" + edited(func(c map[string]any) { c["iss"] = "someone-else" }) + "\n",
		"a customer's audience":         good() + "\n" + edited(func(c map[string]any) { c["aud"] = "noema-core" }) + "\n",
		"an expired one": good() + "\n" + edited(func(c map[string]any) {
			c["exp"] = w.idp.now.Add(-time.Minute).Unix()
			c["iat"] = w.idp.now.Add(-2 * time.Minute).Unix()
			c["auth_time"] = w.idp.now.Add(-3 * time.Minute).Unix()
		}) + "\n",
		"one that lives too long":        good() + "\n" + edited(func(c map[string]any) { c["exp"] = w.idp.now.Add(time.Hour).Unix() }) + "\n",
		"a person with no permission":    good() + "\n" + edited(func(c map[string]any) { c["permissions"] = []string{} }) + "\n",
		"a permission to open a handoff": good() + "\n" + edited(func(c map[string]any) { c["permissions"] = []string{"handoff.open"} }) + "\n",
		"a name and no token":            good() + "\nprovisioner_1\n",
		"more than the bound":            strings.Repeat("a", maxTokenBytes+1),
	} {
		opened := false
		open := func(context.Context, settings) (*modestore.Store, func(), error) {
			opened = true
			return w.store, func() {}, nil
		}
		code, out, errOut := w.runWithTokens(`[`+seedA+`,`+seedB+`]`, in, goodArgs(), open)
		if (code != exitRefused && code != exitUsage) || out != "" || opened {
			t.Errorf("%s: exit %d, output %q, opened %v", name, code, out, opened)
		}
		for _, line := range strings.Split(in, "\n") {
			if line != "" && strings.Contains(errOut, line) {
				t.Errorf("%s: the refusal repeats what was given: %q", name, errOut)
			}
		}
	}
	if n := w.count(`SELECT (SELECT count(*) FROM capability_mode_config) + (SELECT count(*) FROM handoff_setting) + (SELECT count(*) FROM record_event) + (SELECT count(*) FROM operator_token_spent)`); n != 0 {
		t.Errorf("%d rows were written", n)
	}
}

func TestTheStrengthOfTheLoginIsTheTokens(t *testing.T) { // the policy is the Founders' and has no default (AGENT-16): with none, no raise
	noPolicy := goodArgs()
	for _, f := range []string{"--operator-stepup-max-age-seconds", "--operator-stepup-allowed-amr", "--operator-stepup-possession-amr"} {
		noPolicy = without(noPolicy, f)
	}
	for name, c := range map[string]struct {
		args   []string
		change func(map[string]any)
	}{
		"no policy":               {noPolicy, nil},
		"a password only":         {goodArgs(), func(c map[string]any) { c["amr"] = []string{"pwd"} }},
		"a factor nobody allowed": {goodArgs(), func(c map[string]any) { c["amr"] = []string{"hwk", "synthetic"} }},
		"a login that is too old": {goodArgs(), func(c map[string]any) { c["auth_time"] = time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC).Unix() }},
	} {
		w := newWorld(t, true)
		seeds, err := parseSeeds([]byte(`[` + seedB + `]`))
		if err != nil {
			t.Fatal(err)
		}
		code, out, errOut := w.runWithTokens(`[`+seedB+`]`, w.idp.token("ten_aa", seeds[0], c.change)+"\n", c.args, opens(w))
		if code != exitRefused || out != "" || !strings.Contains(errOut, "STEP_UP_REQUIRED") || !strings.Contains(errOut, "handoffs stay is recorded") {
			t.Errorf("%s: exit %d %q %q", name, code, out, errOut)
		}
		if n := w.count(`SELECT count(*) FROM capability_mode_config`); n != 0 {
			t.Errorf("%s: %d modes", name, n)
		}
	}
}

func TestOneTokenIDMakesOneSetting(t *testing.T) { // REQ-TRU-017: once only
	w := newWorld(t, true)
	seeds, err := parseSeeds([]byte(`[` + seedA + `,` + seedB + `]`))
	if err != nil {
		t.Fatal(err)
	}
	same := func(c map[string]any) { c["jti"] = "jti_same" }
	code, _, errOut := w.runWithTokens(`[`+seedA+`,`+seedB+`]`, w.idp.token("ten_aa", seeds[0], same)+"\n"+w.idp.token("ten_aa", seeds[1], same)+"\n", goodArgs(), opens(w))
	if code != exitRefused || !strings.Contains(errOut, "TOKEN_REPLAYED") {
		t.Fatalf("%d %q", code, errOut)
	}
	if n := w.count(`SELECT count(*) FROM capability_mode_config`); n != 1 {
		t.Errorf("%d modes; want the first only", n)
	}
}

func TestAKeyDirectoryThatCannotBeUsedStopsTheRun(t *testing.T) {
	w := newWorld(t, true)
	w.idp.dir = t.TempDir()
	if code, _, errOut := w.runWith(`[`+seedA+`]`, goodArgs(), opens(w)); code != exitUsage || strings.Contains(errOut, w.idp.dir) {
		t.Errorf("%d %q", code, errOut)
	}
}
