package bridge

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"testing"
)

func TestQuotedMailboxListRow(t *testing.T) {
	var c IMAPClient
	for _, tc := range []struct{ wire, want string }{
		{"INBOX", "INBOX"},
		{"  Αρχείο/2026  ", "  Αρχείο/2026  "},
		{`A\\B\"C`, `A\B"C`},
		{`\\\"`, `\"`},
	} {
		row := "* LIST () NIL \"" + tc.wire + "\""
		got, err := c.readListedMailbox(row)
		if err != nil || got.Name != tc.want {
			t.Errorf("%q: got %q, %v, want %q", row, got.Name, err, tc.want)
		}
	}
	for _, wire := range []string{"", `bad\q`, "trailing\\", "bad\x00name", "\xff"} {
		row := "* LIST () NIL \"" + wire + "\""
		if _, err := c.readListedMailbox(row); err == nil {
			t.Errorf("accepted %q", row)
		}
	}
}

func FuzzUnescapeIMAPQuoted(f *testing.F) {
	for _, s := range []string{"INBOX", " Αρχείο ", `A\\B\"C`, `\\\"`, `bad\q`, "\xff\\", ""} {
		f.Add(s)
	}
	original := strings.NewReplacer(`\"`, "\"", `\\`, `\`)
	f.Fuzz(func(t *testing.T, s string) {
		if got, want := unescapeIMAPQuoted(s), original.Replace(s); got != want {
			t.Fatalf("%q: got %q, want %q", s, got, want)
		}
	})
}

func BenchmarkMailboxDecoding(b *testing.B) {
	for _, tc := range []struct{ name, s string }{
		{"inbox", "INBOX"},
		{"drafts", "Drafts"},
		{"folder", "Projects/Invoices 2026"},
		{"path56", "Projects/Finance/Accounts Payable/Invoices/2026/December"},
		{"unicode", "Αρχείο"},
		{"escaped", `Project \"Alpha\"`},
		{"slash", `files\\docs`},
	} {
		b.Run(tc.name, func(b *testing.B) {
			want := strings.NewReplacer(`\"`, "\"", `\\`, `\`).Replace(tc.s)
			var out string
			b.ReportAllocs()
			for b.Loop() {
				out = unescapeIMAPQuoted(tc.s)
			}
			if out != want {
				b.Fatal(out)
			}
		})
	}
	b.Run("row", func(b *testing.B) {
		c := &IMAPClient{}
		b.ReportAllocs()
		for b.Loop() {
			m, err := c.readListedMailbox("* LIST (\\HasNoChildren) \"/\" \"INBOX\"")
			if err != nil || m.Name != "INBOX" {
				b.Fatal(m, err)
			}
		}
	})
	b.Run("list100", func(b *testing.B) {
		var s strings.Builder
		for i := 0; i < 100; i++ {
			fmt.Fprintf(&s, "* LIST (\\HasNoChildren) \"/\" \"Projects/Folder %03d\"\r\n", i)
		}
		wire := s.String() + "A0000 OK done\r\n"
		b.ReportAllocs()
		for b.Loop() {
			c := &IMAPClient{r: bufio.NewReader(strings.NewReader(wire)), w: bufio.NewWriter(io.Discard)}
			m, err := c.ListMailboxes()
			if err != nil || len(m) != 100 {
				b.Fatal(len(m), err)
			}
		}
	})
}
