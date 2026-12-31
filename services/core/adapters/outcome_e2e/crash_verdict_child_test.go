//go:build !windows

package outcomee2e_test

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/effectread"
	"github.com/Noemai-org/noema/services/core/execution/signing/signingtest"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/outcome/predicate"
	"github.com/Noemai-org/noema/services/core/outcome/receiptsig"
	"github.com/Noemai-org/noema/services/core/outcome/store"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	envVerifyChild   = "NOEMA_CRASH_VERIFY_CHILD"
	envVerifyReceipt = "NOEMA_CRASH_VERIFY_RECEIPT"
	envVerifyPoint   = "NOEMA_CRASH_VERIFY_POINT"
)

// TestCrashVerifyChild is the helper process of the S9.3 point: Outcome's verifier over the real store and the real synthetic ledger, killed with SIGKILL when it reaches the point.
// Run by hand or in an ordinary run it does nothing; the parent fails if the child did not die by SIGKILL, so a child that skipped or came back cannot pass.
func TestCrashVerifyChild(t *testing.T) {
	if os.Getenv(envVerifyChild) == "" {
		t.Skip("helper process of the S9.3 crash point (TestCrashAfterVerdictStored runs it)")
	}
	dsn, receiptID := os.Getenv(envDSN), os.Getenv(envVerifyReceipt)
	var point verifier.Point
	found := false
	for _, p := range verifier.Points() {
		if p.String() == os.Getenv(envVerifyPoint) {
			point, found = p, true
		}
	}
	if !found {
		t.Fatalf("no verifier boundary named %q", os.Getenv(envVerifyPoint))
	}
	clk := childClock(t) // the parent's SYNTHETIC clock where the parent stopped it: the receipt's times are read against it
	gen := ids.New(clk, nil)
	ring, err := signingtest.RingAt(t.TempDir(), os.Getenv(envLabel), 1) // the receipt key the parent registered (the parent derives it from its own test name)
	if err != nil {
		t.Fatal(err)
	}
	// Outcome's Record events are signed as core-outcome with the key the parent's recordsig.All registered under the same label.
	signers := recordsig.Local("outcome-e2e", map[string]chain.Signer{"core-execution": ring}, "core-outcome")
	conn := newConnector(t, os.Getenv(envTarget), os.Getenv(envRead), os.Getenv(envWrite))
	pack, err := predicate.LoadPack(packFile(t))
	if err != nil {
		t.Fatal(err)
	}
	def := pack.Definitions[reversedOnce]
	st := &store.Store{Pool: tenantPool(t, dsn, "outcome_rw"), Clock: clk, IDs: gen, Rec: &chain.Appender{Clock: clk, IDs: gen, Signers: signers}, RollbackTimeout: 5 * time.Second}
	pubs := publicKeys{receiptKeyID: {Key: ring.PublicKeys()[receiptKeyID], Status: receiptsig.Active}}
	outKeys := crypto.NewKeyRing(map[string][]byte{outcomeKeyID: []byte("synthetic-outcome-key-not-a-secret")})
	v, err := verifier.New(verifier.Config{Clock: clk, Waiter: waiter{clk}, IDs: gen, Targets: map[string]verifier.TargetReader{"correction": effectread.Reader{Entity: "correction", Src: conn}}, Store: st, Signer: outcomeSigner{outKeys},
		Authenticity: receiptsig.Checker{Keys: pubs}, Scope: pack.Scope, Budget: verifier.ReadBudget{Backoffs: []time.Duration{time.Second, 3 * time.Second, 9 * time.Second}, MaxPages: 3},
		Boundary: func(p verifier.Point) error {
			if p == point {
				_ = syscall.Kill(syscall.Getpid(), syscall.SIGKILL) // the verdict transaction has committed; no cleanup runs and the note is never written
				select {}
			}
			return nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	clk.jump(time.Duration(def.SettleWindowSecs+1) * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	_, _ = v.Verify(ctx, verifier.Request{TenantID: tenant, TransactionRef: txRef, QueryableByKey: true, ReceiptID: receiptID, VerificationID: "obx_" + strings.TrimPrefix(receiptID, "rcp_"),
		Bindings:   map[string]string{"subject_resource": txRef},
		Definition: verifier.Definition{OutcomeID: def.OutcomeID, SuccessPredicate: def.SuccessPredicate, SettleWindowSeconds: def.SettleWindowSecs}})
	os.Exit(childMiss) // the point was not reached
}

// killVerifyAt runs the verifying child against the parent's database and synthetic ledger and requires that it died by SIGKILL.
func killVerifyAt(t *testing.T, st *stack, receiptID string, p verifier.Point) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCrashVerifyChild$", "-test.count=1")
	cmd.Env = append(os.Environ(), envVerifyChild+"=1", envDSN+"="+st.admin.Config().ConnString(), envTarget+"="+st.tg.URL, envRead+"="+st.tg.ReadFile, envWrite+"="+st.tg.WriteFile, envNow+"="+st.clk.Now().Format(time.RFC3339),
		envVerifyReceipt+"="+receiptID, envVerifyPoint+"="+p.String(), envLabel+"="+t.Name())
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("%s: the child exited normally; it must die at the point:\n%s", p, out)
	}
	ee, ok := err.(*exec.ExitError)
	if !ok {
		t.Fatalf("%s: %v", p, err)
	}
	if ws, ok := ee.Sys().(syscall.WaitStatus); !ok || !ws.Signaled() || ws.Signal() != syscall.SIGKILL {
		t.Fatalf("%s: the child did not die by SIGKILL (%v):\n%s", p, err, out)
	}
}
