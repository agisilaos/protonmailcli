package app

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"protonmailcli/internal/bridge"
)

func TestThreadHeaders(t *testing.T) {
	inReplyTo, refs := threadHeaders("<orig@example.com>", "<a@example.com> <b@example.com>")
	if inReplyTo != "<orig@example.com>" {
		t.Fatalf("unexpected inReplyTo: %q", inReplyTo)
	}
	if len(refs) != 3 {
		t.Fatalf("unexpected refs: %#v", refs)
	}
	if refs[2] != "<orig@example.com>" {
		t.Fatalf("expected original id at end: %#v", refs)
	}
}

func TestIMAPFollowUpRecipientsSentMessage(t *testing.T) {
	recipients := imapFollowUpRecipients("Me <me@example.com>", []string{"a@example.com"}, "me@example.com")
	if len(recipients) != 1 || recipients[0] != "a@example.com" {
		t.Fatalf("unexpected recipients: %#v", recipients)
	}
}

func TestIMAPFollowUpRecipientsInboxMessage(t *testing.T) {
	recipients := imapFollowUpRecipients("Alice <alice@example.com>", []string{"me@example.com"}, "me@example.com")
	if len(recipients) != 1 || recipients[0] != "alice@example.com" {
		t.Fatalf("unexpected recipients: %#v", recipients)
	}
}

func BenchmarkFollowUpHeaders(b *testing.B) {
	for _, tc := range []struct {
		name            string
		n, unique, size int
		stage           string
	}{
		{"prefix80", 0, 1, 80, "subject"},
		{"prefix512", 0, 1, 512, "subject"},
		{"prefix4K", 0, 1, 4096, "subject"},
		{"new4K", 0, 1, 4096, "subject"},
		{"reply8", 8, 8, 80, "full"},
		{"reply512", 8, 8, 512, "full"},
		{"reply4K", 8, 8, 4096, "full"},
		{"refs20", 20, 20, 80, "refs"},
		{"refs1000", 1000, 1000, 80, "refs"},
		{"refs10000", 10000, 10000, 80, "refs"},
		{"refs25000", 25000, 25000, 80, "refs"},
		{"repeat", 10000, 10, 80, "refs"},
		{"reply25000", 25000, 25000, 80, "full"},
	} {
		var builder strings.Builder
		for i := 0; i < tc.n; i++ {
			fmt.Fprintf(&builder, "<thread-%08d@example.org> ", i%tc.unique)
		}
		r := builder.String()
		s := "Re: " + strings.Repeat("Quarterly report ", tc.size/17)
		if tc.name == "new4K" {
			s = s[4:]
		}
		id := "<parent@example.org>"
		to := []string{"team@example.org"}
		b.Run(tc.name, func(b *testing.B) {
			var sub, reply string
			var refs []string
			b.ReportAllocs()
			for b.Loop() {
				if tc.stage != "refs" {
					sub = followUpSubject("", s)
				}
				if tc.stage != "subject" {
					reply, refs = threadHeaders(id, r)
				}
				if tc.stage == "full" {
					if err := bridge.ValidateMessageHeaders("me@example.org", to, sub, map[string]string{"In-Reply-To": reply, "References": strings.Join(refs, " ")}); err != nil {
						b.Fatal(err)
					}
				}
			}

			if tc.stage != "subject" && (reply != id || len(refs) != tc.unique+1 || refs[len(refs)-1] != id) {
				b.Fatal("unexpected references")
			}
			if tc.stage != "refs" && !strings.HasPrefix(sub, "Re: ") {
				b.Fatal("missing reply prefix")
			}
		})
	}
}

func TestThreadHeaderOrder(t *testing.T) {
	for _, n := range []int{0, 1, 23, 24, 25, 1000} {
		var tokens, want []string
		for i := 0; i < n; i++ {
			raw := fmt.Sprintf("id%d@example.org", i)
			tokens = append(tokens, raw, "<"+raw+">")
			want = append(want, "<"+raw+">")
		}
		for _, parent := range []string{"id0@example.org", "new@example.org"} {
			id, refs := threadHeaders(" "+parent+" ", strings.Join(tokens, "\t\u2003"))
			expected := slices.Clone(want)
			if n == 0 || parent == "new@example.org" {
				expected = append(expected, "<"+parent+">")
			}
			if id != "<"+parent+">" || !slices.Equal(refs, expected) {
				t.Fatalf("incorrect parent or reference order at %d IDs for %s", n, parent)
			}
		}
	}
}

func FuzzFollowUpHeaders(f *testing.F) {
	f.Add("", " RE: hi ", "orig", " <a> b a ")
	f.Add("", "re:", " <x> ", strings.Repeat("a b <a>\t", 15))
	f.Add(" override ", "", " ", "a b")
	f.Add("", "rE: κόσμος", "A", "a b c d e f g h i j k l m n o p q r s t u v w x y z A <a> B")
	f.Fuzz(func(t *testing.T, override, original, messageID, references string) {
		if len(references) > 6000 {
			return
		}
		subject := strings.TrimSpace(original)
		switch {
		case strings.TrimSpace(override) != "":
			subject = strings.TrimSpace(override)
		case subject == "":
			subject = "Re:"
		case !strings.HasPrefix(strings.ToLower(subject), "re:"):
			subject = "Re: " + subject
		}
		if got := followUpSubject(override, original); got != subject {
			t.Fatalf("subject %q, want %q", got, subject)
		}
		parent := normalizeMessageID(messageID)
		var want []string
		if parent != "" {
			for _, part := range append(strings.Fields(references), parent) {
				id := normalizeMessageID(part)
				if id != "" && !slices.Contains(want, id) {
					want = append(want, id)
				}
			}
		}
		got, refs := threadHeaders(messageID, references)
		if got != parent || !reflect.DeepEqual(refs, want) {
			t.Fatalf("got %q %q, want %q %q", got, refs, parent, want)
		}
	})
}
