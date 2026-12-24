package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"protonmailcli/internal/bridge"
)

func TestIMAPDuplicateUIDPages(t *testing.T) {
	for _, cmd := range [][]string{{"search", "messages"}, {"search", "drafts"}, {"draft", "list"}} {
		t.Run(strings.Join(cmd, "-"), func(t *testing.T) {
			server := &workflowServer{searchUIDs: "9 2 41 9", numberFetches: true}
			args := append(imapCommandArgs(t, newWorkflowServer(t, server)), cmd...)
			// The original sort keeps these two occurrences in fetch order.
			for offset, expected := range []int{3, 1, 4, 2} {
				code, out := runWorkflow(t, append(args, "--cursor", strconv.Itoa(offset), "--limit", "1"), "")
				var reply struct {
					Data struct {
						Messages     []messageRecord
						Drafts       []draftRecord
						Count, Total int
						NextCursor   string
					}
				}
				if err := json.Unmarshal([]byte(out), &reply); err != nil || code != 0 {
					t.Fatalf("exit %d: %s (%v)", code, out, err)
				}
				data := reply.Data
				next := strconv.Itoa(offset + 1)
				if offset == 3 {
					next = ""
				}
				if data.Total != 4 || data.Count != 1 || data.NextCursor != next {
					t.Fatal(out)
				}
				subject := fmt.Sprint("row ", expected)
				if cmd[1] == "messages" {
					if len(data.Messages) != 1 || data.Messages[0].Subject != subject || data.Messages[0].Body != "" {
						t.Fatal(out)
					}
				} else {
					body := ""
					if cmd[0] == "draft" {
						body = fmt.Sprint("body ", expected)
					}
					if len(data.Drafts) != 1 || data.Drafts[0].Subject != subject || data.Drafts[0].Body != body {
						t.Fatal(out)
					}
				}
			}
		})
	}
}

func pageFixture(n int) []bridge.DraftMessage {
	items := make([]bridge.DraftMessage, n)
	for i := range items {
		items[i] = bridge.DraftMessage{UID: strconv.Itoa(1 + 3*i), Mailbox: "Drafts", Subject: fmt.Sprint("Subject ", i), From: "me@example.org", Body: "Test draft", Date: time.Unix(int64(i), 0)}
	}
	return items
}

func FuzzIMAPPage(f *testing.F) {
	f.Add([]byte{1, 2, 2, 3}, "2", "1", 1)
	f.Add([]byte{1, 2, 3}, "4", "", 0)
	f.Add([]byte{1, 1, 1, 1}, "", "2", 2)
	f.Add([]byte{2, 3, 4}, "", "9223372036854775807", 500)
	f.Add([]byte("abcddefghijklmnopqrstuvwxxyzz"), "", "1", 500)
	f.Fuzz(func(t *testing.T, keys []byte, since, cursor string, limit int) {
		if len(keys) > 1024 {
			return
		}
		keys = slices.Sorted(slices.Values(keys))
		items := pageFixture(len(keys))
		for i, k := range keys {
			items[i].UID = strconv.Itoa(int(k) + 1)
		}
		// Independent reference for the former filter, descending sort and slice.
		var eligible []bridge.DraftMessage
		for _, m := range items {
			if uidAsInt(m.UID) >= uidAsInt(since) {
				eligible = append(eligible, m)
			}
		}
		sort.Slice(eligible, func(i, j int) bool { return uidAsInt(eligible[i].UID) > uidAsInt(eligible[j].UID) })
		start, size := parsePage(cursor, limit)
		start = min(start, len(eligible))
		end := min(start+size, len(eligible))
		want := append([]bridge.DraftMessage{}, eligible[start:end]...)
		wantNext := ""
		if end < len(eligible) {
			wantNext = strconv.Itoa(end)
		}
		got, total, next := imapPage(items, since, cursor, limit, func(m *bridge.DraftMessage) bridge.DraftMessage { return *m })
		if total != len(eligible) || next != wantNext || !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v total %d next %q, want %v total %d next %q", got, total, next, want, len(eligible), wantNext)
		}
	})
}

func TestIMAPPageLimits(t *testing.T) {
	for _, tc := range []struct {
		cursor       string
		limit, count int
		next         string
	}{
		{"bad", 0, 50, "50"}, {"-1", -1, 50, "50"}, {"", 999, 500, "500"}, {"500", 500, 1, ""}, {"501", 1, 0, ""},
	} {
		got := messagePage(pageFixture(501), "INBOX", "", tc.cursor, tc.limit)
		if got.Total != 501 || got.Count != tc.count || got.NextCursor != tc.next || got.Messages == nil {
			t.Fatalf("case %+v: count %d total %d next %q", tc, got.Count, got.Total, got.NextCursor)
		}
	}
}

func BenchmarkIMAPPage(b *testing.B) {
	for _, tc := range []struct {
		name          string
		n, limit      int
		since, cursor string
	}{
		{"small", 100, 0, "", ""},
		{"medium", 10000, 0, "", ""},
		{"large", 100000, 0, "", ""},
		{"deep", 100000, 0, "", "80000"},
		{"since", 100000, 0, "1", ""},
		{"max", 100000, 500, "", ""},
		{"drafts", 10000, 0, "", ""},
		{"searchDrafts", 10000, 0, "", ""},
		{"json", 100000, 0, "", ""},
		{"duplicate", 10000, 0, "", ""},
	} {
		b.Run(tc.name, func(b *testing.B) {
			items := pageFixture(tc.n)
			if tc.name == "duplicate" {
				items[tc.n-2].UID = items[tc.n-1].UID
			}
			var original []bridge.DraftMessage
			if tc.name == "duplicate" {
				original = slices.Clone(items)
			}
			var result any
			b.ReportAllocs()
			for b.Loop() {
				switch tc.name {
				case "drafts", "searchDrafts":
					result = draftPage(items, "Drafts", tc.since, tc.cursor, tc.limit, tc.name == "drafts")
				default:
					result = messagePage(items, "INBOX", tc.since, tc.cursor, tc.limit)
				}
				if tc.name == "json" {
					if _, err := json.Marshal(result); err != nil {
						b.Fatal(err)
					}
				}
				if original != nil {
					b.StopTimer()
					copy(items, original)
					b.StartTimer()
				}
			}
			want := 50
			if tc.limit > 0 {
				want = tc.limit
			}
			switch r := result.(type) {
			case draftListResponse:
				if r.Total != tc.n || r.Count != want {
					b.Fatal("unexpected draft counts")
				}
			case messageListResponse:
				if r.Total != tc.n || r.Count != want {
					b.Fatal("unexpected message counts")
				}
			default:
				b.Fatal("missing response")
			}
		})
	}
}
