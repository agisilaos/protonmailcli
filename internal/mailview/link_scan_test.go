package mailview

import (
	"slices"
	"strings"
	"testing"
)

func TestWebLinkTokens(t *testing.T) {
	for _, tc := range []struct {
		text string
		want []string
	}{
		{"<a href=\"HTTPS://EXAMPLE.INVALID/a(b)\"> (http://[::1]).", []string{"HTTPS://EXAMPLE.INVALID/a(b)", "http://[::1]"}},
		{"https://me:pass@host/ http://host:65536 http://host:0 http:///no https://host/%zz http://x/?a=%xx http://x: http://[abc]/", nil},
		{"xhttps://a https://b/?next=https://c", []string{"https://b/?next=https://c"}},
		{"α\u2003https://a/b...\r\n>https://b/c", []string{"https://a/b", "https://b/c"}},
	} {
		var got []string
		scanLinks(tc.text, func(l *webLink) bool {
			got = append(got, l.raw)
			if tc.text[l.offset:l.offset+len(l.raw)] != l.raw {
				t.Fatal(l)
			}
			return false
		})
		if !slices.Equal(got, tc.want) {
			t.Errorf("%q got %v want %v", tc.text, got, tc.want)
		}
	}
}
func TestWebLinkParts(t *testing.T) {
	l := parseWebLink("https://HOST:0443/a%2Fb/c/?q=1&%71=2&flag#x+y")
	if l == nil || l.host != "host" || l.effective != 443 || !l.repeated || !l.empty || l.fragment != "x+y" || l.filename != "" || l.decoded != "/a/b/c/" || len(l.segments) != 2 {
		t.Fatal(l)
	}
}

func TestWebLinkSortedPage(t *testing.T) {
	body := strings.Repeat("https://z.invalid/ https://a.invalid/ ", 1000)
	for _, tc := range []struct {
		order    string
		position int
	}{{"host", 8}, {"-host", 7}, {"-position", 1997}} {
		p, err := (linkOptions{"limit": {"1"}, "offset": {"3"}, "sort": {tc.order}, "fields": {"position"}}).compile("links")
		if err != nil {
			t.Fatal(err)
		}
		row := p.project(&Record{Body: body})
		if row["selected"] != 2000 || row["nextLinkOffset"] != 4 || row["links"].([]map[string]any)[0]["position"] != tc.position {
			t.Fatal(row)
		}
	}
}

func TestWebLinkCaseFolding(t *testing.T) {
	l := parseWebLink("https://ΟΣ.example/file.ΟΣ")
	if l == nil || l.host != "οσ.example" || l.extension != "οσ" {
		t.Fatal(l)
	}
	for _, spec := range []string{"host=ος.example", "domain=ος.example", "host-prefix=ος", "host-contains=ς.", "origin=https://ος.example", "extension-is=ος"} {
		f, err := compileLink(spec)
		if err != nil || !f(l) {
			t.Errorf("%s failed: %v", spec, err)
		}
	}
}
