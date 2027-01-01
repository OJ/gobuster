package libgobuster

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

type testPlugin struct{}

func (testPlugin) Name() string                            { return "test" }
func (testPlugin) PreRun(context.Context, *Progress) error { return nil }
func (testPlugin) ProcessWord(context.Context, string, *Progress) (Result, error) {
	return nil, nil //nolint:nilnil // A test plugin intentionally produces no result.
}
func (testPlugin) AdditionalWords(string) []string        { return nil }
func (testPlugin) AdditionalWordsLen() int                { return 0 }
func (testPlugin) AdditionalSuccessWords(string) []string { return nil }
func (testPlugin) GetConfigString() (string, error)       { return "", nil }

func TestRunRejectsEmptyWordlist(t *testing.T) {
	t.Parallel()
	wordlist := t.TempDir() + "/empty.txt"
	if err := os.WriteFile(wordlist, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	g, err := NewGobuster(&Options{Threads: 1, Wordlist: wordlist}, testPlugin{}, NewLogger(false))
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Run(t.Context()); err == nil {
		t.Fatal("expected an empty wordlist error")
	}
}

func TestRunReturnsOversizedWordlistLineError(t *testing.T) {
	t.Parallel()
	wordlist := t.TempDir() + "/large.txt"
	if err := os.WriteFile(wordlist, []byte(strings.Repeat("x", maxWordlistLineSize+1)), 0o600); err != nil {
		t.Fatal(err)
	}

	g, err := NewGobuster(&Options{Threads: 1, Wordlist: wordlist}, testPlugin{}, NewLogger(false))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := g.Run(ctx); err == nil {
		t.Fatal("expected an oversized wordlist line error")
	}
}

func TestNewGobusterRejectsNonPositiveThreads(t *testing.T) {
	t.Parallel()
	for _, threads := range []int{0, -1} {
		if _, err := NewGobuster(&Options{Threads: threads}, testPlugin{}, NewLogger(false)); !errors.Is(err, ErrInvalidThreads) || err.Error() != "threads must be bigger than 0" {
			t.Errorf("Threads=%d: error = %v, want ErrInvalidThreads", threads, err)
		}
	}
	if _, err := NewGobuster(nil, testPlugin{}, NewLogger(false)); !errors.Is(err, ErrInvalidOptions) || err.Error() != "please provide valid options" {
		t.Errorf("nil options: error = %v, want ErrInvalidOptions", err)
	}
}

// Options changed after construction must not hang or panic in Run, and
// the progress channels must be closed so ranging consumers can finish.
func TestRunRejectsInvalidMutatedOptions(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name    string
		mutate  func(*Gobuster)
		wantErr error
	}{
		{"zero threads", func(g *Gobuster) { g.Opts.Threads = 0 }, ErrInvalidThreads},
		{"negative threads", func(g *Gobuster) { g.Opts.Threads = -1 }, ErrInvalidThreads},
		{"nil options", func(g *Gobuster) { g.Opts = nil }, ErrInvalidOptions},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			g, err := NewGobuster(&Options{Threads: 1}, testPlugin{}, NewLogger(false))
			if err != nil {
				t.Fatal(err)
			}
			tt.mutate(g)
			done := make(chan error, 1)
			go func() {
				err := g.Run(t.Context())
				for range g.Progress.ResultChan {
				}
				for range g.Progress.ErrorChan {
				}
				for range g.Progress.MessageChan {
				}
				done <- err
			}()
			select {
			case err := <-done:
				if !errors.Is(err, tt.wantErr) || err.Error() != tt.wantErr.Error() {
					t.Fatalf("Run error = %v, want %v", err, tt.wantErr)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("Run or channel consumers hung")
			}
		})
	}
}
