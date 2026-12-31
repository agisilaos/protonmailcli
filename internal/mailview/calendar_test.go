package mailview

import (
	"testing"
	"time"
)

func TestCivilBoundaries(t *testing.T) {
	for _, tc := range []struct {
		date             string
		start, end, week string
		row              int
	}{
		{"2024-02-29", "2024-01-01", "2024-03-31", "2024-W09", 5},
		{"2021-01-01", "2021-01-01", "2021-03-31", "2020-W53", 1},
		{"2024-12-30", "2024-10-01", "2024-12-31", "2025-W01", 6},
		{"2026-04-30", "2026-04-01", "2026-06-30", "2026-W18", 5},
	} {
		d, err := time.Parse(time.DateOnly, tc.date)
		if err != nil {
			t.Fatal(err)
		}
		c := civil{d}
		if c.field("quarter-start") != tc.start || c.field("quarter-end") != tc.end || c.group("iso-week") != tc.week || c.weekRow() != tc.row {
			t.Fatal(tc)
		}
	}
}
func TestCivilOffsetSeconds(t *testing.T) {
	for _, n := range []int{-16768, -30, 0, 30, 19800} {
		c := civil{time.Unix(1, 0).In(time.FixedZone("sample", n))}
		f, err := civilTest("offset", c.offsetLabel())
		if err != nil || !f(c) {
			t.Fatal(n, c.offsetLabel(), err)
		}
	}
}
