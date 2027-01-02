package gobusterfuzz

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"github.com/OJ/gobuster/v3/libgobuster"
)

func TestProcessWordPreservesPercentEncodingInPath(t *testing.T) {
	t.Parallel()

	var (
		mu      sync.Mutex
		gotURIs []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotURIs = append(gotURIs, r.RequestURI)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	parsed, err := url.Parse(srv.URL + "/cgi-bin/FUZZ")
	if err != nil {
		t.Fatalf("url.Parse failed: %v", err)
	}

	opts := NewOptions()
	opts.URL = parsed
	opts.Method = http.MethodGet

	globalOpts := &libgobuster.Options{Threads: 1}
	logger := libgobuster.NewLogger(false)
	gf, err := New(globalOpts, opts, logger)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}

	progress := &libgobuster.Progress{
		MessageChan: make(chan libgobuster.Message, 10),
	}

	words := []string{
		"%2e%2e/opt/passwords",
		"normal/path",
		"invalid%ZZescape",
	}
	for _, w := range words {
		if _, err := gf.ProcessWord(context.Background(), w, progress); err != nil {
			t.Fatalf("ProcessWord(%q) failed: %v", w, err)
		}
	}

	want := []string{
		"/cgi-bin/%2e%2e/opt/passwords",
		"/cgi-bin/normal/path",
		"/cgi-bin/invalid%25ZZescape",
	}
	if len(gotURIs) != len(want) {
		t.Fatalf("got %d requests (%v), want %d (%v)", len(gotURIs), gotURIs, len(want), want)
	}
	for i := range want {
		if gotURIs[i] != want[i] {
			t.Errorf("request %d: got RequestURI %q, want %q", i, gotURIs[i], want[i])
		}
	}
}
