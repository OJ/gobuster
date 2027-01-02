package gobusters3

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/OJ/gobuster/v3/libgobuster"
)

func TestIsValidBucketName(t *testing.T) {
	t.Parallel()
	s, err := New(&libgobuster.Options{}, NewOptions(), libgobuster.NewLogger(false))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{
		"my-bucket":  true,
		"my.bucket1": true,
		"ab":         false,
		"MyBucket":   false,
		"-bucket":    false,
		"bucket-":    false,
		".bucket":    false,
	} {
		if got := s.isValidBucketName(name); got != want {
			t.Errorf("%s: expected %t, got %t", name, want, got)
		}
	}
}

// requests must leave through the configured address
func TestLocalAddrIsUsed(t *testing.T) {
	t.Parallel()
	local := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 2)}
	remote := make(chan string, 1)
	h := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		remote <- r.RemoteAddr
	}))
	defer h.Close()
	// not every OS has the whole loopback range configured
	l, err := net.ListenTCP("tcp", local)
	if err != nil {
		t.Skipf("could not use %s: %v", local, err)
	}
	l.Close()

	opts := NewOptions()
	opts.LocalAddr = local
	s, err := New(&libgobuster.Options{}, opts, libgobuster.NewLogger(false))
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(h.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := s.http.Request(t.Context(), *u, libgobuster.RequestOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := <-remote; !strings.HasPrefix(got, "127.0.0.2:") {
		t.Fatalf("request was sent from %s", got)
	}
}
