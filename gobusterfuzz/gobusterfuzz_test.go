package gobusterfuzz

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/OJ/gobuster/v3/libgobuster"
)

func TestFuzzQueryAndBodyRetry(t *testing.T) {
	t.Parallel()
	var attempts atomic.Int32
	var receivedBody string
	var receivedQuery string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		body, _ := io.ReadAll(r.Body)
		if n == 1 {
			// Force timeout on first attempt to verify retry re-sends body
			time.Sleep(250 * time.Millisecond)
			return
		}
		receivedBody = string(body)
		receivedQuery = r.URL.RawQuery
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer ts.Close()

	u, err := url.Parse(ts.URL + "/api?q=FUZZ&FUZZ=1")
	if err != nil {
		t.Fatal(err)
	}

	opts := NewOptions()
	opts.URL = u
	opts.Method = http.MethodPost
	opts.RequestBody = `{"token":"FUZZ"}`
	opts.Timeout = 100 * time.Millisecond
	opts.RetryOnTimeout = true
	opts.RetryAttempts = 2

	globalOpts := &libgobuster.Options{Threads: 1}
	logger := libgobuster.NewLogger(false)
	plugin, err := New(globalOpts, opts, logger)
	if err != nil {
		t.Fatal(err)
	}

	prog := libgobuster.NewProgress()
	res, err := plugin.ProcessWord(t.Context(), "testval", prog)
	if err != nil {
		t.Fatalf("ProcessWord failed: %v", err)
	}
	if res == nil {
		t.Fatal("expected non-nil result")
	}
	if receivedBody != `{"token":"testval"}` {
		t.Fatalf("retry did not resend body cleanly: got %q", receivedBody)
	}
	if receivedQuery != "q=testval&testval=1" {
		t.Fatalf("unexpected fuzzed query: got %q", receivedQuery)
	}
}
