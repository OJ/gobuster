package gobustergcs

import (
	"io"
	"net"
	"os"
	"strings"
	"testing"

	"github.com/OJ/gobuster/v3/libgobuster"
)

func TestNewForwardsLocalAddrAndTLSRenegotiation(t *testing.T) {
	origStderr := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	os.Stderr = w
	defer func() { os.Stderr = origStderr }()

	logger := libgobuster.NewLogger(true)
	opts := NewOptions()
	opts.LocalAddr = &net.TCPAddr{IP: net.ParseIP("127.0.0.1")}
	opts.TLSRenegotiation = true

	gcs, err := New(&libgobuster.Options{}, opts, logger)
	_ = w.Close()
	os.Stderr = origStderr
	out, _ := io.ReadAll(r)
	_ = r.Close()

	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if gcs == nil {
		t.Fatal("expected non-nil GobusterGCS")
	}
	if !strings.Contains(string(out), "Setting local address to 127.0.0.1:0") {
		t.Fatalf("expected LocalAddr debug message showing option was forwarded, got stderr=%q", string(out))
	}
}
