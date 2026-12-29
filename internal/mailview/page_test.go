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
