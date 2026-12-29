package eml

import (
	"bufio"
	"bytes"
	"io"
)

// The multipart reader compresses whitespace on folded headers. Remove
// just the line break before it sees the header. Stream payloads unchanged.
type unfoldedParts struct {
	in                 *bufio.Reader
	marker             []byte
	header, continuing bool
	pending            []byte
}

func unfoldParts(r io.Reader, boundary string) io.Reader {
	return &unfoldedParts{in: bufio.NewReader(r), marker: []byte("--" + boundary)}
}
func (u *unfoldedParts) Read(dst []byte) (int, error) {
	for len(u.pending) == 0 {
		var line []byte
		var err error
		if u.header {
			// Peek can reuse the reader buffer, so keep an owned line.
			line, err = u.in.ReadBytes('\n')
		} else {
			line, err = u.in.ReadSlice('\n')
		}
		if len(line) == 0 {
			return 0, err
		}
		// A complete boundary fits in the reader. A payload line can span buffers.
		partial := err == bufio.ErrBufferFull
		u.pending = line
		if !partial {
			value := bytes.TrimSuffix(bytes.TrimSuffix(line, []byte("\n")), []byte("\r"))
			if !u.continuing && bytes.Equal(bytes.TrimRight(value, " \t"), u.marker) {
				u.header = true
			} else if u.header {
				if !u.continuing && len(value) == 0 {
					u.header = false
				} else if next, _ := u.in.Peek(1); len(next) == 1 && (next[0] == ' ' || next[0] == '\t') {
					u.pending = value
				}
			}
		}
		u.continuing = partial
	}
	n := copy(dst, u.pending)
	u.pending = u.pending[n:]
	return n, nil
}
