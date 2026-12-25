package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"protonmailcli/internal/model"
)

func TestLocalSearch(t *testing.T) {
	to := []string{"One", "Two"}
	m := model.Message{ID: "m", Subject: "Due", Body: "now", To: to, From: "excluded", Tags: []string{"excluded"}}
	d := model.Draft{ID: "d", Subject: m.Subject, Body: m.Body, To: to, CC: []string{"excluded"}, BCC: []string{"excluded"}}
	st := &model.State{Messages: map[string]model.Message{"m": m}, Drafts: map[string]model.Draft{"d": d}}
	for _, tc := range []struct {
		query string
		hit   bool
	}{
		{"", true}, {"DUE", true}, {"e NoW oNe T", true}, {"two", true}, {"excluded", false}, {"duenow", false}, {"now  one", false},
	} {
		ms, ds := []model.Message{}, []model.Draft{}
		if tc.hit {
			ms = append(ms, m)
			ds = append(ds, d)
		}
		for action, want := range map[string]any{
			"messages": localSearchMessagesResponse{Messages: ms, Count: len(ms)},
			"drafts":   localSearchDraftsResponse{Drafts: ds, Count: len(ds)},
		} {
			got, dirty, err := runLocalSearch(action, []string{"--query", tc.query}, st)
			if err != nil || dirty || !reflect.DeepEqual(got, want) {
				t.Fatalf("%s %q: got %+v, dirty=%v, err=%v, want %+v", action, tc.query, got, dirty, err, want)
			}
		}
	}
}

func BenchmarkLocalSearch(b *testing.B) {
	for _, name := range []string{"small", "subject", "drafts", "body", "mixed", "miss", "recipient", "lowercase", "unicode", "json"} {
		b.Run(name, func(b *testing.B) {
			action := "messages"
			if name == "drafts" {
				action = name
			}
			st := model.State{Messages: map[string]model.Message{}, Drafts: map[string]model.Draft{}}
			for i := 0; i < 100; i++ {
				id := fmt.Sprint(i)
				size := 32
				if name == "small" {
					size = 1
				}
				sub := "Weekly report"
				body := id + strings.Repeat("Details and due dates are here. ", size*32)
				to := []string{"team@example.org", "accounts@example.org"}
				switch name {
				case "small", "subject", "drafts", "json":
					sub = "Your INVOICE is ready"
				case "mixed":
					if i < 90 {
						sub = "Your INVOICE is ready"
					}
				case "body":
					body = "Invoice " + body
				case "recipient":
					to[1] = "invoice@example.org"
				case "lowercase":
					sub = "weekly report"
					body = strings.ToLower(body)
				case "unicode":
					body = id + strings.Repeat("Στοιχεία λογαριασμού. ", 800)
				}
				if action == "messages" {
					st.Messages[id] = model.Message{ID: id, Subject: sub, Body: body, To: to}
				} else {
					st.Drafts[id] = model.Draft{ID: id, Subject: sub, Body: body, To: to}
				}
			}
			args := []string{"--query", "Invoice"}
			data, err := json.Marshal(st)
			if err != nil {
				b.Fatal(err)
			}
			var result any
			b.ReportAllocs()
			for b.Loop() {
				state := &st
				if name == "json" {
					state = new(model.State)
					if err := json.Unmarshal(data, state); err != nil {
						b.Fatal(err)
					}
				}
				result, _, err = runLocalSearch(action, args, state)
				if err != nil {
					b.Fatal(err)
				}
				if name == "json" {
					if _, err := json.Marshal(result); err != nil {
						b.Fatal(err)
					}
				}
			}
			want := 100
			switch name {
			case "miss", "lowercase", "unicode":
				want = 0
			case "mixed":
				want = 90
			}
			if action == "drafts" {
				if len(result.(localSearchDraftsResponse).Drafts) != want {
					b.Fatal("unexpected draft count")
				}
			} else if len(result.(localSearchMessagesResponse).Messages) != want {
				b.Fatal("unexpected message count")
			}
		})
	}
}

func FuzzLocalSearch(f *testing.F) {
	f.Add("Foo", "Bar", "One", "Two", "o bar one t")
	f.Add("Σ", "İ", "", "", "i ")
	f.Add("", "", "", "", "  ")
	f.Add("@[", "^", "_", "`", "{")
	f.Add("\xff", "\x80", "K", "Σ", "� k σ")
	f.Add("abaa", "aa", "aa", "ab", "aa aa ab")
	f.Fuzz(func(t *testing.T, subject, body, a, b, query string) {
		pattern := compilePattern(query)
		for _, to := range [][]string{nil, {a}, {a, b}} {
			want := strings.Contains(strings.ToLower(subject+" "+body+" "+strings.Join(to, " ")), strings.ToLower(query))
			if got := pattern.matchesSearch(subject, body, to); got != want {
				t.Fatalf("recipients %q: match = %v, want %v", to, got, want)
			}
		}
	})
}

func runLocalSearch(action string, args []string, st *model.State) (any, bool, error) {
	fs, opts := newLocalSearchFlags()
	if err := fs.Parse(args); err != nil {
		return nil, false, err
	}
	return localSearch(action, opts.query, st)
}
