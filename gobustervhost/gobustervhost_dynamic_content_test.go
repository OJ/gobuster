package gobustervhost

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/OJ/gobuster/v3/libgobuster"
)

func newVhostTester(t *testing.T, handler http.HandlerFunc) *GobusterVhost {
	t.Helper()

	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	u, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatalf("could not parse URL %v: %v", ts.URL, err)
	}

	globalopts := &libgobuster.Options{}
	opts := NewOptions()
	opts.URL = u
	opts.Domain = "example.com"

	log := libgobuster.NewLogger(false)
	g, err := New(globalopts, opts, log)
	if err != nil {
		t.Fatalf("could not create GobusterVhost: %v", err)
	}
	return g
}

func drainProgress(t *testing.T, progress *libgobuster.Progress) {
	t.Helper()
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	go func() {
		for {
			select {
			case <-progress.MessageChan:
			case <-progress.ErrorChan:
			case <-done:
				return
			}
		}
	}()
}

// TestDynamicContentDoesNotCauseFalsePositives demonstrates the fix for the
// false-positive bug: PreRun used to freeze normalBody/abnormalBody exactly
// once at scan start and ProcessWord compared every later response against
// those two stale snapshots by exact byte equality, so any target serving
// per-request-varying content (a timestamp, a nonce, a cache-buster) would
// report every single word as a found vhost. The fix compares status code
// and length instead, the same signal gobusterdir's own wildcard detection
// relies on, so a word that isn't a real vhost is correctly reported as not
// found even when the page content changes on every request.
func TestDynamicContentDoesNotCauseFalsePositives(t *testing.T) {
	t.Parallel()

	var counter int64
	g := newVhostTester(t, func(w http.ResponseWriter, _ *http.Request) {
		n := atomic.AddInt64(&counter, 1)
		// single-digit counter keeps the body length identical across
		// requests while still being a genuinely unique body each time
		fmt.Fprintf(w, "<html>token=%d</html>", n%9+1)
	})

	progress := libgobuster.NewProgress()
	drainProgress(t, progress)

	if err := g.PreRun(t.Context(), progress); err != nil {
		t.Fatalf("PreRun failed: %v", err)
	}

	result, err := g.ProcessWord(t.Context(), "definitely-not-a-real-vhost", progress)
	if err != nil {
		t.Fatalf("ProcessWord failed: %v", err)
	}
	if result != nil {
		t.Fatalf("false positive: got a result for a non-vhost word against a server with dynamic content: %+v", result)
	}
}

// TestGenuineVhostIsStillDetected confirms the fix did not break real
// detection: a word whose response differs in length from both the normal
// and the non-existent vhost responses must still be reported as found.
func TestGenuineVhostIsStillDetected(t *testing.T) {
	t.Parallel()

	g := newVhostTester(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "real-vhost.example.com" {
			fmt.Fprint(w, "<html>this is a real, distinct virtual host</html>")
			return
		}
		fmt.Fprint(w, "<html>default</html>")
	})
	g.options.AppendDomain = true

	progress := libgobuster.NewProgress()
	drainProgress(t, progress)

	if err := g.PreRun(t.Context(), progress); err != nil {
		t.Fatalf("PreRun failed: %v", err)
	}

	result, err := g.ProcessWord(t.Context(), "real-vhost", progress)
	if err != nil {
		t.Fatalf("ProcessWord failed: %v", err)
	}
	if result == nil {
		t.Fatal("expected a result for a genuine vhost with a distinctly different response, got none")
	}
}
