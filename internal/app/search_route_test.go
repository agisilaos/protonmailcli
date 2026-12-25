package app

import (
	"io"
	"strings"
	"testing"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

// Include help detection, validation and dispatch. Invalid mailbox options
// stop Bridge searches before credential lookup or network access.
func BenchmarkSearchRoute(b *testing.B) {
	for _, tc := range []struct{ name, mode, args string }{
		{"local", "1", "search messages --query invoice"},
		{"localBare", "1", "search drafts"},
		{"bridge", "0", "search messages --mailbox="},
		{"bridgeFiltered", "0", "search drafts --query invoice --subject report --from sender --unread --limit 5 --cursor 2 --mailbox INBOX"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.Setenv("PMAIL_USE_LOCAL_STATE", tc.mode)
			args := strings.Fields(tc.args)
			local := tc.mode == "1"
			st := new(model.State)
			b.ReportAllocs()
			for b.Loop() {
				leaf := newLeafCommand(args)
				if _, handled, err := leaf.offlineHelp(globalOptions{}, io.Discard); handled || err != nil {
					b.Fatal(handled, err)
				}
				if err := leaf.validateArguments(); err != nil {
					b.Fatal(err)
				}
				data, dirty, err := App{}.dispatch(leaf.route(), globalOptions{}, config.Config{}, st)
				if dirty || (local && (err != nil || data == nil)) || (!local && errorCodeFromErr(err, "") != "validation_error") {
					b.Fatal(data, dirty, err)
				}
			}
		})
	}
}

// Replace raw arguments after validation to catch a second parse at dispatch.
func TestSearchUsesValidatedFlags(t *testing.T) {
	for _, action := range []string{"messages", "drafts"} {
		t.Run(action, func(t *testing.T) {
			t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
			leaf := newLeafCommand([]string{"search", action, "--query", "miss", "--query", "--help"})
			if _, handled, err := leaf.offlineHelp(globalOptions{}, io.Discard); handled || err != nil {
				t.Fatal(handled, err)
			}
			if err := leaf.validateArguments(); err != nil {
				t.Fatal(err)
			}
			leaf.args[2] = "--invalid"
			state := &model.State{Messages: map[string]model.Message{"m": {Subject: "--help"}}, Drafts: map[string]model.Draft{"d": {Subject: "--help"}}}
			data, dirty, err := App{}.dispatch(leaf.route(), globalOptions{}, config.Config{}, state)
			if err != nil || dirty {
				t.Fatal(err, dirty)
			}
			if action == "messages" && data.(localSearchMessagesResponse).Count != 1 || action == "drafts" && data.(localSearchDraftsResponse).Count != 1 {
				t.Fatalf("lost query: %+v", data)
			}

			t.Setenv("PMAIL_USE_LOCAL_STATE", "0")
			leaf = newLeafCommand([]string{"search", action, "--limit", "3", "--mailbox="})
			if err := leaf.validateArguments(); err != nil {
				t.Fatal(err)
			}
			leaf.args[2] = "--invalid"
			route := leaf.route()
			if route.search == nil || route.search.limit != 3 {
				t.Fatalf("lost search options: %+v", route.search)
			}
			_, dirty, err = App{}.dispatch(route, globalOptions{}, config.Config{}, state)
			want := "--mailbox requires a mailbox name"
			if action == "drafts" {
				want = "--mailbox is only supported for search messages"
			}
			if dirty || err != (cliError{exit: 2, code: "validation_error", msg: want}) {
				t.Fatalf("mailbox validation before credentials: %v", err)
			}
		})
	}
}

func TestSearchUnparsedActions(t *testing.T) {
	for _, tc := range []struct{ mode, args, code string }{
		{"0", "search messages", "config_error"},
		{"0", "search drafts", "config_error"},
		{"0", "search unknown --bad", "usage_error"},
		{"0", "search unknown --help", ""},
		{"0", "search unknown", "config_error"},
		{"1", "search unknown --help", "usage_error"},
		{"1", "search unknown --bad", "usage_error"},
	} {
		t.Setenv("PMAIL_USE_LOCAL_STATE", tc.mode)
		leaf := newLeafCommand(strings.Fields(tc.args))
		if _, handled, err := leaf.offlineHelp(globalOptions{}, io.Discard); handled || err != nil {
			t.Fatal(tc.args, handled, err)
		}
		if err := leaf.validateArguments(); err != nil {
			t.Fatal(tc.args, err)
		}
		data, dirty, err := App{Stdout: io.Discard}.dispatch(leaf.route(), globalOptions{mode: "json"}, config.Config{}, new(model.State))
		if dirty || errorCodeFromErr(err, "") != tc.code || (tc.code == "" && data == nil) {
			t.Fatalf("%s: data=%v err=%v", tc.args, data, err)
		}
	}
}
