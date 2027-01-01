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
