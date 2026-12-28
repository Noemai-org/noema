package app

// UI-08 slice 1 (REQ-UI-003, REQ-SEC-001; A1905): the console as the browser specs of ui/browser-console see it. It is NOT a test of anything: it is the harness that serves the real console
// (real settings, the real console_read login on a migrated database, the real OIDC flow against the SYNTHETIC provider) until it is stopped, and it does nothing unless
// NOEMA_CONSOLE_BROWSER_STACK_BUNDLE names the built bundle. A harness holds only _test.go files. Everything it serves is SYNTHETIC.
//
// Three consoles run on three ports over one database, one provider and ONE REAL OPS PROCESS (the listener over mutual TLS, the control plane and the mode store on the tenant's admin emitter
// login, the signed Record): the first with ordinary lengths, the second with a short idle length so a spec can watch a session end by silence, the third with a short life for a begun action
// so a spec can let a sign-in expire.

import (
	"context"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/oidc/idptest"
)

func TestBrowserStack(t *testing.T) {
	bundle := os.Getenv("NOEMA_CONSOLE_BROWSER_STACK_BUNDLE")
	if bundle == "" {
		t.Skip("the browser stack is started by ui/playwright.console.config.mjs only")
	}
	base, err := strconv.Atoi(os.Getenv("NOEMA_CONSOLE_BROWSER_STACK_PORT"))
	if err != nil || base < 1024 || base > 65000 {
		t.Fatal("NOEMA_CONSOLE_BROWSER_STACK_PORT must be a port")
	}
	w := newWorld(t)
	w.env["NOEMA_CONSOLE_BUNDLE_DIR"] = bundle
	w.idp.AddPerson("stale-person", idptest.Person{Subject: "usr_stale01", Groups: []string{"noema-ops"}, AuthAgo: 20 * time.Minute, IgnoresFresh: true, AMR: []string{"pwd", "hwk"}, Permissions: []string{"mode.change", "brake.clear"}}) // a provider that does not log this person in again
	w.startOps(t)
	second, third := map[string]string{}, map[string]string{}
	for k, v := range w.env {
		second[k], third[k] = v, v
	}
	configure := func(env map[string]string, port, idle int) {
		env["NOEMA_CONSOLE_LISTEN_ADDR"] = "127.0.0.1:" + strconv.Itoa(port)
		env["NOEMA_CONSOLE_OIDC_REDIRECT_URI"] = "https://127.0.0.1:" + strconv.Itoa(port) + "/console/v1/login/callback"
		env["NOEMA_CONSOLE_OIDC_ACTION_REDIRECT_URI"] = "https://127.0.0.1:" + strconv.Itoa(port) + "/console/v1/actions/callback"
		env["NOEMA_CONSOLE_SESSION_IDLE_SECONDS"] = strconv.Itoa(idle)
		env["NOEMA_CONSOLE_REFRESH_SECONDS"] = "1" // SYNTHETIC: the bench polls fast so a spec does not wait
	}
	configure(w.env, base, 600)
	configure(second, base+1, 3)
	configure(third, base+2, 600)
	third["NOEMA_CONSOLE_ACTION_PENDING_SECONDS"] = "1" // SYNTHETIC: a begun action lives one second, so a spec can let one expire
	w.port = base
	w.start(t)
	w2 := *w
	w2.env, w2.port = second, base+1
	w2.start(t)
	w3 := *w
	w3.env, w3.port = third, base+2
	w3.start(t)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
}
