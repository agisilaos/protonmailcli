package bridge

import (
	"strings"
	"testing"
	"time"
)

func TestOutgoingMessageBytes(t *testing.T) {
	in := SendInput{
		From: "sender@example.invalid", To: []string{"a@example.invalid", "b@example.invalid"},
		Subject: `Re: "α" \ 50%`, Body: ".first\r\n..second\nlast\xff",
		ExtraHeaders: map[string]string{"X-Token": `a\"b`, "References": "<p> <q>", "In-Reply-To": "<q>"},
	}
	const start = "From: sender@example.invalid\r\nTo: a@example.invalid, b@example.invalid\r\nSubject: " + `Re: "α" \ 50%` + "\r\n"
	const end = "MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n" +
		"In-Reply-To: <q>\r\nReferences: <p> <q>\r\nX-Token: " + `a\"b` + "\r\n\r\n"
	want := start + end + in.Body
	if got := buildOutgoingMessage(in, ""); got != want {
		t.Fatalf("SMTP bytes: %q, want %q", got, want)
	}
	before := time.Now().UTC().Truncate(time.Second)
	got := BuildRawMessageWithHeaders(in.From, in.To, in.Subject, in.Body, in.ExtraHeaders)
	after := time.Now().UTC()
	date, _, _ := strings.Cut(strings.TrimPrefix(got, start+"Date: "), "\r\n")
	stamp, err := time.Parse(time.RFC1123Z, date)
	if err != nil || stamp.Before(before) || stamp.After(after) || date != stamp.UTC().Format(time.RFC1123Z) || got != start+"Date: "+date+"\r\n"+end+in.Body {
		t.Fatalf("IMAP bytes: %q", got)
	}
	cfg, received := smtpTestServer(t, "221 bye", "250 accepted")
	if err := Send(cfg, in); err != nil {
		t.Fatal(err)
	}
	if wire := (<-received).raw; wire != strings.ReplaceAll(want, "\r\n", "\n")+"\n" {
		t.Fatalf("SMTP DATA: %q", wire)
	}
}

func TestOutgoingCallerDate(t *testing.T) {
	in := SendInput{ExtraHeaders: map[string]string{"Date": "caller date"}}
	const suffix = "Content-Type: text/plain; charset=UTF-8\r\nDate: caller date\r\n\r\n"
	smtp := buildOutgoingMessage(in, "")
	imap := BuildRawMessageWithHeaders("", nil, "", "", in.ExtraHeaders)
	if !strings.HasSuffix(smtp, suffix) || strings.Count(smtp, "Date: ") != 1 || !strings.HasSuffix(imap, suffix) || strings.Count(imap, "Date: ") != 2 {
		t.Fatalf("SMTP %q IMAP %q", smtp, imap)
	}
}

func BenchmarkOutgoingMessage(b *testing.B) {
	for _, tc := range []struct {
		name   string
		size   int
		thread bool
	}{
		{"plain", 128, false}, {"thread", 8192, true}, {"large", 512 * 1024, true},
	} {
		in := SendInput{From: "from@example.invalid", To: []string{"to@example.invalid"}, Subject: "Notice", Body: strings.Repeat("x", tc.size)}
		if tc.thread {
			in.To = append(in.To, "other@example.invalid")
			in.ExtraHeaders = map[string]string{"References": "<a> <b>", "In-Reply-To": "<b>"}
		}
		for _, protocol := range []string{"imap", "smtp"} {
			b.Run(protocol+"/"+tc.name, func(b *testing.B) {
				var raw string
				b.ReportAllocs()
				for b.Loop() {
					if protocol == "imap" {
						raw = BuildRawMessageWithHeaders(in.From, in.To, in.Subject, in.Body, in.ExtraHeaders)
					} else {
						raw = buildOutgoingMessage(in, "")
					}
				}
				if !strings.HasSuffix(raw, "\r\n\r\n"+in.Body) {
					b.Fatal("body changed")
				}
			})
		}
	}
}
