package mailview

import (
	"flag"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRollupOrdering(t *testing.T) {
	for _, order := range []string{"asc:first", "desc:last"} {
		fs := flag.NewFlagSet("report", flag.ContinueOnError)
		opts := Bind(fs, Scope{Local: true})
		if err := fs.Parse([]string{"--report", "subject", "--group-fields", "first,last,line-unchecked,urls", "--group-order", order}); err != nil {
			t.Fatal(err)
		}
		p, err := opts.Compile(fs)
		if err != nil {
			t.Fatal(err)
		}
		now := time.Unix(1, 0)
		result := p.Run([]Record{{Subject: "x", Body: "https://site.invalid\n- [ ] pending", Date: now}, {Subject: "a"}, {Subject: "z", Date: now}}, "")
		groups := result["groups"].([]map[string]any)
		if groups[0]["key"] != "x" || groups[1]["key"] != "z" || groups[2]["key"] != "a" || groups[1]["urls"] != int64(0) || groups[2]["line-unchecked"] != int64(0) {
			t.Fatal(result)
		}
	}
}

func TestRollupKeys(t *testing.T) {
	for _, tc := range []struct {
		report, body string
		want         []string
	}{
		{"url-key", "https://a/?a:b=1&bad%FF=2", []string{"a:b"}},
		{"url-host", "https://ΟΣ.example/ https://ος.example/", []string{"οσ.example"}},
		{"url-host", "https://bad\xff.invalid/a", nil},
		{"url-origin", "https://bad\xff.invalid:443/a", nil},
		{"url-host-count", "https://bad\xff.invalid/a https://good.invalid/b", []string{"1"}},
		{"url-host", "https://valid.invalid/bad\xff", []string{"valid.invalid"}},
		{"url-extension", "https://a/bad\xff.PDF", []string{"pdf"}},
		{"url-extension", "https://a/good.p\xff", nil},
		{"url-extension", "https://a/.hidden https://a/none", nil},
		{"url-filename", "https://example.invalid/abc\xff", nil},
		{"url-section", "https://example.invalid/abc\xff/ok", nil},
		{"line-repeat", "same\nx\nsame", []string{"separated"}},
		{"task-status", "", []string{"none"}},
		{"code-fence", "~~~\n\x60\x60\x60", []string{"backtick", "tilde"}},
	} {
		got := slices.Sorted(maps.Keys(compileBodyReport(tc.report, nil).keys(&Record{Body: tc.body}, nil)))
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s got %v want %v", tc.report, got, tc.want)
		}
	}
}

func TestRollupColumns(t *testing.T) {
	fields := bodyColumns()
	b := compileBodyReport("tag", fields)
	if len(b.lineTests)+len(b.urlTests)+len(b.columns) != len(fields) {
		t.Fatal("unbound report field")
	}
	for _, key := range strings.Fields(lineTotals + " bullet") {
		if lineMarkers[key] == nil {
			t.Fatal(key)
		}
	}
}
