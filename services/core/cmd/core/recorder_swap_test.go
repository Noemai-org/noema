package main

// OUT-04 (A2315; INV-12): the store of a tenant can be swapped while another goroutine asks for it. The continuation's sweep reads the recorder's stores (For) while a test world changes one of them in the middle of
// a run; an unguarded map write is a data race (seen on noema#1854 with -race: notices_tenants_test.go breaks against recorder.go For). The swap goes through the recorder, under its lock. Run with -race.

import (
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
)

func TestTheRecordersStoreCanBeSwappedWhileAnotherGoroutineAsksForIt(t *testing.T) {
	a, b := &investigations.Store{}, &investigations.Store{}
	r := &orchestratorRecorder{stores: map[string]*investigations.Store{"ten_aa": a}}
	var wg sync.WaitGroup
	stop := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				if s, err := r.For("ten_aa"); err != nil || (s != a && s != b) {
					t.Errorf("For: %v, %v", s, err)
					return
				}
			}
		}
	}()
	for i := 0; i < 200; i++ {
		prev := r.swapStore("ten_aa", b)
		if prev != a && prev != b {
			t.Fatalf("swap returned %v", prev)
		}
		r.swapStore("ten_aa", a)
	}
	close(stop)
	wg.Wait()
}
