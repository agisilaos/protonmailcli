package bridge

import (
	"bufio"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestFollowUpSourceValidatesUIDBeforeExamine(t *testing.T) {
	for _, uid := range []string{"0", "1:*", "4294967296"} {
		err, sent := runIMAPExchange(t, func(c *IMAPClient) error {
			_, err := c.GetFollowUpSource("INBOX", uid)
			return err
		}, nil)
		if err == nil || len(sent) != 0 {
			t.Fatalf("UID %q: commands=%v err=%v", uid, sent, err)
		}
	}
}

// Compare the former full read and the follow-up read on prebuilt IMAP replies.
// Both paths include EXAMINE, UID FETCH and parsing, without sockets or TLS.
func BenchmarkFollowUpSource(b *testing.B) {
	const headers = "From: Sender <sender@example.invalid>\r\nTo: me@example.invalid\r\nSubject: Update\r\nMessage-ID: <parent@example.invalid>\r\nReferences: <root@example.invalid>\r\n"
	const part = "Content-Type: multipart/mixed; boundary=example\r\n\r\n--example\r\nContent-Type: text/plain\r\n\r\nSee attached\r\n--example\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=report.pdf\r\nContent-Transfer-Encoding: base64\r\n\r\n"
	for _, size := range []int{2, 1024, 4096, 12288, 25600} {
		for _, mode := range []string{"full", "headers"} {
			b.Run(fmt.Sprintf("%dKiB/%s", size, mode), func(b *testing.B) {
				raw, fields := headers+"\r\n", "BODY[HEADER.FIELDS (FROM TO SUBJECT MESSAGE-ID REFERENCES)]"
				read := (*IMAPClient).GetFollowUpSource
				if mode == "full" {
					read = (*IMAPClient).GetMessage
					fields = "FLAGS () BODY[]"
					if size == 2 {
						raw += strings.Repeat("x", size*1024)
					} else {
						raw = headers + part + strings.Repeat(strings.Repeat("QUJD", 19)+"\r\n", size*1024/78) + "--example--\r\n"
					}
				}
				wire := fmt.Sprintf("A0001 OK opened\r\n* 1 FETCH (UID 41 %s {%d}\r\n%s)\r\nA0002 OK fetched\r\n", fields, len(raw), raw)
				var msg DraftMessage
				var err error
				b.ReportAllocs()
				for b.Loop() {
					c := IMAPClient{r: bufio.NewReader(strings.NewReader(wire)), w: bufio.NewWriter(io.Discard), tag: 1}
					msg, err = read(&c, "INBOX", "41")
					if err != nil {
						b.Fatal(err)
					}
				}
				b.ReportMetric(float64(len(raw)), "literal-B/op")
				if msg.UID != "41" || msg.Mailbox != "INBOX" || msg.Subject != "Update" || msg.From != "Sender <sender@example.invalid>" ||
					!slices.Equal(msg.To, []string{"me@example.invalid"}) || msg.MessageID != "<parent@example.invalid>" || msg.References != "<root@example.invalid>" {
					b.Fatal("incorrect source headers")
				}
				if (mode == "headers") != (msg.Body == "") {
					b.Fatal("incorrect body handling")
				}
			})
		}
	}
}
