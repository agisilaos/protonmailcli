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
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	for _, path := range []string{"tag remove", "filter apply", "filter delete", "draft delete", "bridge account use", "search drafts"} {
		var out, stderr bytes.Buffer
		exit := Run(append(append(helpPaths(t), strings.Fields(path)...), "--help"), strings.NewReader(""), &out, &stderr)
		prefix := "Example: " + simulationCommand + " "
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
	for _, term := range []string{"plain text", "attachments", "Cc", "Bcc", "HTML", "draft get", "hidden comments", "From", "alias"} {
		if !strings.Contains(out.String(), term) {
			t.Errorf("missing %q in %s", term, &out)
		}
	}
}

func TestMailHelpLimits(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "0")
	for path, terms := range map[string][]string{
		"auth":              {"mail access"},
		"auth login":        {"Example: protonmailcli --dry-run auth login\n", "File mode only", "--password-file /path/to/bridge-password"},
		"auth logout":       {"mail access"},
		"message send":      {"plain text", "attachments", "Cc/Bcc", "draft get", "hidden comments", "From", "alias"},
		"message send-many": {"plain text", "attachments", "Cc/Bcc", "draft get", "hidden comments", "From", "alias", "confirmed unsent", "new keys", "pending item key", "undispatched"},
		"draft create-many": {"at most one row", "separate files", "confirmed missing", "new keys", "uncertain or interrupted", "INBOX, Drafts and the original destination"},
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

func TestGuardedMailExamples(t *testing.T) {
	for _, local := range []string{"0", "1"} {
		t.Setenv("PMAIL_USE_LOCAL_STATE", local)
		for _, cmd := range []string{"draft list", "draft get", "draft create", "draft create-many", "draft update", "draft delete", "message send", "message send-many", "message follow-up", "message get", "search drafts", "search messages", "mailbox list", "mailbox resolve", "tag create", "tag list", "tag add", "tag remove", "auth logout"} {
			var out, stderr bytes.Buffer
			args := append(helpPaths(t), strings.Fields(cmd)...)
			if exit := Run(append(args, "--help"), strings.NewReader(""), &out, &stderr); exit != 0 {
				t.Fatal(exit)
			}
			prefix := "Example: protonmailcli "
			if local == "1" {
				prefix = "Example: " + simulationCommand + " "
			}
			_, example, ok := strings.Cut(out.String(), prefix)
			if !ok || strings.Contains(example, "--expect-account ") != (local == "0") {
				t.Errorf("%s local=%s account guard: %s", cmd, local, example)
			}
			if local == "0" {
				scope := "BRIDGE"
				if strings.HasSuffix(cmd, "-many") {
					scope = "BATCH"
				}
				for flag, key := range map[string]string{"--config": "CONFIG", "--state": "STATE", "--profile": "PROFILE", "--expect-account": "ACCOUNT"} {
					if !strings.Contains(example, flag+` "${`+scope+"_"+key+`:?}"`) {
						t.Errorf("%s missing %s selector", cmd, flag)
					}
				}
			}
			if strings.HasPrefix(cmd, "message send") && !strings.Contains(example, "--no-input") {
				t.Errorf("%s missing automation policy", cmd)
			}
			if cmd == "draft create-many" {
				for _, part := range []string{"nonempty subject", "at least one", "regular manifest file"} {
					if !strings.Contains(out.String(), part) {
						t.Errorf("missing %s", part)
					}
				}
			}
		}
	}
	var out bytes.Buffer
	printHelp(&out)
	if !strings.Contains(out.String(), simulationCommand+" mailbox list") || strings.Contains(out.String(), "--expect-account user@example.invalid mailbox list") {
		t.Error("wrong local mailbox example")
	}
	out.Reset()
	t.Setenv("PMAIL_USE_LOCAL_STATE", "0")
	printHelp(&out)
	if !strings.Contains(out.String(), "--expect-account user@example.invalid mailbox list") {
		t.Error("unguarded IMAP check")
	}
}

func TestLocalCredentialExamples(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	for _, name := range []string{"setup", "auth login", "auth logout", "auth status"} {
		notes := commandHelpNotes(name)
		if !strings.Contains(notes, "Example: "+simulationCommand+" ") || strings.Contains(notes, "Example: protonmailcli ") {
			t.Errorf("%s would lose local mode: %s", name, notes)
		}
	}
	notes := commandHelpNotes("auth migrate")
	if !strings.Contains(notes, "requires Bridge mode") || strings.Contains(notes, "--expect-account") || !strings.Contains(notes, "PMAIL_USE_LOCAL_STATE=0 protonmailcli auth migrate --help") {
		t.Errorf("wrong local migration guidance: %s", notes)
	}
	t.Setenv("PMAIL_USE_LOCAL_STATE", "0")
	if !strings.Contains(commandHelpNotes("auth migrate"), "--dry-run --expect-account user@example.invalid auth migrate --to keychain") {
		t.Error("missing guarded Bridge migration preview")
	}
}

const simulationCommand = "PMAIL_USE_LOCAL_STATE=1 protonmailcli --config ./simulation.toml --state ./simulation.json"

func TestSimulationPaths(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	var out bytes.Buffer
	printHelp(&out)
	for _, path := range []string{"draft --help", "draft create --help", "mailbox list"} {
		if !strings.Contains(out.String(), simulationCommand+" "+path) {
			t.Errorf("wrong simulation paths for %s", path)
		}
	}
	for _, group := range commandGroups {
		notes := commandHelpNotes(group.path)
		if !strings.Contains(notes, "Example: "+simulationCommand+" "+group.path+" ") {
			t.Errorf("%s loses simulation mode", group.path)
		}
	}
}

func TestQuotedBridgeIDs(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "0")
	for _, path := range []string{"draft get", "draft delete", "draft update", "message send", "message get", "message follow-up", "tag add", "tag remove"} {
		notes, example, _ := strings.Cut(commandHelpNotes(path), "Example: ")
		variable := "MESSAGE_ID"
		if strings.HasPrefix(path, "draft ") || path == "message send" {
			variable = "DRAFT_ID"
		}
		count := 1
		if path == "message send" {
			count = 2
		}
		if !strings.Contains(notes, "JSON parser") || !strings.Contains(notes, "IFS= read -r "+variable) || strings.Count(example, `"${`+variable+`:?}"`) != count {
			t.Errorf("unquoted IDs: %s", example)
		}
	}
}

func TestBatchHelpKeepsReviewAccount(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "0")
	notes := commandHelpNotes("message send-many")
	for _, action := range []string{"draft list", `draft get --draft-id "${DRAFT_ID:?}"`, "message send-many"} {
		found := false
		for _, line := range strings.Split(notes, "\n") {
			if strings.Contains(line, "protonmailcli ") && strings.Contains(line, action) {
				found = true
				for _, key := range []string{"CONFIG", "STATE", "PROFILE", "ACCOUNT"} {
					if !strings.Contains(line, `"${BATCH_`+key+`:?}"`) {
						t.Errorf("%s missing %s", line, key)
					}
				}
			}
		}
		if !found {
			t.Errorf("missing %s", action)
		}
	}
}

func TestUnknownSearchHelpUsesGroupExample(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "0")
	fs, _ := newIMAPSearchFlags()
	var out bytes.Buffer
	_, handled, err := parseFlagSetWithHelp(fs, []string{"--help"}, globalOptions{}, "search unknown", &out)
	if !handled || err != nil || !strings.Contains(out.String(), "search messages --help") || strings.Contains(out.String(), "search unknown") {
		t.Errorf("unknown search guidance: %s (%v)", &out, err)
	}
}

func TestSingleSendRetryAndSetupProfileHelp(t *testing.T) {
	for _, local := range []string{"0", "1"} {
		t.Setenv("PMAIL_USE_LOCAL_STATE", local)
		var out bytes.Buffer
		printHelp(&out)
		if !strings.Contains(out.String(), "[defaults]") || !strings.Contains(out.String(), "replaces") || !strings.Contains(commandHelpNotes("setup"), "replaces") || !strings.Contains(out.String(), "output metadata") || !strings.Contains(out.String(), "setup --profile") {
			t.Errorf("profile placement unclear in mode %s", local)
		}
		note := commandHelpNotes("message send")
		_, example, _ := strings.Cut(note, "Example:")
		if strings.Contains(example, `--idempotency-key "${SEND_KEY:?}"`) != (local == "0") {
			t.Errorf("wrong send example: %s", example)
		}
		if local == "0" {
			for _, term := range []string{"first attempt", "no receipt", "uncertain", "reconcile", "SMTP rejection", "pending", "confirming non-delivery"} {
				if !strings.Contains(note, term) {
					t.Errorf("missing %q", term)
				}
			}
		}
	}
}

func TestBridgeDraftRecoveryHelp(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "0")
	for _, path := range []string{"draft create", "message follow-up"} {
		notes := commandHelpNotes(path)
		for _, term := range []string{"first attempt", "SMTP fallback", "INBOX", "Drafts", "original destination", "confirmed missing", `--idempotency-key "${DRAFT_KEY:?}"`} {
			if !strings.Contains(notes, term) {
				t.Errorf("%s missing %s", path, term)
			}
		}
	}
}
