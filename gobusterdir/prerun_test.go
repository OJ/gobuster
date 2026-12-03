package gobusterdir

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/OJ/gobuster/v3/libgobuster"
)

func TestPreRunForceWildcard(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("wildcard page"))
	}))
	defer ts.Close()

	u, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatal(err)
	}

	opts := NewOptions()
	opts.URL = u
	opts.Timeout = 2 * time.Second
	opts.StatusCodesBlacklist = "404"
	opts.StatusCodesBlacklistParsed.Add(404)
	opts.Force = true

	globalOpts := &libgobuster.Options{Threads: 1}
	logger := libgobuster.NewLogger(false)
	plugin, err := New(globalOpts, opts, logger)
	if err != nil {
		t.Fatal(err)
	}

	prog := libgobuster.NewProgress()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range prog.MessageChan {
		}
	}()

	err = plugin.PreRun(t.Context(), prog)
	close(prog.MessageChan)
	<-done

	if err != nil {
		t.Fatalf("expected PreRun with Force=true to succeed on wildcard, got: %v", err)
	}
}
