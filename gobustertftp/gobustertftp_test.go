package gobustertftp

import (
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/OJ/gobuster/v3/libgobuster"
	"github.com/pin/tftp/v3"
)

func newTestPlugin(t *testing.T, server string) *GobusterTFTP {
	t.Helper()
	opts := NewOptions()
	opts.Server = server
	opts.Timeout = 200 * time.Millisecond
	d, err := New(&libgobuster.Options{}, opts)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestProcessWord(t *testing.T) {
	t.Parallel()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	transferErr := make(chan error, 1)
	s := tftp.NewServer(func(filename string, rf io.ReaderFrom) error {
		if filename != "config" {
			return errors.New("file not found")
		}
		rf.(tftp.OutgoingTransfer).SetSize(2000) // nolint:errcheck,forcetypeassert
		_, err := rf.ReadFrom(strings.NewReader(strings.Repeat("x", 2000)))
		transferErr <- err
		return err
	}, nil)
	go func() { _ = s.Serve(conn) }()
	defer s.Shutdown()

	d := newTestPlugin(t, conn.LocalAddr().String())
	res, err := d.ProcessWord(t.Context(), "config", libgobuster.NewProgress())
	if err != nil {
		t.Fatal(err)
	}
	r, ok := res.(Result)
	if !ok || r.Filename != "config" || r.Size != 2000 {
		t.Fatalf("unexpected result %v", res)
	}
	select {
	case err := <-transferErr:
		if err == nil {
			t.Fatal("expected the transfer to be aborted")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("transfer was not aborted")
	}

	res, err = d.ProcessWord(t.Context(), "missing", libgobuster.NewProgress())
	if err != nil || res != nil {
		t.Fatalf("expected no result and no error, got %v, %v", res, err)
	}
}

func TestProcessWordServerNotResponding(t *testing.T) {
	t.Parallel()
	// open socket which never answers
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	d := newTestPlugin(t, conn.LocalAddr().String())
	if _, err := d.ProcessWord(t.Context(), "config", libgobuster.NewProgress()); err == nil {
		t.Fatal("expected an error")
	}
}
