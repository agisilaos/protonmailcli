package mailview

import (
	"strings"
	"testing"
)

func TestExcerptEdges(t *testing.T) {
	if _, err := compileLine("typo=abc"); err == nil || !strings.Contains(err.Error(), "unknown") {
		t.Errorf("unknown condition: %v", err)
	}
	if len(indexBody("").offsets) != 0 {
		t.Fatal("empty body")
	}
	d := indexBody("é\r\nSubject:  \n\n")
	if len(d.offsets) != 3 || d.at(0).ending != "crlf" || d.offsets[1] != 4 || lineMarkers["label"](d.at(1)) || d.at(2).raw != "" {
		t.Fatal(d)
	}
	p, err := (excerptOptions{"match": {"question"}, "exclude": {"quoted"}, "before": {"2"}, "after": {"2"}, "unique": {"true"}, "limit": {"1"}}).compile("excerpts")
	if err != nil {
		t.Fatal(err)
	}
	r := &Record{Body: "?\n>hidden?\n?\nend\n"}
	row := p.project(r)
	if row["matches"] != 2 || row["selected"] != 2 || row["nextLineOffset"] != 1 {
		t.Fatal(row)
	}
	p.offset = 1
	if last := p.project(r)["excerpts"].([]map[string]any); len(last) != 1 || last[0]["text"] != "end" {
		t.Fatal(last)
	}
	p.offset = 2147483647
	if len(p.project(r)["excerpts"].([]map[string]any)) != 0 {
		t.Fatal("past end")
	}
}

func TestExcerptCheckboxSpacing(t *testing.T) {
	for _, s := range []string{"-  [x] Done", "+ \t[ ] Later", "*  [X]"} {
		l := indexBody(s).at(0)
		if l.item().kind != "bullet" || !strings.HasPrefix(l.item().text, "[") {
			t.Errorf("%q parsed as %+v", s, l.item())
		}
	}
}
