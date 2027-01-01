package main

// SEC-21 qualsig (A2225; A2010; REQ-SEC-005, REQ-OPS-006; INV-29; SYNTHETIC keys, AGENT-25): two publishers of the same key ID with different keys. Exactly one may publish, the other must fail, and the
// final file is the winner's key whole (Codex on noema#1863). The interleaving is forced by the publisher's own step hook, never by timing: A is held after its temporary file is synced, B then
// removes it as a stale file and writes its own, and A is let go to link before B does.

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestTwoPublishersOfOneKeyIDWithDifferentKeysExactlyOneWins(t *testing.T) { // A2225
	const id = "qualification.ed25519.1"
	pubA, pubB := make([]byte, 32), make([]byte, 32)
	pubA[0], pubB[0] = 0xa1, 0xb2
	dir := t.TempDir()

	var mu sync.Mutex
	counts := map[string]int{}
	aSynced, aGo := make(chan struct{}), make(chan struct{})
	bWritten, bGo := make(chan struct{}), make(chan struct{})
	publishStep = func(s string) {
		mu.Lock()
		counts[s]++
		n := counts[s]
		mu.Unlock()
		switch {
		case s == "temp-synced" && n == 1:
			close(aSynced)
			<-aGo
		case s == "temp-written" && n == 2:
			close(bWritten)
			<-bGo
		}
	}
	defer func() { publishStep = func(string) {} }()

	var wg sync.WaitGroup
	var errA, errB error
	wg.Add(1)
	aDone := make(chan struct{})
	go func() { defer wg.Done(); defer close(aDone); errA = publishPublicKey(dir, id, pubA) }()
	<-aSynced
	wg.Add(1)
	go func() { defer wg.Done(); errB = publishPublicKey(dir, id, pubB) }()
	<-bWritten
	close(aGo)
	<-aDone // A has finished, whatever it reported, before B goes on
	close(bGo)
	wg.Wait()

	final, err := os.ReadFile(filepath.Join(dir, id+".pub"))
	if err != nil {
		t.Fatalf("no public key stands after both: %v", err)
	}
	wantFor := map[string]string{"A": hexLine(pubA), "B": hexLine(pubB)}
	won := 0
	for name, e := range map[string]error{"A": errA, "B": errB} {
		if e == nil {
			won++
			if string(final) != wantFor[name] {
				t.Errorf("publisher %s reported success but the file holds the other key (%q)", name, final)
			}
		}
	}
	if won != 1 {
		t.Errorf("%d publishers reported success, want exactly 1 (A: %v, B: %v)", won, errA, errB)
	}
	if errors.Is(errA, os.ErrNotExist) || errors.Is(errB, os.ErrNotExist) {
		t.Errorf("a loser failed on a missing file rather than on the other key: A %v, B %v", errA, errB)
	}
}

func hexLine(pub []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 0, len(pub)*2+1)
	for _, b := range pub {
		out = append(out, digits[b>>4], digits[b&0xf])
	}
	return string(append(out, '\n'))
}

func TestASymbolicLinkAtTheTemporaryNameIsReplacedNeverFollowed(t *testing.T) { // A2225, INV-29
	const id = "qualification.ed25519.1"
	pub := make([]byte, 32)
	pub[0] = 9
	dir, elsewhere := t.TempDir(), t.TempDir()
	target := filepath.Join(elsewhere, "victim")
	if err := os.WriteFile(target, []byte("untouched"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "."+id+".publishing")); err != nil {
		t.Fatal(err)
	}
	if err := publishPublicKey(dir, id, pub); err != nil {
		t.Fatalf("a link at the temporary name stopped the publication: %v", err)
	}
	if got, _ := os.ReadFile(target); string(got) != "untouched" {
		t.Errorf("the publisher wrote through the link: %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, id+".pub")); string(got) != hexLine(pub) {
		t.Errorf("the public key file holds %q", got)
	}
}
