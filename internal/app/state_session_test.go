package app

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"protonmailcli/internal/store"
)

func TestPendingSendBatchStateOrdering(t *testing.T) {
	c := newRegressionCLI(t)
	t.Setenv("PMAIL_USE_LOCAL_STATE", "0")
	const saved = `{"idempotency":{"retry":{"operation":"message.send-many","status":"pending"}}}`
	if err := os.MkdirAll(filepath.Dir(c.state), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.state, []byte(saved), 0600); err != nil {
		t.Fatal(err)
	}

	check := func(t *testing.T, flags []string, want int, code string) {
		t.Helper()
		args := []string{"--json", "--config", c.config, "--state", c.state}
		args = append(args, flags...)
		args = append(args, "message", "send-many", "--stdin", "--idempotency-key", "retry")
		input := strings.NewReader("invalid manifest")
		var out bytes.Buffer
		exit := Run(args, input, &out, io.Discard)
		if exit != want || !strings.Contains(out.String(), `"code":"`+code+`"`) || input.Len() != len("invalid manifest") {
			t.Fatalf("%v: exit=%d unread=%d output=%s", flags, exit, input.Len(), out.String())
		}
	}

	t.Run("another writer", func(t *testing.T) {
		writer, err := store.New(c.state).LockWriter()
		if err != nil {
			t.Fatal(err)
		}
		defer writer.Close()
		check(t, nil, 6, "state_busy")
		check(t, []string{"--dry-run"}, 4, "imap_send_uncertain")
	})
	check(t, []string{"--expect-account", "other@example.invalid"}, 2, "validation_error")
	check(t, nil, 4, "imap_send_uncertain")
	if after, err := os.ReadFile(c.state); err != nil || string(after) != saved {
		t.Fatalf("pending receipt changed: %s (%v)", after, err)
	}
}
