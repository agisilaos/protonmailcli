package mailview

import (
	"strings"
	"testing"
	"time"
)

func TestTopicAndMetrics(t *testing.T) {
	r := Record{Subject: " Re:\u00a0fw:  Topic  ", Body: "\r\n  \r\n > x\r\n>λ\n-- \r\n"}
	if got := r.topic(); got != "Topic" {
		t.Errorf("topic %q", got)
	}
	b := r.stats()
	if b.lines != 5 || b.blank != 2 || b.longest != 4 || b.quoted != 1 || b.first != "> x" || b.last != "--" || !b.signature {
		t.Fatalf("%+v", b)
	}
	r.Body = ""
	r.prepare(true)
	if *r.stats() != (bodyStats{}) {
		t.Fatal("stale body metrics")
	}
}

func TestAnalysisBoundaries(t *testing.T) {
	r := Record{Date: time.Date(2021, 1, 1, 9, 0, 0, 0, time.UTC), From: "bad", To: []string{"broken", "x@notexample.org"}}
	r.prepare(true)
	if r.calendar("iso-week") != "2020-W53" || r.calendar("quarter") != "2021-Q1" {
		t.Fatal("ISO week-year boundary")
	}
	for condition, want := range map[string]bool{"hour-range=09-10": true, "hour-range=08-09": false, "to-domain-tree=example.org": false, "all-to-domain=notexample.org": false, "named-sender": false, "from-local=bad": false, "to-local=broken": false} {
		test, err := (Scope{Local: true}).compile(condition)
		if err != nil || test(&r) != want {
			t.Errorf("%s: %v", condition, err)
		}
	}
	for n, want := range map[int]string{0: "0", 1: "1-5", 5: "1-5", 6: "6-20", 20: "6-20", 21: "21+"} {
		if band(n, 5, 20) != want {
			t.Errorf("band %d", n)
		}
	}
}

func TestQuotedBodyMarkers(t *testing.T) {
	for _, body := range []string{"> - item\n> ~~~go", "  > > * item\r\n>>\t```go", ">>+ item\n>>>~~~go"} {
		r := Record{Body: body}
		if !switches["has-list"](&r) || !switches["has-code"](&r) {
			t.Errorf("missing quoted markers in %q", body)
		}
		if r.stats().first != strings.TrimSpace(lines(body)[0]) {
			t.Errorf("changed first line in %q", body)
		}
	}
	r := Record{Body: "note > - item\ntext ~~~go\n> > >"}
	if r.stats().list || r.stats().code {
		t.Error("unexpected inline marker")
	}
}
