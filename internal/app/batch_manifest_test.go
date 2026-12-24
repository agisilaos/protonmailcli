package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"testing/iotest"
)

func TestResolveManifestInput(t *testing.T) {
	if _, err := resolveManifestInput("", false); err == nil {
		t.Fatal("expected missing input error")
	}
	if _, err := resolveManifestInput("a.json", true); err == nil {
		t.Fatal("expected exclusivity error")
	}
	got, err := resolveManifestInput("", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "-" {
		t.Fatalf("unexpected manifest input: %s", got)
	}
}

func TestLoadDraftCreateManifestFromStdin(t *testing.T) {
	prev := readAllStdinFn
	defer func() { readAllStdinFn = prev }()
	readAllStdinFn = func() ([]byte, error) {
		return []byte(`[{"to":["a@example.com"],"subject":"s","body":"b"}]`), nil
	}

	items, err := loadBatchManifest[draftCreateItem]("", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 1 || items[0].Subject != "s" {
		t.Fatalf("unexpected items: %#v", items)
	}
}

func TestLoadSendManyManifestFromStdin(t *testing.T) {
	prev := readAllStdinFn
	defer func() { readAllStdinFn = prev }()
	readAllStdinFn = func() ([]byte, error) {
		return []byte(`[{"draft_id":"imap:Drafts:1","confirm_send":"imap:Drafts:1"}]`), nil
	}

	items, err := loadBatchManifest[sendManyItem]("", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 1 || items[0].DraftID != "imap:Drafts:1" {
		t.Fatalf("unexpected items: %#v", items)
	}
}

func TestReadManifestFromDashUsesStdin(t *testing.T) {
	prev := readAllStdinFn
	defer func() { readAllStdinFn = prev }()
	readAllStdinFn = func() ([]byte, error) { return []byte(`[]`), nil }

	b, err := readManifest("-", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(b) != "[]" {
		t.Fatalf("unexpected body: %q", string(b))
	}
}

func TestLoadDraftCreateManifestAllowsPerItemValidation(t *testing.T) {
	prev := readAllStdinFn
	defer func() { readAllStdinFn = prev }()
	readAllStdinFn = func() ([]byte, error) {
		return []byte(`[{"subject":"s","body":"b"}]`), nil
	}
	items, err := loadBatchManifest[draftCreateItem]("", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("unexpected item count: %d", len(items))
	}
}

func TestLoadSendManyManifestAllowsPerItemValidation(t *testing.T) {
	prev := readAllStdinFn
	defer func() { readAllStdinFn = prev }()
	readAllStdinFn = func() ([]byte, error) {
		return []byte(`[{"draft_id":"d_1"}]`), nil
	}
	items, err := loadBatchManifest[sendManyItem]("", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("unexpected item count: %d", len(items))
	}
}

func TestBatchManifestSources(t *testing.T) {
	checkManifestSources(t, loadBatchManifest[draftCreateItem], `[{"subject":"test","body_file":"-"}]`, func(item draftCreateItem) bool {
		return item.Subject == "test" && item.BodyFile == "-" && item.fileProvided
	})
	checkManifestSources(t, loadBatchManifest[sendManyItem], `[{"draft_id":"42"}]`, func(item sendManyItem) bool { return item.DraftID == "42" })
}

func checkManifestSources[T any](t *testing.T, load func(string, bool) ([]T, error), data string, valid func(T) bool) {
	t.Helper()
	old := runtimeStdinReader
	defer func() { runtimeStdinReader = old }()
	path := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		file                      string
		stdin                     bool
		input, remaining, wantErr string
	}{
		{"  " + path + "  ", false, "body", "body", ""},
		{"", true, data, "", ""},
		{"  - ", false, data, "", ""},
		{" ", false, "untouched", "untouched", "one of --file or --stdin is required"},
		{path, true, "untouched", "untouched", "provide only one of --file or --stdin"},
		{"-", true, "untouched", "untouched", "provide only one of --file or --stdin"},
	} {
		r := bytes.NewBufferString(tc.input)
		runtimeStdinReader = r
		items, err := load(tc.file, tc.stdin)
		if r.String() != tc.remaining {
			t.Fatalf("file=%q stdin=%v: remaining stdin %q", tc.file, tc.stdin, r.String())
		}
		if tc.wantErr != "" {
			if items != nil || err == nil || err.Error() != tc.wantErr {
				t.Fatalf("file=%q stdin=%v: got %#v %v, want %q", tc.file, tc.stdin, items, err, tc.wantErr)
			}
		} else if err != nil || len(items) != 1 || !valid(items[0]) {
			t.Fatalf("%T file=%q stdin=%v: got %#v %v", items, tc.file, tc.stdin, items, err)
		}
	}
	runtimeStdinReader = iotest.ErrReader(io.ErrUnexpectedEOF)
	if items, err := load("", true); items != nil || err != io.ErrUnexpectedEOF {
		t.Fatalf("stdin read: %#v %v", items, err)
	}
	if items, err := load(path+".missing", false); items != nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing file: %#v %v", items, err)
	}
	for _, input := range []string{"", data + " []", `[{}, 42]`, `{}`} {
		runtimeStdinReader = bytes.NewBufferString(input)
		var rows []T
		want := json.Unmarshal([]byte(input), &rows)
		items, err := load("", true)
		if items != nil || err == nil || want == nil || err.Error() != want.Error() {
			t.Fatalf("%T %q: got %#v %v, want %v", items, input, items, err, want)
		}
	}
}

func BenchmarkBatchManifest(b *testing.B) {
	b.Run("draft", func(b *testing.B) {
		benchmarkManifest(b, loadBatchManifest[draftCreateItem], draftCreateItem{To: []string{"test@example.invalid"}, Subject: "Notice", Body: "Hello"})
	})
	b.Run("send", func(b *testing.B) {
		benchmarkManifest(b, loadBatchManifest[sendManyItem], sendManyItem{DraftID: "42", ConfirmSend: "42"})
	})
}

func benchmarkManifest[T any](b *testing.B, load func(string, bool) ([]T, error), item T) {
	for _, size := range []int{1, 100} {
		rows := make([]T, size)
		for i := range rows {
			rows[i] = item
		}
		data, err := json.Marshal(rows)
		if err != nil {
			b.Fatal(err)
		}
		for _, source := range []string{"file", "stdin", "dash"} {
			b.Run(fmt.Sprintf("%s%d", source, size), func(b *testing.B) {
				var file string
				var input bytes.Reader
				if source == "file" {
					file = writeBenchmarkFile(b, b.TempDir(), "manifest.json", data)
				} else {
					old := runtimeStdinReader
					b.Cleanup(func() { runtimeStdinReader = old })
					runtimeStdinReader = &input
					if source == "dash" {
						file = "-"
					}
				}
				b.ReportAllocs()
				for b.Loop() {
					if source != "file" {
						input.Reset(data)
					}
					items, err := load(file, source == "stdin")
					if err != nil || len(items) != size {
						b.Fatal(len(items), err)
					}
				}
			})
		}
	}
}
