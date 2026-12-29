package eml

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strings"
)

// The multipart reader compresses whitespace on folded headers. Remove
// just the line break before it sees the header. Stream payloads unchanged.
type unfoldedParts struct {
	in                                      *bufio.Reader
	marker                                  []byte
	header, continuing, closed              bool
	started, crlf, previousCRLF, previousCR bool
	pending                                 []byte
}

func unfoldParts(r io.Reader, boundary string) *unfoldedParts {
	return &unfoldedParts{in: bufio.NewReader(r), marker: []byte("--" + boundary)}
}
func (u *unfoldedParts) Read(dst []byte) (int, error) {
	for len(u.pending) == 0 {
		var line []byte
		var err error
		if u.header {
			// Peek can reuse the reader buffer, so keep an owned line.
			line, err = u.in.ReadBytes('\n')
			// multipart.Reader accepts only HTTP token names. Validate the wider
			// mail syntax first, then mask unsupported bytes in ignored child
			// extension names. The original top-level fields remain available.
			if len(line) > 0 && line[0] != ' ' && line[0] != '\t' {
				if colon := bytes.IndexByte(line, ':'); colon >= 0 {
					if !validField(string(line[:colon])) {
						return 0, fmt.Errorf("invalid child header")
					}
					for i, b := range line[:colon] {
						if strings.IndexByte("()<>@,;:\\\"/[]?={}", b) >= 0 {
							line[i] = '_'
						}
					}
				}
			}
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
			// Match the newline mode that multipart.Reader chooses from
			// the first boundary, including the separator before later markers.
			crlf := bytes.HasSuffix(line, []byte("\r\n")) || (u.continuing && u.previousCR && len(line) == 1 && line[0] == '\n')
			valid := !u.started || (crlf == u.crlf && (!u.crlf || u.previousCRLF))
			if u.started && !u.continuing && (!u.crlf || u.previousCRLF) && bytes.HasPrefix(value, u.marker) && bytes.Equal(bytes.TrimRight(value[len(u.marker):], " \t"), []byte("--")) {
				u.closed = true
			}
			u.previousCRLF = crlf
			if valid && !u.continuing && bytes.Equal(bytes.TrimRight(value, " \t"), u.marker) {
				u.started = true
				u.crlf = crlf
				u.header = true
			} else if u.header {
				if !u.continuing && len(value) == 0 {
					u.header = false
				} else if next, _ := u.in.Peek(1); len(next) == 1 && (next[0] == ' ' || next[0] == '\t') {
					u.pending = value
				}
			}
		}
		u.previousCR = line[len(line)-1] == '\r'
		u.continuing = partial
	}
	n := copy(dst, u.pending)
	u.pending = u.pending[n:]
	return n, nil
}
