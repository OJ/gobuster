package libgobuster

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// URLWithPath returns the url with the path set to encodedPath, which is sent as is.
// This way percent-encoded words like %2e%2e are not encoded again to %252e%252e.
// If encodedPath is not a valid encoded path, the unencoded path is used instead.
func URLWithPath(u url.URL, encodedPath, path string) url.URL {
	if decoded, err := url.PathUnescape(encodedPath); err == nil {
		u.Path = decoded
		u.RawPath = encodedPath
		// RawPath is ignored if it contains characters that need to be encoded. The
		// decoded path would be sent in this case, so only use it if it is kept.
		if u.EscapedPath() == encodedPath {
			return u
		}
	}

	u.Path = path
	u.RawPath = ""
	return u
}

// Set is a set of Ts
type Set[T comparable] struct {
	Set map[T]bool
}

// NewSet creates a new initialized Set
func NewSet[T comparable]() Set[T] {
	return Set[T]{Set: map[T]bool{}}
}

// Add an element to a set
func (set *Set[T]) Add(s T) bool {
	_, found := set.Set[s]
	set.Set[s] = true
	return !found
}

// AddRange adds a list of elements to a set
func (set *Set[T]) AddRange(ss []T) {
	for _, s := range ss {
		set.Set[s] = true
	}
}

// Contains tests if an element is in a set
func (set *Set[T]) Contains(s T) bool {
	_, found := set.Set[s]
	return found
}

// ContainsAny checks if any of the elements exist
func (set *Set[T]) ContainsAny(ss []T) bool {
	for _, s := range ss {
		if set.Set[s] {
			return true
		}
	}
	return false
}

// Length returns the length of the Set
func (set *Set[T]) Length() int {
	return len(set.Set)
}

// Stringify the set
func (set *Set[T]) Stringify() string {
	values := make([]string, len(set.Set))
	i := 0
	for s := range set.Set {
		values[i] = fmt.Sprint(s)
		i++
	}
	return strings.Join(values, ",")
}

// This method is much faster than lineCounterSlow. It counts physical lines,
// including blank and comment lines; the feeder adjusts blank lines later.
func lineCounter(r io.Reader) (int, error) {
	buf := make([]byte, 32*1024)
	count := 0
	lineSep := []byte{'\n'}
	var lastChar byte
	var hasData bool

	for {
		c, err := r.Read(buf)
		count += bytes.Count(buf[:c], lineSep)

		// store last character received if we got any bytes
		if c > 0 {
			hasData = true
			lastChar = buf[c-1] // nolint:gosec
		}

		switch {
		case errors.Is(err, io.EOF):
			// A final line without a newline still counts.
			if hasData && lastChar != '\n' {
				count++
			}
			return count, nil

		case err != nil:
			return -1, err
		}
	}
}

func lineCounterSlow(r io.Reader) (int, error) {
	scanner := bufio.NewScanner(r)
	scanner.Split(bufio.ScanLines)
	var count int
	for scanner.Scan() {
		w := scanner.Text()
		if w == "" {
			continue
		}

		count++
	}
	if err := scanner.Err(); err != nil {
		return -1, err
	}
	return count, nil
}

// AddDefaultPort adds the port to the address if it does not contain one.
// IPv6 addresses can be supplied with or without brackets.
func AddDefaultPort(address, port string) string {
	if _, _, err := net.SplitHostPort(address); err == nil {
		return address
	}
	host := strings.TrimSuffix(strings.TrimPrefix(address, "["), "]")
	return net.JoinHostPort(host, port)
}

// DefaultUserAgent returns the default user agent to use in HTTP requests
func DefaultUserAgent() string {
	return fmt.Sprintf("gobuster/%s", VERSION)
}

// ParseExtensions parses the extensions provided as a comma separated list
func ParseExtensions(extensions string) (Set[string], error) {
	ret := NewSet[string]()

	if extensions == "" {
		return ret, nil
	}

	for e := range strings.SplitSeq(extensions, ",") {
		e = strings.TrimSpace(e)
		// remove leading . from extensions
		e = strings.TrimPrefix(e, ".")
		// skip empty entries, for example from a trailing comma in
		// "php,". An empty extension made gobuster request "word."
		// for every word in the wordlist.
		if e == "" {
			continue
		}
		ret.Add(e)
	}
	return ret, nil
}

func ParseExtensionsFile(file string) ([]string, error) {
	var ret []string

	stream, err := os.Open(file)
	if err != nil {
		return ret, err
	}
	defer stream.Close()

	scanner := bufio.NewScanner(stream)
	for scanner.Scan() {
		e := scanner.Text()
		e = strings.TrimSpace(e)
		// remove leading . from extensions
		e = strings.TrimPrefix(e, ".")
		// skip blank lines, an empty extension would make gobuster
		// request "word." for every word in the wordlist
		if e == "" {
			continue
		}
		ret = append(ret, e)
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return ret, nil
}

// ParseCommaSeparatedInt parses the status codes provided as a comma separated list
func ParseCommaSeparatedInt(inputString string) (Set[int], error) {
	ret := NewSet[int]()

	if inputString == "" {
		return ret, nil
	}

	for part := range strings.SplitSeq(inputString, ",") {
		part = strings.TrimSpace(part)
		// check for range
		if strings.Contains(part, "-") {
			re := regexp.MustCompile(`^\s*(\d+)\s*-\s*(\d+)\s*$`)
			match := re.FindStringSubmatch(part)
			if match == nil || len(match) != 3 {
				return NewSet[int](), fmt.Errorf("invalid range given: %s", part)
			}
			from := strings.TrimSpace(match[1])
			to := strings.TrimSpace(match[2])
			fromI, err := strconv.Atoi(from)
			if err != nil {
				return NewSet[int](), fmt.Errorf("invalid string in range %s: %s", part, from)
			}
			toI, err := strconv.Atoi(to)
			if err != nil {
				return NewSet[int](), fmt.Errorf("invalid string in range %s: %s", part, to)
			}
			if toI < fromI {
				return NewSet[int](), fmt.Errorf("invalid range given: %s", part)
			}
			for i := fromI; i <= toI; i++ {
				ret.Add(i)
			}
		} else {
			i, err := strconv.Atoi(part)
			if err != nil {
				return NewSet[int](), fmt.Errorf("invalid string given: %s", part)
			}
			ret.Add(i)
		}
	}
	return ret, nil
}

// Windows reserved characters: < > : " | ? * and control characters (0-31)
var filenameInvalidChars = regexp.MustCompile(`[<>:"|?*\x00-\x1f]`)

// sanitizeFilename removes or replaces invalid characters from a filename
// to make it safe for use on Windows, macOS, and Linux filesystems
func SanitizeFilename(filename string) string {
	if filename == "" {
		return "unnamed"
	}

	// Remove leading/trailing whitespace
	filename = strings.TrimSpace(filename)

	// Replace path separators and other problematic characters
	filename = strings.ReplaceAll(filename, "/", "_")
	filename = strings.ReplaceAll(filename, "\\", "_")

	filename = filenameInvalidChars.ReplaceAllString(filename, "_")

	// Remove non-printable Unicode characters
	filename = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return '_'
	}, filename)

	// Remove trailing dots and spaces before checking Windows reserved names
	filename = strings.TrimRight(filename, ". ")

	// Ensure filename isn't empty after sanitization
	if filename == "" {
		return "unnamed"
	}

	// Windows reserved names (case-insensitive)
	reservedNames := []string{
		"CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9",
	}

	// Check if filename (before the first dot, ignoring trailing spaces) is a reserved name
	base, _, _ := strings.Cut(filename, ".")
	nameOnly := strings.TrimRight(base, " ")
	for _, reserved := range reservedNames {
		if strings.EqualFold(nameOnly, reserved) {
			filename = "_" + filename
			break
		}
	}

	filename = filepath.Base(filename)

	// Limit length to 255 characters (common filesystem limit)
	if len(filename) > 255 {
		ext := filepath.Ext(filename)
		base := strings.TrimSuffix(filename, ext)
		maxBase := 255 - len(ext)
		if maxBase > 0 {
			filename = base[:maxBase] + ext
		} else {
			filename = filename[:255]
		}
	}

	return filename
}
