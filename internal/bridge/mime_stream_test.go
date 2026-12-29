package bridge

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

type measuredReader struct {
	io.Reader
	largest int
}

func (r *measuredReader) Read(p []byte) (int, error) {
	r.largest = max(r.largest, len(p))
	return r.Reader.Read(p)
}

func TestMIMEStreamBoundedFetch(t *testing.T) {
	// Both a nested attachment and the epilogue may be much bigger than the
	// selected text. Neither belongs in a message-sized read buffer.
	const headers = "Subject: example\r\nContent-Type: multipart/mixed; boundary=outer\r\n\r\n--outer\r\nContent-Type: multipart/mixed; boundary=inner\r\n\r\n--inner\r\n\r\nhello\r\n--inner\r\nContent-Disposition: attachment\r\n\r\n"
	raw := headers + strings.Repeat("x", 1<<20) + "\r\n--inner--\r\n\r\n--outer--\r\n" + strings.Repeat("y", 1<<20)
	wire := fmt.Sprintf("* 1 FETCH (BODY[] {%d}\r\n%s UID 41 FLAGS (work))\r\nA0001 OK fetched\r\nA0002 OK next\r\n", len(raw), raw)
	r := &measuredReader{Reader: strings.NewReader(wire)}
	c := IMAPClient{r: bufio.NewReader(r), w: bufio.NewWriter(io.Discard), tag: 1}
	m, err := c.fetchUID("INBOX", "41", fullMessage)
	if err != nil || m.Body != "hello" || m.Subject != "example" || len(m.Flags) != 1 || m.Flags[0] != "work" {
		t.Fatalf("got %+v, %v", m, err)
	}
	if err := c.simple("NOOP"); err != nil {
		t.Fatal(err)
	}
	if r.largest > 32<<10 {
		t.Fatalf("requested a %d-byte read for discarded content", r.largest)
	}
}

func TestMIMEStreamFetchCompletion(t *testing.T) {
	broken := "bad header\r\n\r\n" + strings.Repeat("A0001 OK ignored\r\n", 1024)
	good := "Subject: ok\r\n\r\ntext"
	literal := func(raw, uid string) string {
		return fmt.Sprintf("* 1 FETCH (BODY[] {%d}\r\n%s UID %s)\r\n", len(raw), raw, uid)
	}
	for _, tc := range []struct{ name, reply, want string }{
		{"unrelated malformed", literal(broken, "72") + literal(good, "41") + "A0001 OK fetched\r\n", ""},
		{"unrelated first UID", fmt.Sprintf("* 1 FETCH (UID 72 BODY[] {%d}\r\n%s)\r\n", len(broken), broken) + literal(good, "41") + "A0001 OK fetched\r\n", ""},
		{"rejection first", literal(broken, "41") + "A0001 NO denied\r\n", "imap fetch failed"},
		{"decode failure", literal(broken, "41") + "A0001 OK fetched\r\n", "malformed header"},
		{"last matching literal", literal(broken, "41") + literal(good, "41") + "A0001 OK fetched\r\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := IMAPClient{r: bufio.NewReader(strings.NewReader(tc.reply + "A0002 OK done\r\n")), w: bufio.NewWriter(io.Discard), tag: 1}
			m, err := c.fetchUID("INBOX", "41", fullMessage)
			if tc.want == "" {
				if err != nil || m.Body != "text" {
					t.Fatalf("got body %q, err %v", m.Body, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
			if err := c.simple("NOOP"); err != nil || c.r.Buffered() != 0 {
				t.Fatalf("lost framing: %v", err)
			}
		})
	}
	c := IMAPClient{r: bufio.NewReader(strings.NewReader("* 1 FETCH (UID 41 BODY[] {8192}\r\n" + broken[:100])), w: bufio.NewWriter(io.Discard), tag: 1}
	if _, err := c.fetchUID("INBOX", "41", fullMessage); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncation: %v", err)
	}
}

func TestMIMEStreamCompatibility(t *testing.T) {
	const outer = "Content-Type: multipart/mixed; boundary=x\r\n\r\n--x\r\n"
	const inner = "Content-Type: multipart/alternative; boundary=y\r\n\r\n--y\r\n"
	const end = "\r\n--x--\r\n"
	for _, tc := range []struct{ name, raw, want, errText string }{
		{"broken base64", "Content-Transfer-Encoding: base64\r\n\r\nQUJD!", "QUJD!", ""},
		{"separately padded base64", "Content-Transfer-Encoding: base64\r\n\r\nYQ==" + strings.Repeat("\r\n", 1024) + "Yg==", "ab", ""},
		{"broken quoted printable", "Content-Transfer-Encoding: quoted-printable\r\n\r\nx=41=\x00", "x=41=\x00", ""},
		{"invalid utf8", "Content-Type: text/plain; charset=UTF-8\r\n\r\na\xffb", "a�b", ""},
		{"nested fallback", outer + inner + "Content-Type: text/plain; charset=unknown\r\n\r\nbad\r\n--y--\r\n--x\r\nContent-Type: text/html\r\n\r\nfallback" + end, "fallback", ""},
		{"nested epilogue", outer + inner + "\r\ninner\r\n--y--\r\n" + strings.Repeat("z", 65536) + end, "inner", ""},
		{"outer truncation", outer + inner + "\r\ninner\r\n--y--\r\n", "", "read MIME body"},
		{"malformed later child", outer + "Content-Type: text/html\r\n\r\nhtml\r\n--x\r\n" + inner + "\r\nincomplete" + end, "html", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := parseRawMessage([]byte(tc.raw), true)
			if tc.errText != "" {
				if err == nil || !strings.Contains(err.Error(), tc.errText) {
					t.Fatalf("got %v, want %s", err, tc.errText)
				}
			} else if err != nil || m.Body != tc.want {
				t.Fatalf("body %.120q error %v", m.Body, err)
			}
		})
	}
}

func TestMIMEStreamTransportError(t *testing.T) {
	// A one-shot transport failure during parsing must survive MIME fallback.
	raw := "Subject: partial\r\n\r\n" + strings.Repeat("x", 9000)
	wire := fmt.Sprintf("* 1 FETCH (UID 41 BODY[] {%d}\r\n%s)\r\nA0001 OK fetched\r\n", len(raw), raw)
	r := iotest.TimeoutReader(strings.NewReader(wire))
	c := IMAPClient{r: bufio.NewReader(r), w: bufio.NewWriter(io.Discard), tag: 1}
	if _, err := c.fetchUID("INBOX", "41", fullMessage); err != iotest.ErrTimeout {
		t.Fatalf("got %v, want transport timeout", err)
	}
}

// BenchmarkMIMEStream measures decoding alone and the full IMAP literal path.
// Inputs and simulated server replies are constructed outside the timed loop.
func BenchmarkMIMEStream(b *testing.B) {
	const headers = "From: Alex <alex@example.invalid>\r\nTo: me@example.invalid\r\nSubject: Report\r\nMIME-Version: 1.0\r\n"
	const mixed = "Content-Type: multipart/mixed; boundary=example\r\n\r\n--example\r\nContent-Type: text/plain\r\n\r\nSee attached\r\n--example\r\n"
	const attachment = "Content-Type: application/pdf\r\nContent-Transfer-Encoding: base64\r\nContent-Disposition: attachment; filename=report.pdf\r\n\r\n"
	const nested = "Content-Type: multipart/related; boundary=outer\r\n\r\n--outer\r\n"
	for _, tc := range []struct {
		name string
		kib  int
	}{
		{"text", 2}, {"utf8", 1024}, {"base64", 1024}, {"mixed", 4096}, {"nested", 4096}, {"nested", 25600}, {"opaque", 25600},
	} {
		b.Run(fmt.Sprintf("%s%dKiB", tc.name, tc.kib), func(b *testing.B) {
			n := tc.kib * 1024
			payload := strings.Repeat(strings.Repeat("QUJD", 19)+"\r\n", n/78)
			raw, want := headers, ""
			switch tc.name {
			case "text", "utf8":
				want = strings.Repeat("x", n)
				raw += "Content-Type: text/plain; charset=UTF-8\r\n\r\n" + want
			case "base64":
				raw += "Content-Type: text/plain\r\nContent-Transfer-Encoding: base64\r\n\r\n" + payload
				want = strings.Repeat("ABC", 19*(n/78))
			case "mixed", "nested":
				if tc.name == "nested" {
					raw += nested
				}
				raw += mixed + attachment + payload + "--example--\r\n"
				if tc.name == "nested" {
					raw += "\r\n--outer--\r\n"
				}
				want = "See attached"
			case "opaque":
				raw += attachment + payload
			}
			data := []byte(raw)
			wire := []byte(fmt.Sprintf("* 1 FETCH (UID 41 FLAGS () BODY[] {%d}\r\n%s)\r\nA0001 OK fetched\r\n", len(raw), raw))
			for _, path := range []string{"decode", "fetch"} {
				b.Run(path, func(b *testing.B) {
					var result DraftMessage
					var err error
					b.ReportAllocs()
					for b.Loop() {
						if path == "fetch" {
							c := IMAPClient{r: bufio.NewReader(bytes.NewReader(wire)), w: bufio.NewWriter(io.Discard), tag: 1}
							result, err = c.fetchUID("INBOX", "41", fullMessage)
						} else {
							result, err = parseRawMessage(data, true)
						}
						if err != nil {
							b.Fatal(err)
						}
					}
					if result.Subject != "Report" || result.Body != want || len(result.To) != 1 || result.To[0] != "me@example.invalid" {
						b.Fatal("unexpected decoded message")
					}
				})
			}
		})
	}
}
