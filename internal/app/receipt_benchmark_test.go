package app

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"protonmailcli/internal/model"
)

const benchmarkBackgroundReceipts = 100

// Each subbenchmark owns its state. Full CLI previews serialize every receipt.
func newReceiptBenchmarkState() *model.State {
	st := &model.State{Idempotency: map[string]model.IdempotencyRecord{}}
	for i := range benchmarkBackgroundReceipts {
		st.Idempotency[strconv.Itoa(i)] = model.IdempotencyRecord{}
	}
	return st
}

func seedBenchmarkReceipt(b *testing.B, st *model.State, key, op string, payload, response any) {
	b.Helper()
	if err := idempotencyStore(st, key, op, payload, response); err != nil {
		b.Fatal(err)
	}
}

func writeBenchmarkFile(b *testing.B, dir, name string, data []byte) string {
	b.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0600); err != nil {
		b.Fatal(err)
	}
	return path
}

func writeBenchmarkJSON(b *testing.B, dir, name string, value any) string {
	b.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		b.Fatal(err)
	}
	return writeBenchmarkFile(b, dir, name, data)
}

func benchmarkLocalPreview(b *testing.B, st *model.State, args []string, want string) {
	b.Helper()
	if n := len(st.Idempotency); n != benchmarkBackgroundReceipts {
		b.Fatalf("fresh preview has %d receipts, want %d", n, benchmarkBackgroundReceipts)
	}
	b.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	dir := b.TempDir()
	cfg := writeBenchmarkFile(b, dir, "config", nil)
	state := writeBenchmarkJSON(b, dir, "state", st)
	argv := append([]string{"--json", "--no-input", "--config", cfg, "--state", state, "--dry-run"}, args...)
	b.ReportAllocs()
	for b.Loop() {
		var out strings.Builder
		if code := Run(argv, strings.NewReader(""), &out, io.Discard); code != 0 || !strings.Contains(out.String(), want) {
			b.Fatal(code, out.String())
		}
	}
}
