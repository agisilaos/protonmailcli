package bridge

import (
	"strings"
	"testing"
)

func TestMessagesDecodeMIMECharsetsAndSubjects(t *testing.T) {
	for _, tc := range []struct {
		name, raw, subject, body string
		wantError                bool
	}{
		{name: "latin1", raw: "Subject: =?UTF-8?Q?Gr=C3=BC=C3=9Fe?=\r\nContent-Type: text/plain; charset=ISO-8859-1\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\nGr=FC=DFe", subject: "Grüße", body: "Grüße"},
		{name: "windows1252 multipart", raw: "Subject: =?ISO-8859-1?Q?Gr=FC=DFe?=\r\nContent-Type: multipart/alternative; boundary=part\r\n\r\n--part\r\nContent-Type: text/plain; charset=windows-1252\r\nContent-Transfer-Encoding: base64\r\n\r\ngCBwcmljZQ==\r\n--part--\r\n", subject: "Grüße", body: "€ price"},
		{name: "utf8", raw: "Subject: =?UTF-8?B?R3LDvMOfZQ==?=\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\nGrüße", subject: "Grüße", body: "Grüße"},
		{name: "unknown charset", raw: "Subject: unknown\r\nContent-Type: text/plain; charset=not-a-charset\r\n\r\nbody", wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var messages []DraftMessage
			err, _ := runIMAPExchange(t, func(c *IMAPClient) error { var err error; messages, err = c.ListMessages("INBOX", "ALL"); return err }, syntheticMessageReply(tc.raw))
			if tc.wantError {
				if err == nil {
					t.Fatal("unsupported charset silently accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(messages) != 1 || messages[0].Subject != tc.subject || messages[0].Body != tc.body {
				t.Fatalf("decoded message=%+v; want subject %q body %q", messages, tc.subject, tc.body)
			}
		})
	}
}

func TestMessagesExcludeAttachmentsFromBody(t *testing.T) {
	for _, attachmentHeader := range []string{
		"Content-Type: text/plain\r\nContent-Disposition: attachment; filename=notes.txt\r\n",
		"Content-Type: text/plain; name=notes.txt\r\n",
		"Content-Type: multipart/alternative; boundary=attached\r\nContent-Disposition: attachment\r\n",
	} {
		raw := "Subject: body choice\r\nContent-Type: multipart/mixed; boundary=outer\r\n\r\n--outer\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<p>Actual body</p>\r\n--outer\r\n" + attachmentHeader + "\r\nATTACHMENT CONTENT\r\n"
		if strings.Contains(attachmentHeader, "multipart/") {
			raw += "--attached\r\nContent-Type: text/plain\r\n\r\nNESTED ATTACHMENT CONTENT\r\n--attached--\r\n"
		}
		raw += "--outer--\r\n"
		t.Run(attachmentHeader, func(t *testing.T) {
			var messages []DraftMessage
			err, _ := runIMAPExchange(t, func(c *IMAPClient) error { var err error; messages, err = c.ListMessages("INBOX", "ALL"); return err }, syntheticMessageReply(raw))
			if err != nil {
				t.Fatal(err)
			}
			if len(messages) != 1 || messages[0].Body != "<p>Actual body</p>" {
				t.Fatalf("attachment replaced body: %+v", messages)
			}
		})
	}
}

func TestMessagesPreserveBodyWhitespace(t *testing.T) {
	const body = "    indented line\r\n\tsecond line  \r\n\r\n"
	for _, tc := range []struct{ name, raw string }{
		{"no content type", "Subject: whitespace\r\n\r\n" + body},
		{"plain utf8", "Subject: whitespace\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n" + body},
		{"multipart", "Subject: whitespace\r\nContent-Type: multipart/mixed; boundary=p\r\n\r\n--p\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n" + body + "\r\n--p--\r\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var messages []DraftMessage
			err, _ := runIMAPExchange(t, func(c *IMAPClient) error { var err error; messages, err = c.ListMessages("INBOX", "ALL"); return err }, syntheticMessageReply(tc.raw))
			if err != nil {
				t.Fatal(err)
			}
			if len(messages) != 1 || messages[0].Body != body {
				t.Fatalf("body whitespace changed: %+v; want %q", messages, body)
			}
		})
	}
}

func TestMessagesKeepUsableBodyWhenAlternativeCannotDecode(t *testing.T) {
	const good = "Content-Type: text/plain; charset=UTF-8\r\n\r\nusable plain body\r\n"
	const bad = "Content-Type: text/html; charset=not-a-charset\r\n\r\n<p>other body</p>\r\n"
	for _, parts := range []string{good + "--part\r\n" + bad, bad + "--part\r\n" + good} {
		raw := "Subject: alternatives\r\nContent-Type: multipart/alternative; boundary=part\r\n\r\n--part\r\n" + parts + "--part--\r\n"
		var messages []DraftMessage
		err, _ := runIMAPExchange(t, func(c *IMAPClient) error { var err error; messages, err = c.ListMessages("INBOX", "ALL"); return err }, syntheticMessageReply(raw))
		if err != nil {
			t.Fatalf("usable plain body hidden by unsupported alternative: %v", err)
		}
		if len(messages) != 1 || messages[0].Body != "usable plain body" {
			t.Fatalf("incorrect body selection: %+v", messages)
		}
	}
}
