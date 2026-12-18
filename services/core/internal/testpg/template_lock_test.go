package testpg_test

// TST-FLK-02 (provisional ID; A1445, A1468): a template build that ends the test goroutine (t.Fatalf, or a migrate function that calls it) must not leave the template lock held,
// or every later test of the binary waits for ever. The failing build here stops its goroutine the way t.Fatalf does (runtime.Goexit). The databases are SYNTHETIC.

import (
	"context"
	"runtime"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

func TestAFailingTemplateBuildDoesNotBlockTheNextCaller(t *testing.T) {
	built := make(chan struct{})
	go func() {
		defer close(built)
		testpg.NewMigratedDatabase(t, "lock-test", func(context.Context, *pgxpool.Pool) error {
			runtime.Goexit()
			return nil
		})
	}()
	<-built
	next := make(chan struct{})
	go func() {
		defer close(next)
		testpg.NewMigratedDatabase(t, "lock-test", func(context.Context, *pgxpool.Pool) error { return nil })
	}()
	select {
	case <-next:
	case <-time.After(20 * time.Second):
		t.Fatalf("the next caller is blocked: a failed template build left the template lock held")
	}
}
