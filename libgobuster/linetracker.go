package libgobuster

import "sync"

// lineTracker keeps track of the wordlist lines which still have outstanding
// work. Lines are finished out of order by the workers, so this is needed to
// determine an offset from which an interrupted run can be resumed without
// skipping any words.
type lineTracker struct {
	mu sync.Mutex
	// pending maps a line to the number of outstanding guesses
	pending map[int]int
	// next is the next line that will be read
	next int
}

func newLineTracker() *lineTracker {
	return &lineTracker{pending: make(map[int]int)}
}

// skip marks the first n lines as already processed
func (l *lineTracker) skip(n int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.next = n
}

// begin registers the next line. The line is pending until done is called.
func (l *lineTracker) begin() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	line := l.next
	l.next++
	l.pending[line] = 1
	return line
}

// add registers n more outstanding guesses for a line
func (l *lineTracker) add(line, n int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pending[line] += n
}

// done marks a single piece of work of a line as finished
func (l *lineTracker) done(line int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pending[line]--
	if l.pending[line] == 0 {
		delete(l.pending, line)
	}
}

// offset returns the number of leading lines that are completely processed
func (l *lineTracker) offset() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	offset := l.next
	for line := range l.pending {
		offset = min(offset, line)
	}
	return offset
}
