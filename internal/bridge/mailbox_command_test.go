package bridge

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
)

func TestMailboxCommandsAlwaysSend(t *testing.T) {
	var wire bytes.Buffer
	replies := "A0000 OK done\r\nA0001 NO denied\r\nA0002 OK done\r\nA0003 OK done\r\nA0004 OK done\r\nA0005 OK done\r\n"
	c := IMAPClient{r: bufio.NewReader(strings.NewReader(replies)), w: bufio.NewWriter(&wire)}
	const folder = " A\\B\"C "
	for i, step := range []struct {
		send          func(string) error
		name, failure string
	}{
		{c.examineMailbox, folder, ""},
		{c.examineMailbox, folder, "denied"},
		{c.selectMailbox, folder, ""},
		{c.selectMailbox, "bad\r\n", "invalid mailbox"},
		{c.examineMailbox, folder, ""},
		{c.selectMailbox, folder, ""},
		{c.examineMailbox, " a\\B\"C ", ""},
	} {
		err := step.send(step.name)
		if (step.failure == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), step.failure) {
			t.Fatalf("step %d: %v, want %q", i, err, step.failure)
		}
	}
	const quoted = `" A\\B\"C "`
	want := "A0000 EXAMINE " + quoted + "\r\nA0001 EXAMINE " + quoted + "\r\nA0002 SELECT " + quoted + "\r\nA0003 EXAMINE " + quoted + "\r\nA0004 SELECT " + quoted + "\r\nA0005 EXAMINE " + `" a\\B\"C "` + "\r\n"
	if wire.String() != want {
		t.Fatalf("got %q, want %q", wire.String(), want)
	}
}

func FuzzMailboxCommands(f *testing.F) {
	f.Add("INBOX", "A\\B\"C")
	f.Add("", "\r\n")
	f.Add(" Φάκελος ", "\x7f")
	f.Fuzz(func(t *testing.T, a, b string) {
		var c IMAPClient
		for _, m := range []string{a, a, b, b, a} {
			for _, write := range []bool{false, true} {
				got, err := c.prepareMailboxCommand(m, write)
				if validateIMAPString(m) != nil {
					if err == nil || got != "" {
						t.Fatalf("accepted invalid mailbox %q", m)
					}
					continue
				}
				verb := "EXAMINE"
				if write {
					verb = "SELECT"
				}
				quoted := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(m)
				want := fmt.Sprintf(`%s "%s"`, verb, quoted)
				if got != want || err != nil {
					t.Fatalf("got %q, %v, want %q", got, err, want)
				}
			}
		}
	})
}

func BenchmarkMailboxCommands(b *testing.B) {
	for _, tc := range []struct {
		name              string
		boxes             []string
		send, write, cold bool
	}{
		{"inbox", []string{"INBOX"}, false, false, false},
		{"drafts", []string{"Drafts"}, false, true, false},
		{"custom", []string{"A\\B\"C"}, false, false, false},
		{"alternate", []string{"INBOX", "Drafts"}, false, false, false},
		{"cold", []string{"INBOX"}, false, false, true},
		{"wire", []string{"INBOX"}, true, false, false},
		{"wireCold", []string{"INBOX"}, true, false, true},
		{"wireAlt", []string{"INBOX", "Drafts"}, true, false, false},
		{"wireSelect", []string{"Drafts"}, true, true, false},
	} {
		b.Run(tc.name, func(b *testing.B) {
			var reader strings.Reader
			client := IMAPClient{r: bufio.NewReader(&reader), w: bufio.NewWriter(io.Discard)}
			var err error
			var command string
			i := 0
			b.ReportAllocs()
			for b.Loop() {
				m := tc.boxes[i]
				i++
				if i == len(tc.boxes) {
					i = 0
				}
				if tc.cold {
					client.mailboxCommands = mailboxCommands{}
				}
				if tc.send {
					reader.Reset("A0000 OK done\r\n")
					client.r.Reset(&reader)
					client.tag = 0
					if tc.write {
						err = client.selectMailbox(m)
					} else {
						err = client.examineMailbox(m)
					}
				} else {
					command, err = client.prepareMailboxCommand(m, tc.write)
				}
				if err != nil {
					b.Fatal(err)
				}
			}
			if !tc.send && command == "" {
				b.Fatal("empty command")
			}
		})
	}
}
