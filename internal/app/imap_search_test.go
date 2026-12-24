package app

import (
	"strings"
	"testing"
)

func TestBuildIMAPCriteriaDatesAndFields(t *testing.T) {
	criteria, err := buildIMAPCriteria("invoice", "billing subject", "billing@example.com", "me@example.com", "finance", true, "120", "2026-01-01", "2026-02-01")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{"TEXT \"invoice\"", "SUBJECT \"billing subject\"", "FROM \"billing@example.com\"", "TO \"me@example.com\"", "KEYWORD finance", "UNSEEN", "UID 120:*", "SINCE 01-Jan-2026", "BEFORE 01-Feb-2026"} {
		if !strings.Contains(criteria, want) {
			t.Fatalf("criteria missing %q: %s", want, criteria)
		}
	}
}

func TestBuildIMAPCriteriaInvalidDate(t *testing.T) {
	_, err := buildIMAPCriteria("", "", "", "", "", false, "", "2026-99-99", "")
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestBuildIMAPCriteriaInvalidSinceID(t *testing.T) {
	_, err := buildIMAPCriteria("", "", "", "", "", false, "abc", "", "")
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestIMAPCriteriaWireFormat(t *testing.T) {
	got, err := buildIMAPCriteria(`  a "quote" `, `A\B`, "  Αρχείο\u00a0", `a\"b`, " work ", true, " +0012 ", "2026-01-02T23:59:00-05:00", " 2026-02-01 ")
	const want = `TEXT "a \"quote\"" SUBJECT "A\\B" FROM "Αρχείο" TO "a\\\"b" KEYWORD work UNSEEN UID 12:* SINCE 02-Jan-2026 BEFORE 01-Feb-2026`
	if err != nil || got != want {
		t.Fatalf("got %q, %v, want %q", got, err, want)
	}
	got, err = buildIMAPCriteria(" ", "\u00a0", "", "", " ", false, " ", " ", " ")
	if err != nil || got != "ALL" {
		t.Fatalf("empty search: %q, %v", got, err)
	}
}

func TestIMAPCriteriaErrorOrder(t *testing.T) {
	const control = "search fields must not contain control characters"
	for _, tc := range []struct{ tag, uid, after, before, want string }{
		{"bad tag", "0", "bad", "\r", control},
		{"bad tag", "0", "bad", "bad", "invalid IMAP keyword: expected an IMAP atom"},
		{"", " 0 ", "bad", "bad", `invalid since-id " 0 " (expected positive integer)`},
		{"", "", " bad ", "later", `invalid date "bad" (expected YYYY-MM-DD or RFC3339)`},
		{"", "", "", "later", `invalid date "later" (expected YYYY-MM-DD or RFC3339)`},
	} {
		got, err := buildIMAPCriteria("text", "", "", "", tc.tag, false, tc.uid, tc.after, tc.before)
		if got != "" || err == nil || err.Error() != tc.want {
			t.Errorf("%+v: got %q, %v", tc, got, err)
		}
	}
	for i := range 8 {
		for _, c := range []string{"\x00", "\t", "\n", "\r", "\x1f", "\x7f"} {
			var fields [8]string
			fields[i] = "value" + c
			got, err := buildIMAPCriteria(fields[0], fields[1], fields[2], fields[3], fields[4], false, fields[5], fields[6], fields[7])
			if got != "" || err == nil || err.Error() != control {
				t.Errorf("field %d control %q: got %q, %v", i, c, got, err)
			}
		}
	}
}

func FuzzEscapeSearch(f *testing.F) {
	for _, s := range []string{"", "  ordinary ", `a\"b`, `\\`, "\u00a0雪\u00a0", "\xff\x00"} {
		f.Add(s)
	}
	original := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	f.Fuzz(func(t *testing.T, s string) {
		if got, want := escapeSearch(s), original.Replace(strings.TrimSpace(s)); got != want {
			t.Fatalf("%q: got %q, want %q", s, got, want)
		}
	})
}

func BenchmarkIMAPCriteria(b *testing.B) {
	for _, tc := range []struct {
		name, query, subject, from, to, tag string
		unread                              bool
		uid, after, before, want            string
	}{
		{name: "empty", want: "ALL"},
		{name: "plain", query: " invoice ", want: `TEXT "invoice"`},
		{name: "four", query: "invoice", subject: "account", from: "me@example.invalid", to: "test@example.invalid", want: `TEXT "invoice" SUBJECT "account" FROM "me@example.invalid" TO "test@example.invalid"`},
		{name: "escaped", query: ` "A"\B `, want: `TEXT "\"A\"\\B"`},
		{name: "allFilters", query: "invoice", subject: "account", from: "a", to: "b", tag: "work", unread: true, uid: "120", after: "2026-01-01", before: "2026-02-01", want: `TEXT "invoice" SUBJECT "account" FROM "a" TO "b" KEYWORD work UNSEEN UID 120:* SINCE 01-Jan-2026 BEFORE 01-Feb-2026`},
		{name: "long", query: strings.Repeat("x", 8192), want: `TEXT "` + strings.Repeat("x", 8192) + `"`},
	} {
		b.Run(tc.name, func(b *testing.B) {
			var got string
			var err error
			b.ReportAllocs()
			for b.Loop() {
				got, err = buildIMAPCriteria(tc.query, tc.subject, tc.from, tc.to, tc.tag, tc.unread, tc.uid, tc.after, tc.before)
				if err != nil {
					b.Fatal(err)
				}
			}
			if got != tc.want {
				b.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
