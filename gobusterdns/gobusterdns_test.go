package gobusterdns

import (
	"context"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/OJ/gobuster/v3/libgobuster"
)

func TestNewCustomDialerFormatsAddress(t *testing.T) {
	t.Parallel()
	// Ensure IPv4, IPv4:port, IPv6, and [IPv6]:port do not panic and produce a dialer
	cases := []string{"127.0.0.1", "127.0.0.1:5353", "2001:4860:4860::8888", "[2001:4860:4860::8888]:53"}
	for _, srv := range cases {
		dialer := newCustomDialer(srv, "udp")
		if dialer == nil {
			t.Fatalf("nil dialer for %s", srv)
		}
	}
}

func TestResultToStructured(t *testing.T) {
	t.Parallel()
	r := Result{
		Subdomain: "api.example.com",
		IPs:       []netip.Addr{netip.MustParseAddr("93.184.216.34")},
		CNAME:     "edge.example.com.",
	}
	m := r.ToStructured()
	if m["subdomain"] != "api.example.com" {
		t.Fatalf("unexpected subdomain: %v", m["subdomain"])
	}
	if m["cname"] != "edge.example.com." {
		t.Fatalf("unexpected cname: %v", m["cname"])
	}
	ips, ok := m["ips"].([]string)
	if !ok || len(ips) != 1 || ips[0] != "93.184.216.34" {
		t.Fatalf("unexpected ips: %v", m["ips"])
	}
}

func TestDNSResolverCustomDialerTimeoutNoPanic(t *testing.T) {
	t.Parallel()
	// Bind an unused UDP port that never responds to verify clean error handling without panic
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()

	globalOpts := &libgobuster.Options{Threads: 1, Wordlist: "-"}
	dnsOpts := NewOptions()
	dnsOpts.Domain = "example.invalid"
	dnsOpts.Resolver = pc.LocalAddr().String()
	dnsOpts.Protocol = "udp"
	dnsOpts.Timeout = 100 * time.Millisecond
	dnsOpts.CheckCNAME = true

	plugin, err := New(globalOpts, dnsOpts)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}

	prog := libgobuster.NewProgress()
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()

	// Should return timeout error cleanly, never panic
	_, err = plugin.ProcessWord(ctx, "www", prog)
	if err == nil {
		t.Fatal("expected timeout error from unresponsive UDP socket")
	}
}
