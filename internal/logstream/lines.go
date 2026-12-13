package logstream

import (
	"bytes"
	"errors"
	"io"
	"strings"
)

// Line is one complete line of log output.
type Line struct {
	Text   string
	Offset int64 // byte position right after this line; used to resume
}

// LineReader reads complete lines from a file that is still growing. A line
// without its trailing newline yet is kept until the rest arrives.
type LineReader struct {
	r       io.Reader
	offset  int64
	pending []byte
	buf     []byte
}

// NewLineReader reads from r, which must already be positioned at offset.
func NewLineReader(r io.Reader, offset int64) *LineReader {
	return &LineReader{r: r, offset: offset, buf: make([]byte, 32<<10)}
}

// ReadLines returns every complete line available until EOF. Calling it
// again later returns whatever was appended in the meantime.
func (l *LineReader) ReadLines() ([]Line, error) {
	var lines []Line
	for {
		n, err := l.r.Read(l.buf)
		if n > 0 {
			l.pending = append(l.pending, l.buf[:n]...)
			lines = l.splitPending(lines)
		}
		if errors.Is(err, io.EOF) {
			return lines, nil
		}
		if err != nil {
			return lines, err
		}
	}
}

func (l *LineReader) splitPending(lines []Line) []Line {
	start := 0
	for {
		i := bytes.IndexByte(l.pending[start:], '\n')
		if i < 0 {
			break
		}
		end := start + i
		l.offset += int64(i + 1)
		lines = append(lines, Line{Text: clean(l.pending[start:end]), Offset: l.offset})
		start = end + 1
	}
	// Keep only the unfinished tail, reusing the same backing array.
	l.pending = append(l.pending[:0], l.pending[start:]...)
	return lines
}

// Flush returns the unfinished last line, if any. Used when the log is
// known to be complete.
func (l *LineReader) Flush() (Line, bool) {
	if len(l.pending) == 0 {
		return Line{}, false
	}
	l.offset += int64(len(l.pending))
	line := Line{Text: clean(l.pending), Offset: l.offset}
	l.pending = l.pending[:0]
	return line, true
}

// clean removes carriage returns: SSE treats "\r" as a line break, so one
// inside a message would corrupt the stream.
func clean(b []byte) string {
	return strings.ReplaceAll(string(b), "\r", "")
}
