package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"protonmailcli/internal/model"
)

func runFilterByID(args []string, st *model.State) (any, bool, error) {
	leaf := newLeafCommand(args)
	if err := leaf.validateArguments(); err != nil {
		return nil, false, err
	}
	return leaf.route().filter(globalOptions{}, st)
}

func TestFilterCommands(t *testing.T) {
	st := &model.State{
		Filters: map[string]model.Filter{"f": {ID: "f", Contains: "Due now", AddTag: "paid"}},
		Messages: map[string]model.Message{
			"a": {Subject: "DUE", Body: "now!", Tags: []string{"Paid"}},
			"b": {Body: "due NOW", Tags: []string{"paid"}},
			"c": {Subject: "Due now"},
			"d": {Subject: "due", Body: " later"},
		},
	}
	for _, tc := range []struct {
		mode    string
		changes int
	}{{"test", 0}, {"apply", 2}, {"apply", 0}} {
		got, dirty, err := runFilterByID([]string{"filter", tc.mode, "--filter-id", "f"}, st)
		want := filterApplyResponse{FilterID: "f", Mode: tc.mode, Matched: 3, Changed: tc.changes}
		if err != nil || got != want || dirty != (tc.changes > 0) {
			t.Fatalf("%s: %v, %v, %v; want %+v", tc.mode, got, dirty, err, want)
		}
		tags := map[string][]string{"a": {"Paid"}, "b": {"paid"}, "c": nil, "d": nil}
		if tc.mode == "apply" {
			tags["a"] = []string{"Paid", "paid"}
			tags["c"] = []string{"paid"}
		}
		for id, want := range tags {
			if got := st.Messages[id].Tags; !reflect.DeepEqual(got, want) {
				t.Fatalf("%s %s tags %v, want %v", tc.mode, id, got, want)
			}
		}
	}
}

func BenchmarkFilterCommand(b *testing.B) {
	for _, tc := range []struct {
		name       string
		size, hits int
		load       bool
	}{
		{"small", 1, 100, false},
		{"subject", 32, 100, false},
		{"mixed", 32, 90, false},
		{"miss", 32, 0, false},
		{"body", 32, 0, false},
		{"decode", 32, 100, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			st := model.State{Messages: map[string]model.Message{}, Filters: map[string]model.Filter{"f": {ID: "f", Contains: "Invoice"}}}
			for j := 0; j < 100; j++ {
				sub := "Weekly report"
				if j < tc.hits {
					sub = "Your INVOICE is ready"
				}
				body := fmt.Sprintf("%02d", j) + strings.Repeat("Details and due dates are here. ", tc.size*32)
				if tc.name == "body" {
					body = "Invoice " + body
				}
				st.Messages[fmt.Sprint(j)] = model.Message{Subject: sub, Body: body}
			}
			data, err := json.Marshal(st)
			if err != nil {
				b.Fatal(err)
			}
			args := []string{"filter", "test", "--filter-id", "f"}
			var result any
			b.ReportAllocs()
			for b.Loop() {
				if tc.load {
					st = model.State{}
					if err := json.Unmarshal(data, &st); err != nil {
						b.Fatal(err)
					}
				}
				result, _, err = runFilterByID(args, &st)
				if err != nil {
					b.Fatal(err)
				}
			}
			want := tc.hits
			if tc.name == "body" {
				want = 100
			}
			if result.(filterApplyResponse).Matched != want {
				b.Fatal(result)
			}
		})
	}
}

func FuzzFilterMatch(f *testing.F) {
	for _, s := range [][3]string{
		{"", "", ""}, {"", "", " "}, {"a", "b", "ab"}, {"a ", " b", "a   b"},
		{"ΑΒΓ", "ΔΕ", "γ δ"}, {"İK", "Σ", "ik σ"}, {"ς", "", "Σ"},
		{"aababab", "ababac", "ababac"}, {"aa aa", "aa ab", "aa aa ab"},
		{"\xff", "\x80", "� �"}, {"hello", "world", " WORLD"},
	} {
		f.Add(s[0], s[1], s[2])
	}
	f.Fuzz(func(t *testing.T, subject, body, query string) {
		want := strings.Contains(strings.ToLower(subject+" "+body), strings.ToLower(query))
		if got := compilePattern(query).matches(subject, body); got != want {
			t.Fatalf("match = %t, want %t", got, want)
		}
	})
}
