package gobustergcs

import (
	"bytes"
	"fmt"

	"github.com/fatih/color"
)

var green = color.New(color.FgGreen).FprintfFunc()

// Result represents a single result
type Result struct {
	Found      bool
	BucketName string
	Status     string
}

// ToStructured returns a structured representation for JSON output
func (r Result) ToStructured() map[string]any {
	return map[string]any{
		"bucket": r.BucketName,
		"url":    fmt.Sprintf("https://storage.googleapis.com/storage/v1/b/%s/o", r.BucketName),
		"status": r.Status,
	}
}

// ResultToString converts the Result to its textual representation
func (r Result) ResultToString() (string, error) {
	buf := &bytes.Buffer{}

	c := green

	c(buf, "https://storage.googleapis.com/storage/v1/b/%s/o", r.BucketName)

	if r.Status != "" {
		c(buf, " [%s]", r.Status)
	}
	c(buf, "\n")

	str := buf.String()
	return str, nil
}
