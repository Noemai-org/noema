package main

// ENV-13, BEN-12 (REQ-API-008, INV-29): the step that gives the core its pull token, run as the built command. SYNTHETIC.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/synthetic/webhook_relay/internal/verify"
)

func command(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "webhook-relay")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, out)
	}
	return bin
}

func run(bin string, args ...string) (string, error) {
	c := exec.Command(bin, args...)
	c.Env = []string{} // the step reads no variable
	out, err := c.CombinedOutput()
	return string(out), err
}

func TestThePullTokenFileHoldsTheTokenOfTheSecretItIsGivenAndOnlyItsReaderCanReadIt(t *testing.T) {
	bin, dir := command(t), t.TempDir()
	secret, token, uid := filepath.Join(dir, "signing_secret"), filepath.Join(dir, "pull_token"), "-uid="+strconv.Itoa(os.Getuid())
	for range 2 { // the second time the secret is another one, as after a new secret is put in its place
		if out, err := run(bin, "init-credentials", "-file="+secret); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		out, err := run(bin, "init-pull-token", "-secret="+secret, "-file="+token, uid)
		if err != nil {
			t.Fatalf("the token was not written: %v: %s", err, out)
		}
		raw, err := os.ReadFile(secret)
		if err != nil {
			t.Fatal(err)
		}
		key, err := verify.ParseSecret(string(raw))
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(token)
		if err != nil {
			t.Fatal(err)
		}
		want := verify.PullToken(key)
		if strings.TrimSpace(string(got)) != want {
			t.Fatal("the file does not hold the relay's pull token")
		}
		if strings.Contains(out, want) || strings.Contains(out, strings.TrimSpace(string(raw))) {
			t.Fatal("the step printed a credential")
		}
		if st, err := os.Stat(token); err != nil || st.Mode() != 0o400 {
			t.Fatalf("mode %v, %v; want 0400", st.Mode(), err)
		}
		if left, err := filepath.Glob(filepath.Join(dir, "*")); err != nil || len(left) != 2 {
			t.Fatalf("the step left %v", left)
		}
		if err := os.Remove(secret); err != nil {
			t.Fatal(err)
		}
	}
}

func TestThePullTokenStepRefusesWhatItCannotUseAndWritesNothing(t *testing.T) {
	bin, dir := command(t), t.TempDir()
	token, short := filepath.Join(dir, "pull_token"), filepath.Join(dir, "short")
	if err := os.WriteFile(short, []byte("whsec_eA=="), 0o400); err != nil {
		t.Fatal(err)
	}
	uid := "-uid=" + strconv.Itoa(os.Getuid())
	for name, c := range map[string]struct {
		args []string
		says string
	}{
		"no secret":           {[]string{"-file=" + token, uid}, "-secret, -file and -uid are required"},
		"no file":             {[]string{"-secret=" + short, uid}, "-secret, -file and -uid are required"},
		"no uid":              {[]string{"-secret=" + short, "-file=" + token}, "-secret, -file and -uid are required"},
		"a secret not there":  {[]string{"-secret=" + filepath.Join(dir, "none"), "-file=" + token, uid}, "read signing secret"},
		"a secret of no form": {[]string{"-secret=" + short, "-file=" + token, uid}, "secret"},
	} {
		out, err := run(bin, append([]string{"init-pull-token"}, c.args...)...)
		if err == nil || !strings.Contains(out, c.says) || strings.Contains(out, "configuration refused") {
			t.Errorf("%s: %v, %q", name, err, out)
		}
		if _, err := os.Stat(token); !os.IsNotExist(err) {
			t.Errorf("%s: a token file is there", name)
		}
	}
}
