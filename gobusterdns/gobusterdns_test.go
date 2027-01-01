package gobusterdns

import (
	"net"
	"sync"
	"testing"
)

// The dialer is used by all workers at the same time. This test relies on the race detector.
func TestCustomDialerConcurrent(t *testing.T) {
	t.Parallel()
	for server, want := range map[string]string{
		"127.0.0.1":      "127.0.0.1:53",
		"127.0.0.1:5353": "127.0.0.1:5353",
	} {
		dial := newCustomDialer(server, "udp")
		var wg sync.WaitGroup
		for range 10 {
			wg.Go(func() {
				// udp does not send any packets on dial
				conn, err := dial(t.Context(), "", "")
				if err != nil {
					t.Error(err)
					return
				}
				defer conn.Close()
				if addr, ok := conn.RemoteAddr().(*net.UDPAddr); !ok || addr.String() != want {
					t.Errorf("expected %s, got %s", want, conn.RemoteAddr())
				}
			})
		}
		wg.Wait()
	}
}
