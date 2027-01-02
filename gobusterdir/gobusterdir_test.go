package gobusterdir

import (
	"net/http"
	"testing"

	"github.com/OJ/gobuster/v3/libgobuster"
)

func TestAdditionalWordsLen(t *testing.T) {
	t.Parallel()

	tt := []struct {
		testName   string
		extensions map[string]bool
	}{
		{"No extensions", map[string]bool{}},
		{"Some extensions", map[string]bool{"htm": true, "html": true, "php": true}},
	}

	globalOpts := libgobuster.Options{}
	for _, x := range tt {
		t.Run(x.testName, func(t *testing.T) {
			t.Parallel()

			opts := OptionsDir{}
			opts.ExtensionsParsed.Set = x.extensions

			d, err := New(&globalOpts, &opts, nil)
			if err != nil {
				t.Fatalf("got error creating gobusterdir: %v", err)
			}

			calculatedLen := d.AdditionalWordsLen()
			wordsLen := len(d.AdditionalWords("dummy"))

			if calculatedLen != wordsLen {
				t.Fatalf("Mismatched additional words length: %d got %d generated words %v", calculatedLen, wordsLen, d.AdditionalWords("dummy"))
			}
		})
	}
}

func TestPathEncoding(t *testing.T) {
	t.Parallel()

	tt := []struct {
		name     string
		path     string
		word     string
		useSlash bool
		want     string
	}{
		{"plain word", "", "admin", false, "/admin"},
		{"leading slash", "/base/", "/admin", false, "/base/admin"},
		{"percent-encoded word", "/cgi-bin", "%2e%2e/%2e%2e/etc/passwd", false, "/cgi-bin/%2e%2e/%2e%2e/etc/passwd"},
		{"percent-encoded word with slash", "/", "%2e%2e", true, "/%2e%2e/"},
		{"encoded slash in base path", "/a%2fb", "admin", false, "/a%2fb/admin"},
		{"double encoded word", "/", "%252e", false, "/%252e"},
		{"word with space", "/", "a b", false, "/a%20b"},
		{"word with question mark", "/", "a?b", false, "/a%3Fb"},
		{"invalid encoding", "/a%20b", "100%", false, "/a%20b/100%25"},
		{"encoded word with space", "/", "%2e%2e/a b", false, "/%252e%252e/a%20b"},
	}
	for _, x := range tt {
		t.Run(x.name, func(t *testing.T) {
			t.Parallel()

			// room for the two prerun requests and the word
			got := make(chan string, 3)
			d := newTestPlugin(t, func(w http.ResponseWriter, r *http.Request) {
				got <- r.RequestURI
				http.NotFound(w, r)
			}, func(o *OptionsDir) {
				o.URL.Path, o.URL.RawPath = "", ""
				u, err := o.URL.Parse(x.path)
				if err != nil {
					t.Fatal(err)
				}
				o.URL = u
				o.UseSlash = x.useSlash
			})
			p := newTestProgress(t)
			if err := d.PreRun(t.Context(), p); err != nil {
				t.Fatal(err)
			}
			<-got
			<-got
			if _, err := d.ProcessWord(t.Context(), x.word, p); err != nil {
				t.Fatal(err)
			}
			if g := <-got; g != x.want {
				t.Fatalf("expected path %q, got %q", x.want, g)
			}
		})
	}
}
