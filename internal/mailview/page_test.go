package mailview

import (
	"flag"
	"strings"
	"testing"
)

func TestLimitsAndStableTies(t *testing.T) {
	for _, local := range []bool{false, true} {
		fs := flag.NewFlagSet("", flag.ContinueOnError)
		opts := Bind(fs, Scope{Local: local})
		if err := fs.Parse([]string{"--view", "ids", "--sort", "subject"}); err != nil {
			t.Fatal(err)
		}
		p, err := opts.Compile(fs)
		if err != nil {
			t.Fatal(err)
		}
		items := make([]Record, 60)
		items[1] = Record{ID: "last", UID: "9"}
		items[2] = Record{ID: "first", UID: "20"}
		data := p.Run(items, "")
		if data["total"] != 60 {
			t.Fatal(data)
		}
		if local {
			if data["count"] != 60 || data["nextCursor"] != nil {
				t.Fatal(data)
			}
		} else if data["count"] != 50 || data["nextCursor"] != "50" || data["ids"].([]string)[0] != "first" {
			t.Fatal(data)
		}
	}
}

func TestUnicodeSnippetAndLines(t *testing.T) {
	base := strings.Repeat("Δ", 120)
	for input, want := range map[string]string{" \n A\t B \r\n": "A B", base: base, base + "  ": base, base + "界": base + "…"} {
		if got := snippet(input); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	if n := len(lines("one\r\n\r\ntwo\n")); n != 3 {
		t.Fatal(n)
	}
}

func TestTagSortCountsDistinctKeywords(t *testing.T) {
	fs := flag.NewFlagSet("search", flag.ContinueOnError)
	opts := Bind(fs, Scope{Local: true})
	if err := fs.Parse([]string{"--sort", "tags", "--view", "ids", "--match", "min-tags=1"}); err != nil {
		t.Fatal(err)
	}
	p, err := opts.Compile(fs)
	if err != nil {
		t.Fatal(err)
	}
	items := []Record{{ID: "b", Tags: []string{"invoice", "work"}}, {ID: "a", Tags: []string{"WORK", "work", "Work"}}}
	if got := p.Run(items, "")["ids"].([]string); len(got) != 2 || got[0] != "a" {
		t.Fatal(got)
	}
}

func TestCaseFoldedTagCounts(t *testing.T) {
	for _, test := range []struct {
		args  string
		total int
	}{
		{"--match tag=ΟΣ --report tag", 1},
		{"--match min-tags=2 --report tag", 0},
	} {
		fs := flag.NewFlagSet("search", flag.ContinueOnError)
		opts := Bind(fs, Scope{Local: true})
		if err := fs.Parse(strings.Fields(test.args)); err != nil {
			t.Fatal(err)
		}
		plan, err := opts.Compile(fs)
		if err != nil {
			t.Fatal(err)
		}
		data := plan.Run([]Record{{ID: "a", Tags: []string{"ΟΣ", "ος"}}}, "")
		if data["total"] != test.total || len(data["groups"].([]group)) != test.total {
			t.Errorf("%s: %#v", test.args, data)
		}
	}
}
