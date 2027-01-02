package gobustervhost

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/OJ/gobuster/v3/libgobuster"
)

func TestVhost(t *testing.T) {
	t.Parallel()
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "admin.example.com" {
			_, _ = fmt.Fprint(w, "admin area")
			return
		}
		_, _ = fmt.Fprint(w, "default")
	}))
	defer h.Close()
	u, err := url.Parse(h.URL)
	if err != nil {
		t.Fatal(err)
	}

	opts := NewOptions()
	opts.URL = u
	opts.Timeout = 5 * time.Second
	opts.Domain = "example.com"
	opts.AppendDomain = true
	v, err := New(&libgobuster.Options{}, opts, libgobuster.NewLogger(false))
	if err != nil {
		t.Fatal(err)
	}
	progress := libgobuster.NewProgress()
	if err := v.PreRun(t.Context(), progress); err != nil {
		t.Fatal(err)
	}
	for word, want := range map[string]bool{"admin": true, "missing": false} {
		res, err := v.ProcessWord(t.Context(), word, progress)
		if err != nil {
			t.Fatal(err)
		}
		if (res != nil) != want {
			t.Errorf("%s: expected found %t, got %v", word, want, res)
		}
	}
}
