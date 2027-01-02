package libgobuster

import (
	"context"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestLineTracker(t *testing.T) {
	t.Parallel()
	l := newLineTracker()
	l.skip(10)
	first, second := l.begin(), l.begin()
	if first != 10 || second != 11 {
		t.Fatalf("unexpected lines %d and %d", first, second)
	}
	l.add(first, 1)
	l.done(second)
	l.done(first)
	if got := l.offset(); got != 10 {
		t.Fatalf("line 10 is still pending, got offset %d", got)
	}
	l.done(first)
	if got := l.offset(); got != 12 {
		t.Fatalf("expected offset 12, got %d", got)
	}
}

// cancelPlugin cancels the run while processing a specific word
type cancelPlugin struct {
	testPlugin
	cancel context.CancelFunc
	count  atomic.Int32
}

func (p *cancelPlugin) ProcessWord(_ context.Context, word string, _ *Progress) (Result, error) {
	p.count.Add(1)
	if word == "stop" {
		p.cancel()
	}
	return nil, nil //nolint:nilnil // A test plugin intentionally produces no result.
}

func TestResumeOffset(t *testing.T) {
	t.Parallel()
	wordlist := t.TempDir() + "/words.txt"
	// 2 skipped lines, a blank line and 2 words before the run is stopped
	words := "skip\nskip\n\na\nb\nstop\n" + strings.Repeat("x\n", 100)
	if err := os.WriteFile(wordlist, []byte(words), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p := &cancelPlugin{cancel: cancel}
	g, err := NewGobuster(&Options{Threads: 1, Wordlist: wordlist, WordlistOffset: 2}, p, NewLogger(false))
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if got := p.count.Load(); got != 3 {
		t.Fatalf("expected 3 processed words, got %d", got)
	}
	if got := g.ResumeOffset(); got != 5 {
		t.Fatalf("expected offset 5, got %d", got)
	}
}
