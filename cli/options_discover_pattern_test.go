package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OJ/gobuster/v3/libgobuster"
	"github.com/urfave/cli/v2"
)

func runParseGlobalOptions(t *testing.T, args []string) (libgobuster.Options, error) {
	t.Helper()
	var (
		opts     libgobuster.Options
		parseErr error
	)
	app := &cli.App{
		Flags: GlobalOptions(),
		Action: func(c *cli.Context) error {
			opts, parseErr = ParseGlobalOptions(c)
			return nil
		},
	}
	if err := app.Run(append([]string{"gobuster"}, args...)); err != nil {
		t.Fatalf("app.Run failed unexpectedly: %v", err)
	}
	return opts, parseErr
}

func TestParseGlobalOptionsDiscoverPatternWithoutPattern(t *testing.T) {
	dir := t.TempDir()
	wordlistPath := filepath.Join(dir, "words.txt")
	discoverPath := filepath.Join(dir, "discover.txt")
	if err := os.WriteFile(wordlistPath, []byte("admin\n"), 0o600); err != nil {
		t.Fatalf("failed to write wordlist: %v", err)
	}
	if err := os.WriteFile(discoverPath, []byte("{GOBUSTER}.bak\n{GOBUSTER}.old\n"), 0o600); err != nil {
		t.Fatalf("failed to write discover pattern file: %v", err)
	}

	opts, err := runParseGlobalOptions(t, []string{"-w", wordlistPath, "--discover-pattern", discoverPath})
	if err != nil {
		t.Fatalf("ParseGlobalOptions failed when --discover-pattern is used without --pattern: %v", err)
	}
	if opts.DiscoverPatternFile != discoverPath {
		t.Fatalf("got DiscoverPatternFile=%q, want %q", opts.DiscoverPatternFile, discoverPath)
	}
	if len(opts.DiscoverPatterns) != 2 || opts.DiscoverPatterns[0] != "{GOBUSTER}.bak" || opts.DiscoverPatterns[1] != "{GOBUSTER}.old" {
		t.Fatalf("unexpected DiscoverPatterns: %#v", opts.DiscoverPatterns)
	}
}

func TestParseGlobalOptionsMissingDiscoverPatternWithValidPattern(t *testing.T) {
	dir := t.TempDir()
	wordlistPath := filepath.Join(dir, "words.txt")
	patternPath := filepath.Join(dir, "patterns.txt")
	missingDiscoverPath := filepath.Join(dir, "missing-discover.txt")
	if err := os.WriteFile(wordlistPath, []byte("admin\n"), 0o600); err != nil {
		t.Fatalf("failed to write wordlist: %v", err)
	}
	if err := os.WriteFile(patternPath, []byte("dev-{GOBUSTER}\n"), 0o600); err != nil {
		t.Fatalf("failed to write pattern file: %v", err)
	}

	_, err := runParseGlobalOptions(t, []string{"-w", wordlistPath, "--pattern", patternPath, "--discover-pattern", missingDiscoverPath})
	if err == nil {
		t.Fatalf("expected error for missing --discover-pattern file, got nil")
	}
	if !strings.Contains(err.Error(), "discover pattern file") || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("expected missing discover pattern file error, got: %v", err)
	}
}
