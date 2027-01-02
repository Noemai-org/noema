package main

// A2278, SR2 on #1901: the process drains the worker on a stop signal. The drain is tested through the function main serves with, and main serves through it alone, so a
// process that leaves the drain out fails here. Every value is SYNTHETIC.

import (
	"context"
	"io"
	"log/slog"
	"os"
	"regexp"
	"testing"
	"time"
)

func TestA2278TheProcessDrainsTheWorkerOnAStopSignal(t *testing.T) {
	rw, w, c := newA2278Worker()
	ctx, cancel := context.WithCancel(context.Background())
	code := make(chan int, 1)
	go func() {
		code <- serveAndDrain(ctx, newSfServer(), make(chan error), rw, time.Minute, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	}()
	cancel()
	select {
	case <-w.stopping: // the signal stopped the worker taking work
	case <-time.After(5 * time.Second):
		t.Fatal("a stop signal did not drain the worker")
	}
	select {
	case got := <-code:
		t.Fatalf("the process returned %d before the work in flight reached a recorded state", got)
	case <-time.After(20 * time.Millisecond):
	}
	close(w.release)
	select {
	case got := <-code:
		if got != 0 {
			t.Fatalf("a signal ends the process with %d, want 0", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the process did not return once the work in flight was recorded")
	}
	if c.closed() != 0 {
		t.Fatal("the drain closed the worker's connection; the process closes it")
	}
}

func TestA2278MainServesOnlyThroughTheDrain(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?m)^\s*code := serveAndDrain\(ctx, srv, `).Match(src) {
		t.Fatal("main does not serve through serveAndDrain, so a stop signal would not drain the worker")
	}
	if regexp.MustCompile(`(?m)[^A-Za-z]serve\(ctx`).Match(src) || regexp.MustCompile(`drainOnStop\(`).Match(src) {
		t.Fatal("main serves or drains outside serveAndDrain")
	}
}
