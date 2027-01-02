package gobusterdir

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/OJ/gobuster/v3/libgobuster"
)

func newTestPlugin(t *testing.T, handler http.HandlerFunc, modify func(*OptionsDir)) *GobusterDir {
	t.Helper()
	h := httptest.NewServer(handler)
	t.Cleanup(h.Close)
	u, err := url.Parse(h.URL)
	if err != nil {
		t.Fatal(err)
	}
	opts := NewOptions()
	opts.URL = u
	opts.Timeout = 5 * time.Second
	opts.StatusCodesBlacklistParsed.Add(http.StatusNotFound)
	if modify != nil {
		modify(opts)
	}
	d, err := New(&libgobuster.Options{}, opts, libgobuster.NewLogger(false))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// newTestProgress returns a progress that discards all messages
func newTestProgress(t *testing.T) *libgobuster.Progress {
	t.Helper()
	p := libgobuster.NewProgress()
	go func() {
		for range p.MessageChan { // nolint:revive
		}
	}()
	t.Cleanup(func() { close(p.MessageChan) })
	return p
}

func TestPreRunWildcard(t *testing.T) {
	t.Parallel()

	catchAll := func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, "catchall") }
	tt := []struct {
		name         string
		handler      http.HandlerFunc
		modify       func(*OptionsDir)
		wantWildcard bool
	}{
		{"not found", http.NotFound, nil, false},
		{"wildcard", catchAll, nil, true},
		{"wildcard with positive status codes", catchAll, func(o *OptionsDir) {
			o.StatusCodesBlacklistParsed = libgobuster.NewSet[int]()
			o.StatusCodesParsed.Add(http.StatusOK)
		}, true},
		{"status code not selected", catchAll, func(o *OptionsDir) {
			o.StatusCodesBlacklistParsed = libgobuster.NewSet[int]()
			o.StatusCodesParsed.Add(http.StatusForbidden)
		}, false},
		{"length excluded", catchAll, func(o *OptionsDir) { o.ExcludeLengthParsed.Add(len("catchall")) }, false},
		{"force", catchAll, func(o *OptionsDir) { o.Force = true }, false},
		{"regex matches", catchAll, func(o *OptionsDir) { o.Regex = regexp.MustCompile("catch") }, true},
		{"regex filters wildcard", catchAll, func(o *OptionsDir) { o.Regex = regexp.MustCompile("admin") }, false},
		{"inverted regex filters wildcard", catchAll, func(o *OptionsDir) {
			o.Regex = regexp.MustCompile("catch")
			o.RegexInvert = true
		}, false},
	}
	for _, x := range tt {
		t.Run(x.name, func(t *testing.T) {
			t.Parallel()
			d := newTestPlugin(t, x.handler, x.modify)
			err := d.PreRun(t.Context(), newTestProgress(t))
			if _, ok := errors.AsType[*WildcardError](err); ok != x.wantWildcard {
				t.Fatalf("wildcard error expected: %t, got error: %v", x.wantWildcard, err)
			}
			if !x.wantWildcard && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestProcessWord(t *testing.T) {
	t.Parallel()
	handler := func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/admin":
			_, _ = fmt.Fprint(w, "secret")
		case "/slow.iso":
			// headers are sent, but the body never finishes in time
			w.Header().Set("Content-Length", "5000")
			_, _ = fmt.Fprint(w, strings.Repeat("x", 100))
			w.(http.Flusher).Flush() // nolint:errcheck,forcetypeassert
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
		default:
			http.NotFound(w, r)
		}
	}
	tt := []struct {
		word     string
		regex    *regexp.Regexp
		wantSize int64 // -1 means no result
	}{
		{"admin", nil, 6},
		{"missing", nil, -1},
		{"admin", regexp.MustCompile("secret"), 6},
		{"admin", regexp.MustCompile("other"), -1},
		{"slow.iso", nil, 5000},
		{"slow.iso", regexp.MustCompile("^x+$"), 5000},
	}
	for _, x := range tt {
		t.Run(fmt.Sprintf("%s regex %v", x.word, x.regex), func(t *testing.T) {
			t.Parallel()
			d := newTestPlugin(t, handler, func(o *OptionsDir) {
				o.Regex = x.regex
				if x.word == "slow.iso" {
					o.Timeout = 300 * time.Millisecond
				}
			})
			res, err := d.ProcessWord(t.Context(), x.word, newTestProgress(t))
			if err != nil {
				t.Fatal(err)
			}
			if x.wantSize == -1 {
				if res != nil {
					t.Fatalf("expected no result, got %v", res)
				}
				return
			}
			r, ok := res.(Result)
			if !ok {
				t.Fatalf("expected a result, got %v", res)
			}
			if r.Size != x.wantSize {
				t.Fatalf("expected size %d, got %d", x.wantSize, r.Size)
			}
		})
	}
}
