package app

// A2381, A2207 (noema#2026): a port picked free and closed can be taken by another process of a shared runner before the console binds it ("the address cannot be listened on"). The harness keeps the port bound
// until the console reads its own listen address, a moment before it listens.

import (
	"net"
	"strconv"
	"testing"

	"github.com/Noemai-org/noema/services/core/console/settings"
)

func TestAPickedPortStaysBoundUntilTheConsoleReadsItsAddress(t *testing.T) {
	port := freePort(t)
	addr := "127.0.0.1:" + strconv.Itoa(port)
	if l, err := net.Listen("tcp", addr); err == nil {
		l.Close()
		t.Fatal("the port was free to another process between the pick and the console's start")
	}
	w := &world{port: port, env: map[string]string{settings.EnvListenAddr: addr}}
	if got := w.getenv(settings.EnvListenAddr); got != addr {
		t.Fatalf("listen address %q, want %q", got, addr)
	}
	l, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("the port was not freed when the console read its address: %v", err)
	}
	l.Close()
}
