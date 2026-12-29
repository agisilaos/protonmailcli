package bridge

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
)

func parseRawMessage(raw []byte, includeBody bool) (DraftMessage, error) {
	return readMessage(bytes.NewReader(raw), includeBody)
}

func BenchmarkMIME(b *testing.B) {
	header := "From: Alex <alex@example.org>\r\nTo: me@example.org\r\nSubject: Report\r\nMIME-Version: 1.0\r\n"
	attachment := "Content-Type: application/pdf\r\nContent-Transfer-Encoding: base64\r\nContent-Disposition: attachment; filename=report.pdf\r\n\r\n"
	mixed := "Content-Type: multipart/mixed; boundary=example\r\n\r\n--example\r\nContent-Type: text/plain\r\n\r\nSee attached\r\n--example\r\n"
	for _, tc := range []struct {
		name  string
		size  int
		kind  string
		fetch bool
	}{
		{"text", 2, "text", false},
		{"largeHeader", 256, "header", true},
		{"pdf64", 64, "pdf", false},
		{"pdf1M", 1024, "pdf", false},
		{"pdf4M", 4096, "pdf", false},
		{"first4M", 4096, "first", false},
		{"mixed1M", 1024, "mixed", false},
		{"mixed4M", 4096, "mixed", false},
		{"fetchPDF", 4096, "pdf", true},
		{"fetchMixed", 4096, "mixed", true},
		{"pdf12M", 12288, "pdf", false},
		{"opaque256K", 256, "opaque", false},
		{"opaque1M", 1024, "opaque", false},
		{"opaque4M", 4096, "opaque", false},
		{"fetchOpaque", 4096, "opaque", true},
		{"mixed12M", 12288, "mixed", false},
	} {
		b.Run(tc.name, func(b *testing.B) {
			payload := strings.Repeat(strings.Repeat("QUJD", 19)+"\r\n", tc.size*1024/78)
			raw := header
			want := ""
			switch tc.kind {
			case "header":
				want = "hello"
				raw += "X-Long: " + strings.Repeat("x", tc.size*1024) + "\r\n\r\n" + want
			case "text":
				want = payload
				raw += "Content-Type: text/plain\r\n\r\n" + payload
			case "opaque":
				raw += "Content-Type: application/pkcs7-mime; smime-type=enveloped-data\r\nContent-Transfer-Encoding: base64\r\n\r\n" + payload
			case "pdf":
				raw += attachment + payload
			case "first":
				want = "See attached"
				raw += "Content-Type: multipart/mixed; boundary=example\r\n\r\n--example\r\n" + attachment + payload + "\r\n--example\r\nContent-Type: text/plain\r\n\r\nSee attached\r\n--example--\r\n"
			case "mixed":
				want = "See attached"
				raw += mixed + attachment + payload + "\r\n--example--\r\n"
			}
			data := []byte(raw)
			wire := []byte(fmt.Sprintf("* 1 FETCH (UID 1 FLAGS () BODY[] {%d}\r\n%s)\r\nA0000 OK fetched\r\n", len(data), raw))
			var result DraftMessage
			var err error
			b.ReportAllocs()
			for b.Loop() {
				if tc.fetch {
					c := IMAPClient{r: bufio.NewReader(bytes.NewReader(wire)), w: bufio.NewWriter(io.Discard)}
					result, err = c.fetchUID("INBOX", "1", fullMessage)
				} else {
					result, err = parseRawMessage(data, true)
				}
				if err != nil {
					b.Fatal(err)
				}
			}
			if result.Subject != "Report" || result.Body != want || !reflect.DeepEqual(result.To, []string{"me@example.org"}) {
				b.Fatal("wrong message")
			}
		})
	}
}

func TestMIMESelection(t *testing.T) {
	const mixed = "Content-Type: multipart/mixed; boundary=x\r\n\r\n"
	const start = "--x\r\n"
	const end = "\r\n--x--\r\n"
	const plain = "Content-Type: text/plain\r\n\r\n"
	const attachment = "Content-Disposition: attachment\r\n\r\n"
	const html = "Content-Type: text/html\r\n\r\n"
	const bad = "Content-Type: text/plain; charset=not-a-charset\r\n\r\n"
	large := strings.Repeat("a", 9000)
	for _, tc := range []struct{ name, raw, want, errText string }{
		{"discard first", mixed + start + attachment + large + "\r\n" + start + plain + "later" + end, "later", ""},
		{"first plain wins", mixed + start + plain + "first\r\n" + start + plain + "second" + end, "first", ""},
		{"empty plain wins", mixed + start + plain + "\r\n" + start + html + "later" + end, "", ""},
		{"broken skipped part", mixed + start + plain + "first\r\n" + start + attachment + large, "", "read MIME body"},
		{"broken skipped header", mixed + start + plain + "first\r\n" + start + "bad header\r\n\r\nignored" + end, "", "read MIME part"},
		{"unsupported only", mixed + start + bad + "bad\r\n" + start + attachment + large + end, "", "unsupported MIME charset"},
		{"fallback", mixed + start + bad + "bad\r\n" + start + html + "html" + end, "html", ""},
		{"opaque", "Content-Type: application/octet-stream\r\nContent-Transfer-Encoding: base64\r\n\r\nQUJD", "", ""},
		{"short body after long header", "X-Long: " + large + "\r\n" + plain + "hello", "hello", ""},
		{"long header", "X-Long: " + large + "\r\n" + plain + large, large, ""},
		{"encoded container", "Content-Transfer-Encoding: base64\r\n" + mixed + base64.StdEncoding.EncodeToString([]byte(start+plain+"inner"+end)), "inner", ""},
		{"nested", mixed + start + "Content-Type: multipart/alternative; boundary=y\r\n\r\n--y\r\n" + plain + "nested\r\n--y--" + end, "nested", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			msg, err := parseRawMessage([]byte(tc.raw), true)
			if tc.errText != "" {
				if err == nil || !strings.Contains(err.Error(), tc.errText) {
					t.Fatalf("got %v, want error containing %q", err, tc.errText)
				}
				return
			}
			if err != nil || msg.Body != tc.want {
				t.Fatalf("body %q, err %v, want %q", msg.Body, err, tc.want)
			}
		})
	}
}

func BenchmarkMIMECharset(b *testing.B) {
	const subject = "Subject: =?windows-1252?Q?Price_=80?=\r\n"
	const contentType = "Content-Type: text/plain; charset="
	const quoted = "\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n"
	for _, tc := range []struct{ charset, encoded, decoded string }{
		{"UTF-8", "Gr=C3=BC=C3=9Fe", "Grüße"},
		{"ISO-8859-1", "Gr=FC=DFe", "Grüße"},
		{"windows-1252", "=80 price", "€ price"},
	} {
		b.Run(tc.charset, func(b *testing.B) {
			raw := []byte(subject + contentType + tc.charset + quoted + tc.encoded)
			var msg DraftMessage
			var err error
			b.ReportAllocs()
			for b.Loop() {
				msg, err = parseRawMessage(raw, true)
				if err != nil {
					b.Fatal(err)
				}
			}
			if msg.Subject != "Price €" || msg.Body != tc.decoded {
				b.Fatalf("decoded subject %q and body %q", msg.Subject, msg.Body)
			}
		})
	}
}
