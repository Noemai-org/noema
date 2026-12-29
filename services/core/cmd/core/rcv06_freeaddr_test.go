package main

// RCV-06: the address allocator of the test targets. A target is a separate process that binds the address after the test chose it, so the test cannot hold the listener; two tests running
// in parallel must therefore never be handed the same address, and a start that still loses the race (another process on the host took it) is told apart from any other failure.

import (
	"sync"
	"testing"
)

func TestRCV06ParallelTestsAreNeverHandedTheSameAddress(t *testing.T) {
	const n = 3000
	got := make([]string, n)
	var wg sync.WaitGroup
	for i := range got {
		wg.Add(1)
		go func(i int) { defer wg.Done(); got[i] = rcvFreeAddr(t) }(i)
	}
	wg.Wait()
	seen := map[string]int{}
	for i, a := range got {
		if j, dup := seen[a]; dup {
			t.Fatalf("the address %s was handed out twice (calls %d and %d): two parallel targets would fight for one port", a, j, i)
		}
		seen[a] = i
	}
}

func TestRCV06ABindFailureIsRecognisedInTheTargetLog(t *testing.T) {
	for _, c := range []struct {
		log  string
		want bool
	}{
		{`ERROR runtime listener error="listen tcp 127.0.0.1:40889: bind: address already in use"`, true},
		{`ERROR bench listener error="listen tcp 127.0.0.1:40890: bind: address already in use"`, true},
		{`ERROR the database refused the connection`, false},
		{``, false},
	} {
		if got := rcvAddrInUse(c.log); got != c.want {
			t.Errorf("rcvAddrInUse(%q) = %v, want %v", c.log, got, c.want)
		}
	}
}
