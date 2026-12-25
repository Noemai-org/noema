package app

// UI-08 slice 1 (REQ-UI-003, REQ-SEC-001; A1905): the console as the browser specs of ui/browser-console see it. It is NOT a test of anything: it is the harness that serves the real console
// (real settings, the real console_read login on a migrated database, the real OIDC flow against the SYNTHETIC provider) until it is stopped, and it does nothing unless
// NOEMA_CONSOLE_BROWSER_STACK_BUNDLE names the built bundle. A harness holds only _test.go files. Everything it serves is SYNTHETIC.
//
// Two consoles run on two ports over one database and one provider: the first with an ordinary idle length, the second with a short one, so a spec can watch a session end by silence.

import (
	"context"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"testing"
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
	second := map[string]string{}
	for k, v := range w.env {
		second[k] = v
	}
	configure := func(env map[string]string, port, idle int) {
		env["NOEMA_CONSOLE_LISTEN_ADDR"] = "127.0.0.1:" + strconv.Itoa(port)
		env["NOEMA_CONSOLE_OIDC_REDIRECT_URI"] = "https://127.0.0.1:" + strconv.Itoa(port) + "/console/v1/login/callback"
		env["NOEMA_CONSOLE_SESSION_IDLE_SECONDS"] = strconv.Itoa(idle)
		env["NOEMA_CONSOLE_REFRESH_SECONDS"] = "1" // SYNTHETIC: the bench polls fast so a spec does not wait
	}
	configure(w.env, base, 600)
	configure(second, base+1, 3)
	w.port = base
	w.start(t)
	w2 := *w
	w2.env, w2.port = second, base+1
	w2.start(t)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
}
