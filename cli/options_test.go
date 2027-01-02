package cli

import (
	"flag"
	"testing"

	"github.com/urfave/cli/v2"
)

func TestParseCommonHTTPOptionsAddsMissingScheme(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"hostname starting with http", "httpbin.org", "http://httpbin.org"},
		{"hostname starting with http and port", "httpserver.local:80", "http://httpserver.local:80"},
		{"hostname starting with http and https port", "httpbin.org:443", "https://httpbin.org:443"},
		{"existing http scheme", "http://httpbin.org", "http://httpbin.org"},
		{"existing https scheme", "https://httpbin.org", "https://httpbin.org"},
		{"scheme separator in path query", "example.com/path?next=http://example.org", "http://example.com/path?next=http://example.org"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			set := flag.NewFlagSet("test", flag.ContinueOnError)
			for _, f := range CommonHTTPOptions() {
				if err := f.Apply(set); err != nil {
					t.Fatal(err)
				}
			}
			if err := set.Parse([]string{"--url", tt.input}); err != nil {
				t.Fatal(err)
			}

			opts, err := ParseCommonHTTPOptions(cli.NewContext(cli.NewApp(), set, nil))
			if err != nil {
				t.Fatalf("ParseCommonHTTPOptions returned error: %v", err)
			}
			if got := opts.URL.String(); got != tt.expected {
				t.Fatalf("expected URL %q, got %q", tt.expected, got)
			}
		})
	}
}

func TestParseBasicHTTPOptionsLocalIP(t *testing.T) {
	t.Parallel()
	for _, ip := range []string{"127.0.0.1", "::1"} {
		set := flag.NewFlagSet("test", flag.ContinueOnError)
		for _, f := range BasicHTTPOptions() {
			if err := f.Apply(set); err != nil {
				t.Fatal(err)
			}
		}
		if err := set.Parse([]string{"--local-ip", ip}); err != nil {
			t.Fatal(err)
		}
		opts, err := ParseBasicHTTPOptions(cli.NewContext(cli.NewApp(), set, nil))
		if err != nil {
			t.Fatalf("%s: %v", ip, err)
		}
		if got := opts.LocalAddr.IP.String(); got != ip {
			t.Errorf("expected %s, got %s", ip, got)
		}
	}
}
