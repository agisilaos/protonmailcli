package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLeafHelpBeforeConfigurationAndState(t *testing.T) {
	paths := []string{"setup", "completion", "draft list", "draft get", "draft create", "draft create-many", "draft update", "draft delete", "message get", "message send", "message send-many", "message follow-up", "mailbox list", "mailbox resolve", "search messages", "search drafts", "tag list", "tag create", "tag add", "tag remove", "filter list", "filter create", "filter delete", "filter test", "filter apply", "auth login", "auth status", "auth logout", "auth migrate", "bridge account list", "bridge account use", "doctor"}
	for _, local := range []string{"", "1"} {
		t.Setenv("PMAIL_USE_LOCAL_STATE", local)
		dir := t.TempDir()
		cfg := filepath.Join(dir, "config.toml")
		state := filepath.Join(dir, "state.json")
		for _, present := range []bool{false, true} {
			if present {
				for _, p := range []string{cfg, state} {
					if err := os.WriteFile(p, []byte("invalid fixture"), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			for _, path := range paths {
				for _, flag := range []string{"--help", "-h"} {
					var out, stderr bytes.Buffer
					args := append([]string{"--config", cfg, "--state", state, "--json"}, strings.Fields(path)...)
					args = append(args, flag)
					code := Run(args, strings.NewReader(""), &out, &stderr)
					var result struct {
						OK   bool `json:"ok"`
						Data struct {
							Help  string `json:"help"`
							Usage string `json:"usage"`
						} `json:"data"`
					}
					if code != 0 || stderr.Len() != 0 || json.Unmarshal(out.Bytes(), &result) != nil || !result.OK || result.Data.Help != path || !strings.Contains(result.Data.Usage, "Example:") {
						t.Fatalf("local=%s present=%v %v code=%d out=%s err=%s", local, present, args, code, &out, &stderr)
					}
				}
			}
			for _, p := range []string{cfg, state} {
				b, err := os.ReadFile(p)
				if (!present && !os.IsNotExist(err)) || (present && (err != nil || string(b) != "invalid fixture")) {
					t.Fatalf("help changed %s: %q %v", p, b, err)
				}
			}
		}
	}
}

func TestOfflineHelpRespectsValuesAndModeFlags(t *testing.T) {
	for _, local := range []string{"", "1"} {
		t.Setenv("PMAIL_USE_LOCAL_STATE", local)
		for _, args := range [][]string{{"draft", "create", "--subject", "--help"}, {"draft", "create", "--subject=--help"}, {"draft", "create", "--", "--help"}, {"draft", "create", "value", "--help"}, {"draft", "create", "--unknown", "--help"}} {
			leaf := leafCommand{args: args}
			_, handled, err := leaf.offlineHelp(globalOptions{}, io.Discard)
			if handled || err != nil {
				t.Fatalf("%v unexpectedly handled help: %v", args, err)
			}
		}
		fs := leafFlags("draft create", local == "1")
		if (fs.Lookup("tag") != nil) != (local == "1") || (fs.Lookup("idempotency-key") != nil) != (local != "1") {
			t.Fatalf("mode flag drift: %s", local)
		}
	}
}

func TestOfflineHelpSpellings(t *testing.T) {
	for _, arg := range []string{"-h", "--h", "-help", "--help", "-h=", "--help=true", "-help=false", "--h=0"} {
		for _, path := range []string{"setup", "draft create", "bridge account use"} {
			args := append(strings.Fields(path), arg)
			leaf := leafCommand{args: args}
			_, handled, err := leaf.offlineHelp(globalOptions{mode: "json"}, io.Discard)
			if !handled || err != nil {
				t.Fatalf("%q handled=%v err=%v", args, handled, err)
			}
		}
	}
}

func TestHelpAndValidationPrecedence(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Setenv("PMAIL_USE_LOCAL_STATE", mode)
		for _, tc := range []struct {
			cmd  string
			help bool
			want error
		}{
			{"draft create --subject --help", false, nil},
			{"draft create --subject --help -h", true, nil},
			{"draft create --subject --help --json", false, cliError{exit: 2, code: "usage_error", msg: "global flag --json must appear before the resource", hint: "Example: protonmailcli --json draft list"}},
			{"draft list -- --help", false, cliError{exit: 2, code: "usage_error", msg: "unexpected arguments: --help"}},
			{"bridge account list --bad -h", false, cliError{exit: 2, code: "usage_error", msg: "flag provided but not defined: -bad"}},
			{"bridge account list -h --bad", true, nil},
			{"completion bash --help", false, cliError{exit: 2, code: "usage_error", msg: "completion accepts one shell name"}},
			{"completion --help bash", true, nil},
			{"unknown leaf --help", false, nil},
		} {
			args := strings.Fields(tc.cmd)
			leaf := leafCommand{args: args}
			_, handled, err := leaf.offlineHelp(globalOptions{mode: "json"}, io.Discard)
			if !handled && err == nil {
				err = leaf.validateArguments()
			}
			if handled != tc.help || err != tc.want {
				t.Errorf("mode=%s %q: handled=%v error=%#v, want %v %#v", mode, tc.cmd, handled, err, tc.help, tc.want)
			}
		}
	}
}

func FuzzOfflineHelp(f *testing.F) {
	for _, s := range []string{"--help", "--subject --help", "--subject --help -h", "-- --help", "--unknown -h", "--has-tag work", "--query=--help", "--h=0", "-help=false", "--query -- -h"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 2048 {
			return
		}
		args := strings.Split(s, " ")
		for _, path := range []string{"draft create", "search messages", "setup", "bridge account use"} {
			fs := leafFlags(path, useLocalStateMode())
			want := errors.Is(fs.Parse(args), flag.ErrHelp)
			leaf := leafCommand{args: append(strings.Fields(path), args...)}
			_, got, err := leaf.offlineHelp(globalOptions{mode: "json"}, io.Discard)
			if err != nil || got != want {
				t.Fatalf("%s %q handled=%v err=%v want %v", path, args, got, err, want)
			}
		}
	})
}

func BenchmarkOfflineHelp(b *testing.B) {
	b.Setenv("PMAIL_USE_LOCAL_STATE", "")
	search := "search messages --query invoice"
	for _, tc := range []struct {
		name, cmd string
		stage     string
	}{
		{"draftList", "draft list", "check"},
		{"search", search, "check"},
		{"filtered", search + " --unread --has-tag work --limit 50", "check"},
		{"draft", "draft create --to a@example.org --body hello", "check"},
		{"get", "message get --message-id 41", "check"},
		{"invalid", "search messages --unknown", "check"},
		{"help", "search messages --help", "check"},
		{"value", "draft create --subject --help", "check"},
		{"validate", search, "validate"},
		{"validateHelpValue", "draft create --subject --help", "validate"},
		{"validateDraft", "draft create --to a@example.org --body hello", "validate"},
		{"localRun", search, "run"},
		{"localUnfiltered", "search messages", "run"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			args := strings.Fields(tc.cmd)
			g := globalOptions{mode: "json"}
			if tc.stage == "run" {
				b.Setenv("PMAIL_USE_LOCAL_STATE", "1")
				dir := b.TempDir()
				if err := os.WriteFile(dir+"/config.toml", nil, 0600); err != nil {
					b.Fatal(err)
				}
				args = append([]string{"--json", "--config", dir + "/config.toml", "--state", dir + "/state.json"}, args...)
			}
			b.ReportAllocs()
			for b.Loop() {
				if tc.stage == "run" {
					if code := Run(args, strings.NewReader(""), io.Discard, io.Discard); code != 0 {
						b.Fatal(code)
					}
					continue
				}
				leaf := leafCommand{args: args}
				_, handled, err := leaf.offlineHelp(g, io.Discard)
				if err != nil || handled != (tc.name == "help") {
					b.Fatalf("handled=%v err=%v", handled, err)
				}
				if tc.stage == "validate" && !handled {
					if err := leaf.validateArguments(); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}
