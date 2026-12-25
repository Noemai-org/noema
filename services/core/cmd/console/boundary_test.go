package main

// UI-08 slice 1 (REQ-UI-003, REQ-SEC-004, INV-03, INV-25, INV-29; AGENT-22; design note 3 and 4.4 item 3): the console holds no signing key, writes nothing itself and reaches no connector, and a
// test proves it. The proof here is the build's import closure: every package linked into cmd/console is either the standard library, the database driver, or one of the few packages of this
// module named below. The database half of the proof (no privilege to write, no EXECUTE on a writer) is platform/db/console_read_test.go.

import (
	"os/exec"
	"strings"
	"testing"
)

const module = "github.com/Noemai-org/noema/services/core/"

// allowed are the module's packages the console may link, by prefix of the path under the module. Nothing else of the module may be in the closure.
var allowed = []string{
	"cmd/console",
	"console/access", "console/app", "console/oidc", "console/read", "console/secretfile", "console/session", "console/settings", "console/web",
	"internal/contracts", "platform/clock", "platform/ids",
}

// forbidden are named for a clear message: the Record's appender, the grant and signing code, the powers, every connector and provider, the Temporal client.
var forbidden = []string{
	"record/", "trust", "execution", "outcome", "evidence", "adapters", "providers", "orchestrator", "workflows", "understanding", "edge", "inputgateway", "explanation",
	"platform/connectorsdk", "platform/crypto", "platform/db", "console/oidc/idptest",
	"go.temporal.io/", "google.golang.org/grpc", "github.com/aws", "cloud.google.com", "golang.org/x/crypto/ssh",
}

func closure(t *testing.T) []string {
	t.Helper()
	out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	return strings.Fields(string(out))
}

func TestTheConsoleLinksNoSignerNoAppenderNoGrantNoConnector(t *testing.T) {
	deps := closure(t)
	if len(deps) < 50 {
		t.Fatalf("only %d packages: the closure was not read", len(deps))
	}
	ours := 0
	for _, d := range deps {
		rel, mine := strings.CutPrefix(d, module)
		if mine {
			ours++
		}
		for _, f := range forbidden {
			if (mine && strings.HasPrefix(rel, f)) || (!mine && strings.HasPrefix(d, f)) {
				t.Errorf("cmd/console links %s, which the console must never reach (forbidden %q)", d, f)
			}
		}
		if !mine {
			continue
		}
		ok := false
		for _, a := range allowed {
			if rel == a || strings.HasPrefix(rel, a+"/") {
				ok = true
			}
		}
		if !ok {
			t.Errorf("cmd/console links %s, which is not on the console's list of packages", d)
		}
	}
	if ours < 8 {
		t.Fatalf("only %d packages of the module: the console is not what is being checked", ours)
	}
}

// The standard library packages that make a signature or a key are not forbidden (the identity provider's ID token is verified with them); what must not exist is the private half: the console
// has no setting for a key (settings test), and no package of this module that signs is linked (above). The test below pins that crypto/rsa and crypto/ecdsa are used for verification only by
// refusing a source file of the console that calls a signing function.
func TestNoSourceOfTheConsoleSigns(t *testing.T) {
	out, err := exec.Command("grep", "-rnE", `\.Sign(PKCS1v15|PSS)?\(|ecdsa\.Sign|rsa\.Sign|ed25519\.Sign|hmac\.New|GenerateKey`, "../../console", ".", "--include=*.go", "--exclude=*_test.go", "--exclude-dir=idptest").CombinedOutput()
	if err == nil {
		t.Fatalf("a source of the console signs or makes a key:\n%s", out)
	}
}
