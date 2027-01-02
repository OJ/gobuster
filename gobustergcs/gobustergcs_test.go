package gobustergcs

import (
	"testing"

	"github.com/OJ/gobuster/v3/libgobuster"
)

func TestIsValidBucketName(t *testing.T) {
	t.Parallel()
	s, err := New(&libgobuster.Options{}, NewOptions(), libgobuster.NewLogger(false))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{
		"my-bucket":  true,
		"my.bucket1": true,
		"ab":         false,
		"MyBucket":   false,
		"-bucket":    false,
		"bucket-":    false,
		".bucket":    false,
	} {
		if got := s.isValidBucketName(name); got != want {
			t.Errorf("%s: expected %t, got %t", name, want, got)
		}
	}
}
