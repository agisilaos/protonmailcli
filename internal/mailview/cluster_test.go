package mailview

import (
	"flag"
	"reflect"
	"testing"
	"time"
)

func TestClusterSetKeys(t *testing.T) {
	if setKey([]string{"A", "a", "B", ""}) != setKey([]string{"b", "a"}) {
		t.Fatal("order, duplicates or case changed the key")
	}
	if setKey([]string{"a:b", "c"}) == setKey([]string{"a", "b:c"}) {
		t.Fatal("ambiguous separator")
	}
	if setKey([]string{"a\x00b"}) == setKey([]string{"a", "b"}) {
		t.Fatal("ambiguous NUL")
	}
	r := Record{To: []string{"bad", "dev@example.invalid"}}
	r.prepare(true)
	if audienceKey(&r) != "" || domainSet(&r) != "" {
		t.Fatal("partial audience")
	}
}

func clusterRun(t *testing.T, records []Record, args ...string) map[string]any {
	t.Helper()
	fs := flag.NewFlagSet("search", flag.ContinueOnError)
	opts := Bind(fs, Scope{})
	if err := fs.Parse(args); err != nil {
		t.Fatal(err)
	}
	plan, err := opts.Compile(fs)
	if err != nil {
		t.Fatal(err)
	}
	return plan.Run(records, "INBOX")
}

func TestClusterTiesAndReuse(t *testing.T) {
	rows := []Record{
		{ID: "a", UID: "10", Subject: "A", Body: "first"},
		{ID: "b", UID: "10", Subject: "B", Body: "other"},
		{ID: "c", UID: "10", Subject: "A", Body: "third"},
		{ID: "d", UID: "9", Subject: "A", Body: "forth"},
	}
	check := func(want []string, args ...string) {
		t.Helper()
		data := clusterRun(t, rows, append(args, "--view", "ids")...)
		if !reflect.DeepEqual(data["ids"], want) {
			t.Fatal(data)
		}
	}
	check([]string{"a", "c", "d", "b"}, "--cluster-by", "topic", "--sort", "cluster")
	check([]string{"a", "b"}, "--cluster-by", "topic", "--keep", "largest")
	check([]string{}, "--cluster-by", "topic", "--keep", "newest")
	check([]string{}, "--cluster-by", "tags")
	check([]string{"a", "b", "c", "d"})
	for _, r := range rows {
		if r.cluster != nil {
			t.Fatal("group survived preparation")
		}
	}
}

func TestClusterUTCAndUndated(t *testing.T) {
	a := time.Date(2026, 1, 1, 0, 0, 0, 0, time.FixedZone("east", 3600))
	rows := []Record{{ID: "a", UID: "1", Subject: "Same", Date: a}, {ID: "b", UID: "2", Subject: "same", Date: a.AddDate(0, 0, 2)}, {ID: "c", UID: "3", Subject: "same"}}
	data := clusterRun(t, rows, "--cluster-by", "hour", "--keep", "newest", "--view", "ids")
	if data["unclustered"] != 1 || !reflect.DeepEqual(data["ids"], []string{"b"}) {
		t.Fatal(data)
	}
	data = clusterRun(t, rows, "--cluster-by", "topic", "--keep", "oldest", "--fields", "cluster-id,cluster-days,cluster-months,cluster-first-id,cluster-last-id")
	want := []map[string]any{{"cluster-id": "c", "cluster-days": 2, "cluster-months": 2, "cluster-first-id": "a", "cluster-last-id": "b"}}
	if !reflect.DeepEqual(data["rows"], want) {
		t.Fatal(data)
	}
}
