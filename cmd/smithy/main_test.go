package main

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"
)

func TestPromptRunsLinesUntilQuit(t *testing.T) {
	var ran []string
	in := strings.NewReader("buy 0.1, sell 40%\n\n  wait 1d  \nquit\nsell all\n")
	if err := prompt(context.Background(), in, io.Discard, func(l string) { ran = append(ran, l) }); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(ran, "|"); got != "buy 0.1, sell 40%|wait 1d" {
		t.Errorf("ran %q", got)
	}
}

// Ctrl+C cancels the context; the prompt must return while stdin is still open and silent.
func TestPromptEndsOnCancel(t *testing.T) {
	in, w := io.Pipe() // never written to: like a terminal nobody types in
	defer w.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- prompt(ctx, in, io.Discard, func(string) { t.Error("nothing was typed") }) }()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the prompt kept waiting for input after Ctrl+C")
	}
}
