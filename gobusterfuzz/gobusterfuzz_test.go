package gobusterfuzz

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/OJ/gobuster/v3/libgobuster"
)

func TestRetrySendsBodyAgain(t *testing.T) {
	t.Parallel()
	bodies := make(chan string, 10)
	h := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies <- string(b)
		if len(bodies) == 1 {
			// let the first request time out
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
		}
	}))
	defer h.Close()
	u, err := url.Parse(h.URL)
	if err != nil {
		t.Fatal(err)
	}

	opts := NewOptions()
	opts.URL = u
	opts.Method = http.MethodPost
	opts.Timeout = 500 * time.Millisecond
	opts.RetryOnTimeout = true
	opts.RetryAttempts = 1
	opts.RequestBody = "user=FUZZ"
	d, err := New(&libgobuster.Options{}, opts, libgobuster.NewLogger(false))
	if err != nil {
		t.Fatal(err)
	}
	res, err := d.ProcessWord(t.Context(), "admin", libgobuster.NewProgress())
	if err != nil {
		t.Fatal(err)
	}
	if res == nil {
		t.Fatal("expected a result")
	}
	if len(bodies) != 2 {
		t.Fatalf("expected 2 requests, got %d", len(bodies))
	}
	for range 2 {
		if b := <-bodies; b != "user=admin" {
			t.Fatalf("invalid body received: %q", b)
		}
	}
}

func TestPathEncoding(t *testing.T) {
	t.Parallel()
	tt := []struct {
		name string
		path string
		word string
		want string
	}{
		{"plain word", "/cgi-bin/FUZZ", "admin", "/cgi-bin/admin"},
		{"percent-encoded word", "/cgi-bin/FUZZ", "%2e%2e/%2e%2e/etc/passwd", "/cgi-bin/%2e%2e/%2e%2e/etc/passwd"},
		{"encoded slash", "/FUZZ/x", "a%2fb", "/a%2fb/x"},
		{"double encoded word", "/FUZZ", "%252e", "/%252e"},
		{"encoded base path", "/a%20b/FUZZ", "%2e", "/a%20b/%2e"},
		{"word with space", "/FUZZ", "a b", "/a%20b"},
		{"word with question mark", "/FUZZ", "a?b", "/a%3Fb"},
		{"invalid encoding", "/a%20b/FUZZ", "100%", "/a%20b/100%25"},
		{"encoded word with space", "/FUZZ", "%2e%2e/a b", "/%252e%252e/a%20b"},
	}
	for _, x := range tt {
		t.Run(x.name, func(t *testing.T) {
			t.Parallel()
			got := make(chan string, 1)
			h := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				got <- r.RequestURI
			}))
			defer h.Close()
			u, err := url.Parse(h.URL + x.path)
			if err != nil {
				t.Fatal(err)
			}

			opts := NewOptions()
			opts.URL = u
			opts.Timeout = 5 * time.Second
			d, err := New(&libgobuster.Options{}, opts, libgobuster.NewLogger(false))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := d.ProcessWord(t.Context(), x.word, libgobuster.NewProgress()); err != nil {
				t.Fatal(err)
			}
			if g := <-got; g != x.want {
				t.Fatalf("expected path %q, got %q", x.want, g)
			}
		})
	}
}
