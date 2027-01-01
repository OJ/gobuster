package libgobuster

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"syscall"
)

var (
	ErrTimeout           = errors.New("timeout occurred during the request")
	ErrEOF               = errors.New("server closed connection without sending any data back. Maybe you are connecting via https to on http port or vice versa?")
	ErrConnectionRefused = errors.New("connection refused")
	ErrInvalidOptions    = errors.New("please provide valid options")
	ErrInvalidThreads    = errors.New("threads must be bigger than 0")
)

// isTimeout also detects wrapped timeouts, which os.IsTimeout does not
func isTimeout(err error) bool {
	if os.IsTimeout(err) {
		return true
	}
	netErr, ok := errors.AsType[net.Error](err)
	return ok && netErr.Timeout()
}

// friendlyRequestError maps common request errors to more user friendly ones.
// All other errors are returned unchanged.
func friendlyRequestError(err error) error {
	switch {
	case errors.Is(err, io.EOF):
		return ErrEOF
	case isTimeout(err):
		return ErrTimeout
	case errors.Is(err, syscall.ECONNREFUSED):
		return ErrConnectionRefused
	default:
		return err
	}
}

// ConnectionError converts an error from an initial connection check to a user
// friendly error
func ConnectionError(target string, err error) error {
	switch friendly := friendlyRequestError(err); {
	case errors.Is(friendly, ErrEOF), errors.Is(friendly, ErrTimeout), errors.Is(friendly, ErrConnectionRefused):
		return friendly
	default:
		return fmt.Errorf("unable to connect to %s: %w", target, err)
	}
}
