package awskms_test

// SEC-24 (A2146; AGENTS §10, §11): the real-provider program is excluded from every default build and every CI job, refuses to run without the account settings, and no workflow in the repository runs it.
// Nothing runs without the Founder: this test reads the files, it runs no provider call.

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheRealProviderProgramIsBehindABuildTagAndNoWorkflowRunsIt(t *testing.T) {
	b, err := os.ReadFile("realprovider_test.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(b), "//go:build realprovider\n") {
		t.Fatal("realprovider_test.go is not behind the realprovider build tag")
	}
	for _, f := range []string{"admin.go", "build.go", "policy.go", "rotation.go", "settings.go", "doc.go", "drill_test.go"} {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(src), "go:build realprovider") {
			t.Errorf("%s is behind the tag: only the real-provider test may be", f)
		}
	}
	root := "../../../../../"
	err = filepath.WalkDir(filepath.Join(root, ".github"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		src, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		if strings.Contains(string(src), "realprovider") || strings.Contains(string(src), "run_realprovider") || strings.Contains(string(src), "NOEMA_KMS_") {
			t.Errorf("%s runs or names the real-provider program: it runs only when the Founder provides the account", p)
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestTheRealProviderScriptRefusesWithoutTheAccountSettings(t *testing.T) {
	cmd := exec.Command("sh", "./run_realprovider.sh")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	out, err := cmd.CombinedOutput()
	ee, ok := err.(*exec.ExitError)
	if !ok || ee.ExitCode() != 2 || !strings.Contains(string(out), "NOT RUN") {
		t.Fatalf("the script did not refuse: err=%v out=%s", err, out)
	}
	for _, v := range []string{"NOEMA_KMS_SETTINGS", "NOEMA_KMS_EVIDENCE", "NOEMA_KMS_FIRST_VERSION"} {
		if !strings.Contains(string(out), v) {
			t.Errorf("the refusal does not name %s", v)
		}
	}
}

func TestNothingInThePackageHoldsARealCredentialOrAccount(t *testing.T) {
	for _, f := range []string{"settings_test.go", "build_test.go", "admin_test.go", "wire_test.go", "rotation_test.go", "faults_test.go", "realprovider_test.go", "run_realprovider.sh"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		for _, bad := range []string{"AKIA", "ASIA", "amazonaws.com", "-----BEGIN"} {
			if strings.Contains(s, bad) {
				t.Errorf("%s contains %q", f, bad)
			}
		}
	}
}
