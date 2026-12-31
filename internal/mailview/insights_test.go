package mailview

import (
	"reflect"
	"testing"
	"time"
)

func TestLayoutBoundaries(t *testing.T) {
	for _, tc := range []struct {
		body, endings                               string
		paragraphs, depth, firstSignature, unquoted int
		trailing, todo, numbered                    bool
	}{
		{"", "none", 0, 0, 0, 0, false, false, false},
		{"-- \r\n-- \r\n", "crlf", 1, 0, 1, 2, false, false, false},
		{"> TODO: x\n>> 1. item\n", "lf", 1, 2, 0, 0, false, false, false},
		{"\n \n> > >\r\n\n * todo: ✓\n10. next\t", "mixed", 2, 1, 0, 2, true, true, true},
		{"1. \n2.\nTOdo\r", "lf", 1, 0, 0, 3, true, false, false},
	} {
		r := Record{Body: tc.body}
		got := r.layout()
		if got.endings() != tc.endings || got.paragraphs != tc.paragraphs || got.depth != tc.depth || got.signature != tc.firstSignature || got.unquoted != tc.unquoted || got.trailing != tc.trailing || got.todo != tc.todo || got.numbered != tc.numbered {
			t.Errorf("%q: %+v", tc.body, got)
		}
	}
}

func TestInsightPreparation(t *testing.T) {
	r := Record{To: []string{"invalid", "name+alias@a.invalid"}, Tags: []string{"", "A", "a"}, Body: "TODO: next"}
	r.prepare(true)
	if r.firstDomain != "" || r.audience() != "unparsed" || !r.layout().todo || !reflect.DeepEqual(r.distinctTags(), []string{"A"}) {
		t.Fatal(r)
	}
	r.Body = "done"
	r.To = []string{"name+alias@a.invalid", "Other <NAME+Alias@b.invalid>"}
	r.prepare(true)
	if r.layout().todo || r.firstDomain != "a.invalid" || !reflect.DeepEqual(r.plusLabels(), []string{"alias"}) {
		t.Fatal(r)
	}
	r.To = nil
	r.prepare(true)
	if r.firstDomain != "" || r.audience() != "none" || r.derived("minute-of-day") != nil || r.weekStart() != "" {
		t.Fatal(r)
	}
}

func TestInsightCalendar(t *testing.T) {
	r := Record{Date: time.Date(2024, 3, 1, 0, 5, 0, 0, time.FixedZone("east", 3600))}
	if !layoutTests["month-end"](&r) || r.weekStart() != "2024-02-26" || r.timeBucket("month-week") != "5" {
		t.Fatal(r.Date)
	}
	r.Date = time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
	if r.weekStart() != "2022-12-26" || r.timeBucket("hour-block") != "00-05" {
		t.Fatal(r.Date)
	}
}

func TestInsightDistinctContributions(t *testing.T) {
	var a aggregate
	for _, topic := range []string{"Re: Build", "BUILD", "Fw:", "", "Release"} {
		r := Record{Subject: topic}
		a.add("topics", contribution{key: distinctKeys["topics"](&r)}, r.Date, false)
	}
	if a.number != 2 {
		t.Fatal(a)
	}
}

func TestHierarchyIgnoresEmptySegments(t *testing.T) {
	for tag, want := range map[string]bool{"a//b": true, "/a/": false, "//": false, "//a/b/": true, "one": false} {
		if hasTagPath(tag) != want {
			t.Errorf("%q hierarchy", tag)
		}
	}
}

func TestPlusAddressMetricUsesParsedSuffix(t *testing.T) {
	for address, want := range map[string]int{
		"A+B <user@example.org":       0,
		"A+B <user@example.org>":      0,
		"user+@example.org":           0,
		"user+blue@example.org":       1,
		"user+blue@example.org (A+B)": 1,
	} {
		r := Record{To: []string{address}}
		r.prepare(true)
		if got := measures["plus-addressed"](&r); got != want {
			t.Errorf("%q got %d want %d", address, got, want)
		}
	}
}
