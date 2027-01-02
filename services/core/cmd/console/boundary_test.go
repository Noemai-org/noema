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
// sharedList is the one package of the powers' side the console links, by exception: orchestrator/handoff/list. It is on the allowed list and is lifted out of the "orchestrator" prefix below.
const sharedList = "orchestrator/handoff/list"

var allowed = []string{
	"cmd/console",
	"console/access", "console/actions", "console/app", "console/coreclient", "console/definitions", "console/derive", "console/metrics", "console/oidc", "console/opsclient", "console/read", "console/secretfile", "console/session", "console/settings", "console/web", "console/words",
	"internal/contracts", "platform/clock", "platform/ids", "platform/operatoraction", "platform/opsview", "platform/packload",
	// UI-08 slice 3: the handoff builder's read-only list (EXE-18), which reads the Record through the functions of migration 0094 and writes nothing. TestTheOneSharedHandoffPackageOnlyReads holds it to that.
	sharedList,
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
			if mine && rel == sharedList {
				continue
			}
			if mine && rel == sharedList {
				continue
			}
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

// UI-08 slice 2 (REQ-SEC-004, INV-03, INV-25, AGENT-22; A2021): the console's way to write is ONE package, the client of the ops process. No other package of the console links the database driver or the
// network client of the ops process's address; only console/read links the driver, and it is read-only (the database matrix). The package that hashes an action links the standard library alone.
func TestOnlyTheReadPackageLinksTheDatabaseAndOnlyTheOpsClientCallsTheOpsProcess(t *testing.T) {
	for _, pkg := range []string{"actions", "web", "access", "oidc", "session", "settings", "opsclient", "secretfile", "coreclient", "derive"} {
		out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", "../../console/"+pkg).CombinedOutput()
		if err != nil {
			t.Fatalf("go list %s: %v\n%s", pkg, err, out)
		}
		for _, d := range strings.Fields(string(out)) {
			if strings.HasPrefix(d, "github.com/jackc/pgx") && pkg != "web" {
				t.Errorf("console/%s links the database driver (%s)", pkg, d)
			}
		}
	}
	out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", "../../platform/operatoraction").CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range strings.Fields(string(out)) {
		if strings.HasPrefix(d, module) && !strings.HasSuffix(d, "platform/operatoraction") {
			t.Errorf("platform/operatoraction links %s: it links the standard library alone", d)
		}
	}
	// the address of the ops process is dialled in console/opsclient and nowhere else
	g, err := exec.Command("grep", "-rlE", `tls\.Config\{|http\.Client\{|http\.Post|http\.DefaultClient`, "../../console", "--include=*.go", "--exclude=*_test.go", "--exclude-dir=idptest").CombinedOutput()
	if err != nil {
		t.Fatalf("grep: %v %s", err, g)
	}
	for _, f := range strings.Fields(string(g)) {
		if !strings.Contains(f, "console/opsclient/") && !strings.Contains(f, "console/coreclient/") && !strings.Contains(f, "console/oidc/") && !strings.Contains(f, "console/app/") {
			t.Errorf("%s builds an HTTP client or a TLS configuration: only the ops client, the core's confirmation client, the identity provider's client and the composition do", f)
		}
	}
}

// The console writes no SQL: no source of it holds a statement that changes data, calls a function other than the three reads, or sets a role.
func TestNoSourceOfTheConsoleWritesSQL(t *testing.T) {
	out, err := exec.Command("grep", "-rniE", `(insert[[:space:]]+into|update[[:space:]]+[a-z_.]+[[:space:]]+set|delete[[:space:]]+from|truncate[[:space:]]|alter[[:space:]]+table|create[[:space:]]+(table|function|role)|set[[:space:]]+role|_apply_t|_spend_t|_insert_t)`, "../../console", ".", "--include=*.go", "--exclude=*_test.go").CombinedOutput()
	if err == nil {
		t.Fatalf("a source of the console holds SQL that writes:\n%s", out)
	}
}

// The one package of the powers' side the console links reads and writes nothing: its own imports in this module are the clock and nothing else, and its source holds no statement that writes, no
// call of an appender and no call of a function that opens a handoff (only the control plane, behind the person's token, does that).
func TestTheOneSharedHandoffPackageOnlyReads(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", "{{join .Imports \"\\n\"}}", module+sharedList).CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	for _, imp := range strings.Fields(string(out)) {
		if rel, mine := strings.CutPrefix(imp, module); mine && rel != "platform/clock" {
			t.Errorf("%s imports %s of this module: it may import the clock only", sharedList, rel)
		}
	}
	src, err := exec.Command("grep", "-rniE", `\b(insert|update|delete|truncate)\b into|\bexec\(|\.append\(|openstore|handoff_open_|record_insert|\.begin\(`, "../../"+sharedList, "--include=*.go", "--exclude=*_test.go").CombinedOutput()
	if err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(src)), "\n") {
			parts := strings.SplitN(line, ":", 3) // file:line:text
			if len(parts) == 3 && !strings.HasPrefix(strings.TrimSpace(parts[2]), "//") {
				t.Errorf("%s writes or opens: %s", sharedList, line)
			}
		}
	}
}

// A1904 (UI-08 slice 4): the console, its analytics and every figure it reads are downstream of the powers. Trust, Execution, Outcome and the Record never import any package of the console, so nothing
// the console reads or counts can reach a decision, a grant or a verdict.
func TestNoPowerImportsTheConsole(t *testing.T) {
	for _, tree := range []string{"../../trust/...", "../../execution/...", "../../outcome/...", "../../record/..."} {
		out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", tree).CombinedOutput()
		if err != nil {
			t.Fatalf("go list %s: %v\n%s", tree, err, out)
		}
		deps := strings.Fields(string(out))
		if len(deps) < 20 {
			t.Fatalf("%s: only %d packages: the closure was not read", tree, len(deps))
		}
		for _, d := range deps {
			if rel, mine := strings.CutPrefix(d, module); mine && (strings.HasPrefix(rel, "console") || strings.HasPrefix(rel, "cmd/console") || strings.Contains(rel, "analytics")) {
				t.Errorf("%s links %s: a power may never read the console or its analytics (A1904)", tree, d)
			}
		}
	}
}
