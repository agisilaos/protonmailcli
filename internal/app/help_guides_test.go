package app

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func helpPaths(t *testing.T) []string {
	t.Helper()
	dir := t.TempDir()
	return []string{"--config", filepath.Join(dir, "missing"), "--state", filepath.Join(dir, "state")}
}

func TestOfflineGroupGuides(t *testing.T) {
	for _, path := range []string{"bridge", "bridge account", "auth", "draft", "message", "mailbox", "search", "filter", "tag"} {
		for _, flag := range []string{"-h", "--help"} {
			for _, mode := range []string{"--json", "--plain", ""} {
				args := helpPaths(t)
				if mode != "" {
					args = append(args, mode)
				}
				args = append(args, strings.Fields(path)...)
				var out, stderr bytes.Buffer
				exit := Run(append(args, flag), strings.NewReader(""), &out, &stderr)
				if exit != 0 || stderr.Len() != 0 || !strings.Contains(out.String(), path+" ") {
					t.Fatalf("%v: exit %d %s %s", args, exit, &out, &stderr)
				}
				if mode == "--json" {
					var result struct{ Data struct{ Help, Usage string } }
					if json.Unmarshal(out.Bytes(), &result) != nil || result.Data.Help != path || !strings.Contains(result.Data.Usage, "--help") {
						t.Fatalf("bad guide %s", &out)
					}
				}
			}
		}
	}
}

func TestActionExamples(t *testing.T) {
	for _, path := range []string{"tag remove", "filter apply", "filter delete", "draft delete", "bridge account use", "search drafts"} {
		var out, stderr bytes.Buffer
		exit := Run(append(append(helpPaths(t), strings.Fields(path)...), "--help"), strings.NewReader(""), &out, &stderr)
		prefix := "Example: protonmailcli "
		if path != "search drafts" {
			prefix += "--dry-run "
		}
		if exit != 0 || !strings.Contains(out.String(), prefix+path+" ") {
			t.Errorf("%s: %s", path, &out)
		}
	}
}

func TestSendHelpDistinguishesReplay(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "0")
	var out, stderr bytes.Buffer
	if exit := Run(append(helpPaths(t), "message", "send", "--help"), strings.NewReader(""), &out, &stderr); exit != 0 || !strings.Contains(out.String(), "fresh preview") || !strings.Contains(out.String(), "receipt") {
		t.Fatalf("send help must distinguish fresh previews from replays: %s", &out)
	}
}

func TestDraftUpdateHelpWarnsAboutReplacement(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "0")
	var out, stderr bytes.Buffer
	args := append(helpPaths(t), "draft", "update", "--help")
	if exit := Run(args, strings.NewReader(""), &out, &stderr); exit != 0 {
		t.Fatal(exit)
	}
	for _, term := range []string{"plain text", "attachments", "Cc", "Bcc", "HTML"} {
		if !strings.Contains(out.String(), term) {
			t.Errorf("missing %q in %s", term, &out)
		}
	}
}

func TestMailHelpLimits(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "0")
	for path, terms := range map[string][]string{
		"auth":              {"mail access"},
		"auth logout":       {"mail access"},
		"message send":      {"plain text", "attachments", "Cc/Bcc"},
		"message send-many": {"plain text", "attachments", "Cc/Bcc", "confirmed unsent", "new keys", "pending item key", "undispatched"},
		"draft create-many": {"confirmed missing", "new keys", "uncertain or interrupted", "INBOX, Drafts and the original destination"},
	} {
		var out, stderr bytes.Buffer
		args := append(helpPaths(t), strings.Fields(path)...)
		if exit := Run(append(args, "--help"), strings.NewReader(""), &out, &stderr); exit != 0 {
			t.Fatal(exit)
		}
		for _, term := range terms {
			if !strings.Contains(out.String(), term) {
				t.Errorf("%s help missing %q", path, term)
			}
		}
	}
}
