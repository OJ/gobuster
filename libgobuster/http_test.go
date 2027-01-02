package libgobuster

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func httpServerB(b *testing.B, content string) *httptest.Server {
	b.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := fmt.Fprint(w, content); err != nil {
			b.Fatalf("%v", err)
		}
	}))
	return ts
}

func httpServerT(t *testing.T, content string) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := fmt.Fprint(w, content); err != nil {
			t.Fatalf("%v", err)
		}
	}))
	return ts
}

func randomString(length int) (string, error) {
	letter := []byte("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789")
	letterLen := len(letter)

	b := make([]byte, length)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(letterLen)))
		if err != nil {
			return "", err
		}
		b[i] = letter[n.Int64()]
	}
	return string(b), nil
}

func TestRequest(t *testing.T) {
	t.Parallel()
	ret, err := randomString(100)
	if err != nil {
		t.Fatal(err)
	}
	h := httpServerT(t, ret)
	defer h.Close()
	var o HTTPOptions
	log := NewLogger(false)
	c, err := NewHTTPClient(&o, log)
	if err != nil {
		t.Fatalf("Got Error: %v", err)
	}
	u, err := url.Parse(h.URL)
	if err != nil {
		t.Fatalf("could not parse URL %v: %v", h.URL, err)
	}
	status, length, _, body, err := c.Request(t.Context(), *u, RequestOptions{ReturnBody: true})
	if err != nil {
		t.Fatalf("Got Error: %v", err)
	}
	if status != 200 {
		t.Fatalf("Invalid status returned: %d", status)
	}
	if length != int64(len(ret)) {
		t.Fatalf("Invalid length returned: %d", length)
	}
	if body == nil || !bytes.Equal(body, []byte(ret)) {
		t.Fatalf("Invalid body returned: %d", body)
	}
}

func TestRequestRejectsOversizedBody(t *testing.T) {
	t.Parallel()
	h := httpServerT(t, strings.Repeat("x", 11*1024*1024))
	defer h.Close()

	c, err := NewHTTPClient(&HTTPOptions{}, NewLogger(false))
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(h.URL)
	if err != nil {
		t.Fatal(err)
	}

	_, _, _, _, err = c.Request(t.Context(), *u, RequestOptions{ReturnBody: true})
	if err == nil || !strings.Contains(err.Error(), "response body exceeds maximum size") {
		t.Fatalf("expected response size error, got %v", err)
	}
}

func TestRequestHostHeader(t *testing.T) {
	t.Parallel()
	tt := []struct {
		testName              string
		headerName            string
		noCanonicalizeHeaders bool
	}{
		{"Canonical", "Host", false},
		{"Lowercase", "host", false},
		{"Uppercase", "HOST", false},
		{"Canonical no canonicalize", "Host", true},
		{"Lowercase no canonicalize", "host", true},
	}

	for _, x := range tt {
		t.Run(x.testName, func(t *testing.T) {
			t.Parallel()
			var host string
			h := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				host = r.Host
			}))
			defer h.Close()

			o := HTTPOptions{
				Headers:               []HTTPHeader{{Name: x.headerName, Value: "example.com"}},
				NoCanonicalizeHeaders: x.noCanonicalizeHeaders,
			}
			c, err := NewHTTPClient(&o, NewLogger(false))
			if err != nil {
				t.Fatal(err)
			}
			u, err := url.Parse(h.URL)
			if err != nil {
				t.Fatal(err)
			}

			status, _, _, _, err := c.Request(t.Context(), *u, RequestOptions{})
			if err != nil {
				t.Fatalf("Got Error: %v", err)
			}
			if status != http.StatusOK {
				t.Fatalf("Invalid status returned: %d", status)
			}
			if host != "example.com" {
				t.Fatalf("Invalid host header received: %q", host)
			}
		})
	}
}

func BenchmarkRequestWithoutBody(b *testing.B) {
	r, err := randomString(10000)
	if err != nil {
		b.Fatal(err)
	}
	h := httpServerB(b, r)
	defer h.Close()
	var o HTTPOptions
	log := NewLogger(false)
	c, err := NewHTTPClient(&o, log)
	if err != nil {
		b.Fatalf("Got Error: %v", err)
	}
	u, err := url.Parse(h.URL)
	if err != nil {
		b.Fatalf("could not parse URL %v: %v", h.URL, err)
	}
	for b.Loop() {
		_, _, _, _, err := c.Request(b.Context(), *u, RequestOptions{ReturnBody: false})
		if err != nil {
			b.Fatalf("Got Error: %v", err)
		}
	}
}

func BenchmarkRequestWitBody(b *testing.B) {
	r, err := randomString(10000)
	if err != nil {
		b.Fatal(err)
	}
	h := httpServerB(b, r)
	defer h.Close()
	var o HTTPOptions
	log := NewLogger(false)
	c, err := NewHTTPClient(&o, log)
	if err != nil {
		b.Fatalf("Got Error: %v", err)
	}
	u, err := url.Parse(h.URL)
	if err != nil {
		b.Fatalf("could not parse URL %v: %v", h.URL, err)
	}
	for b.Loop() {
		_, _, _, _, err := c.Request(b.Context(), *u, RequestOptions{ReturnBody: true})
		if err != nil {
			b.Fatalf("Got Error: %v", err)
		}
	}
}

func BenchmarkNewHTTPClient(b *testing.B) {
	r, err := randomString(500)
	if err != nil {
		b.Fatal(err)
	}
	h := httpServerB(b, r)
	defer h.Close()
	var o HTTPOptions
	log := NewLogger(false)
	for b.Loop() {
		_, err := NewHTTPClient(&o, log)
		if err != nil {
			b.Fatalf("Got Error: %v", err)
		}
	}
}

func TestRequestPartialBody(t *testing.T) {
	t.Parallel()
	const size = 11 * 1024 * 1024
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(size))
		_, _ = w.Write(make([]byte, size))
	}))
	defer h.Close()
	u, err := url.Parse(h.URL)
	if err != nil {
		t.Fatal(err)
	}

	for _, x := range []struct {
		method     string
		opts       RequestOptions
		wantLength int64
		wantBody   int
	}{
		{http.MethodGet, RequestOptions{}, size, 0},
		{http.MethodHead, RequestOptions{}, 0, 0},
		{http.MethodGet, RequestOptions{ReturnBody: true, AllowPartialBody: true}, size, int(defaultMaxResponseBodySize)},
	} {
		c, err := NewHTTPClient(&HTTPOptions{Method: x.method}, NewLogger(false))
		if err != nil {
			t.Fatal(err)
		}
		status, length, _, body, err := c.Request(t.Context(), *u, x.opts)
		if err != nil {
			t.Fatal(err)
		}
		if status != http.StatusOK || length != x.wantLength || len(body) != x.wantBody {
			t.Errorf("%s %+v: got status %d, length %d, body length %d", x.method, x.opts, status, length, len(body))
		}
	}
}
