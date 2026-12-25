package bridge

import (
	"bufio"
	"io"
	"strings"
	"testing"
)

func TestSearchCriteriaValidation(t *testing.T) {
	for _, tc := range []struct{ criteria, want string }{
		{"   ", "empty search criteria"},
		{`  all  Unseen  TEXT "" SUBJECT "a\\" FROM "a\"b" TO "φ" HEADER X-ID "v" KEYWORD blue UID 4294967295:* SINCE 01-Jan-2025 BEFORE 31-Dec-2025  `, ""},
		{strings.Repeat("ALL ", 100), ""},
		{`"ALL"`, "invalid search key"},
		{`KEYWORD "bad"`, "search keyword must be an atom"},
		{"KEYWORD %", "invalid IMAP keyword: expected an IMAP atom"},
		{"TEXT hello", "search text must be quoted"},
		{"HEADER bad%", "invalid search header name"},
		{"HEADER X-ID", "search header text must be quoted"},
		{"UID", "invalid UID search"},
		{"UID 0:*", `invalid UID "0": expected one positive 32-bit integer`},
		{"SINCE 31-Feb-2025", "invalid search date"},
		{"unknown UID 0", `unsupported search key "unknown"`},
		{`unknown TEXT "oops\q"`, "invalid quoted search escape"},
		{`UID 0 TEXT "oops`, "invalid quoted search string"},
		{`TEXT "a"b`, "invalid quoted search string"},
		{`TEXT "a\`, "invalid quoted search escape"},
		{"unknown {4}", "invalid search token"},
		{"unknown {4}\r", "invalid search criteria: control characters are not allowed"},
	} {
		err := validateSearchCriteria(tc.criteria)
		if (err == nil) != (tc.want == "") || err != nil && err.Error() != tc.want {
			t.Errorf("%q: got %v, want %q", tc.criteria, err, tc.want)
		}
	}
}

func TestSearchCommandOrder(t *testing.T) {
	const criteria = `sUbJeCt  "a\"b\\c" UID 41:*`
	for _, method := range []string{"SearchUIDs", "ListMessages"} {
		t.Run(method, func(t *testing.T) {
			run := func(mailbox, query string) func(*IMAPClient) error {
				return func(c *IMAPClient) error {
					if method == "SearchUIDs" {
						_, err := c.SearchUIDs(mailbox, query)
						return err
					}
					_, err := c.ListMessages(mailbox, query)
					return err
				}
			}
			err, sent := runIMAPExchange(t, run("bad\n", "TEXT"), nil)
			if err == nil || err.Error() != "search text must be quoted" || len(sent) != 0 {
				t.Fatalf("invalid criteria: %v %q", err, sent)
			}
			err, sent = runIMAPExchange(t, run("INBOX", criteria), func(tag, cmd string) string { return tag + " NO denied\r\n" })
			if err == nil || err.Error() != "imap command failed: A0001 NO denied" || len(sent) != 1 || sent[0] != `A0001 EXAMINE "INBOX"` {
				t.Fatalf("denied mailbox: %v %q", err, sent)
			}
			err, sent = runIMAPExchange(t, run("INBOX", criteria), nil)
			if err != nil || len(sent) != 2 || sent[0] != `A0001 EXAMINE "INBOX"` || sent[1] != "A0002 UID SEARCH "+criteria {
				t.Fatalf("valid search: %v %q", err, sent)
			}
		})
	}
}

func BenchmarkBridgeSearch(b *testing.B) {
	for _, tc := range []struct{ name, criteria string }{
		{"all", "ALL"},
		{"combined", `UNSEEN FROM "alice@example.invalid" SUBJECT "a\"b" KEYWORD blue UID 10:* SINCE 01-Jan-2025`},
		{"escaped", `TEXT "` + strings.Repeat(`a\"b\\c`, 512) + `"`},
	} {
		b.Run("validate/"+tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := validateSearchCriteria(tc.criteria); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run("search/"+tc.name, func(b *testing.B) {
			var reader strings.Reader
			c := IMAPClient{r: bufio.NewReader(&reader), w: bufio.NewWriter(io.Discard)}
			b.ReportAllocs()
			for b.Loop() {
				reader.Reset("A0000 OK examined\r\n* SEARCH 41 42\r\nA0001 OK done\r\n")
				c.r.Reset(&reader)
				c.tag = 0
				uids, err := c.SearchUIDs("INBOX", tc.criteria)
				if err != nil || len(uids) != 2 || uids[1] != "42" {
					b.Fatalf("search: %v %v", uids, err)
				}
			}
		})
	}
}

func TestSearchCriteriaErrorOrderAcrossTokenBuffer(t *testing.T) {
	for _, count := range []int{13, 14, 15, 16, 32} {
		prefix := "UID 0 " + strings.Repeat("ALL ", count)
		for _, tc := range []struct{ suffix, want string }{
			{"UNKNOWN", `invalid UID "0": expected one positive 32-bit integer`},
			{`TEXT "bad\q"`, "invalid quoted search escape"},
			{`TEXT "bad\q" {3}`, "invalid quoted search escape"},
			{"{3}", "invalid search token"},
			{"{3}\n", "invalid search criteria: control characters are not allowed"},
		} {
			if err := validateSearchCriteria(prefix + tc.suffix); err == nil || err.Error() != tc.want {
				t.Errorf("after %d ALL keys, suffix %q: got %v, want %q", count, tc.suffix, err, tc.want)
			}
		}
	}
}

func TestSearchCriteriaZeroAllocations(t *testing.T) {
	for _, criteria := range []string{
		"ALL",
		`UNSEEN FROM "alice@example.invalid" SUBJECT "a\"b" KEYWORD blue UID 10:* SINCE 01-Jan-2025`,
		`TEXT "` + strings.Repeat(`a\"b\\c`, 512) + `"`,
		strings.Repeat("ALL ", 16),
	} {
		allocs := testing.AllocsPerRun(100, func() {
			if err := validateSearchCriteria(criteria); err != nil {
				t.Fatal(err)
			}
		})
		if allocs != 0 {
			t.Errorf("%.60q: got %v allocations, want zero", criteria, allocs)
		}
	}
}
