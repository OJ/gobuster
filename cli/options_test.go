package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/urfave/cli/v2"
)

func TestParseLocalIP(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		input    string
		wantIP   string
		wantPort int
		wantErr  bool
	}{
		{"IPv4 bare", "127.0.0.1", "127.0.0.1", 0, false},
		{"IPv4 with port", "127.0.0.1:8080", "127.0.0.1", 8080, false},
		{"IPv6 bare", "::1", "::1", 0, false},
		{"IPv6 with port", "[::1]:9090", "::1", 9090, false},
		{"Invalid port", "127.0.0.1:99999", "", 0, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			addr, err := parseLocalIP(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got nil", tc.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.input, err)
			}
			if addr.IP.String() != tc.wantIP {
				t.Fatalf("got IP %q, want %q", addr.IP.String(), tc.wantIP)
			}
			if addr.Port != tc.wantPort {
				t.Fatalf("got port %d, want %d", addr.Port, tc.wantPort)
			}
		})
	}
}

func TestParseGlobalOptionsDiscoverPatternWithoutPattern(t *testing.T) {
	dir := t.TempDir()
	wl := filepath.Join(dir, "wl.txt")
	if err := os.WriteFile(wl, []byte("admin\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dp := filepath.Join(dir, "discover.txt")
	if err := os.WriteFile(dp, []byte("{GOBUSTER}.bak\n\n{GOBUSTER}.old\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var parsedErr error
	var discoverCount int
	var jsonOut bool
	app := &cli.App{
		Flags: GlobalOptions(),
		Action: func(c *cli.Context) error {
			opts, err := ParseGlobalOptions(c)
			if err != nil {
				parsedErr = err
				return nil
			}
			discoverCount = len(opts.DiscoverPatterns)
			jsonOut = opts.JSONOutput
			return nil
		},
	}

	if err := app.Run([]string{"gobuster", "-w", wl, "-pd", dp, "--json"}); err != nil {
		t.Fatalf("app.Run error: %v", err)
	}
	if parsedErr != nil {
		t.Fatalf("ParseGlobalOptions failed when only -pd was provided: %v", parsedErr)
	}
	if discoverCount != 2 {
		t.Fatalf("expected 2 discover patterns, got %d", discoverCount)
	}
	if !jsonOut {
		t.Fatal("expected JSONOutput to be true")
	}
}

func TestParseGlobalOptionsInvalidThreads(t *testing.T) {
	dir := t.TempDir()
	wl := filepath.Join(dir, "wl.txt")
	if err := os.WriteFile(wl, []byte("admin\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var parsedErr error
	app := &cli.App{
		Flags: GlobalOptions(),
		Action: func(c *cli.Context) error {
			_, parsedErr = ParseGlobalOptions(c)
			return nil
		},
	}

	if err := app.Run([]string{"gobuster", "-w", wl, "-t", "0"}); err != nil {
		t.Fatalf("app.Run error: %v", err)
	}
	if parsedErr == nil {
		t.Fatal("expected error for threads=0, got nil")
	}
}
