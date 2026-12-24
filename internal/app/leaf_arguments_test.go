package app

import (
	"strings"
	"testing"
)

func TestLeafArgumentBoundaries(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Setenv("PMAIL_USE_LOCAL_STATE", mode)
		for _, resource := range strings.Fields("auth draft filter mailbox message search tag") {
			if leafFlags(resource, mode == "1") != nil {
				t.Fatalf("%s now accepts flags directly, revisit two-token validation", resource)
			}
		}
		for _, tc := range []struct {
			args []string
			want error
		}{
			{[]string{"doctor"}, nil},
			{[]string{"setup"}, nil},
			{[]string{"search", "messages"}, nil},
			{[]string{"draft", "create"}, nil},
			{[]string{"draft", "unknown"}, nil},
			{[]string{"completion", "bash"}, nil},
			{[]string{"completion", "bash", "extra"}, cliError{exit: 2, code: "usage_error", msg: "completion accepts one shell name"}},
			{[]string{"doctor", "extra"}, cliError{exit: 2, code: "usage_error", msg: "unexpected arguments: extra"}},
			{[]string{"setup", "--username"}, cliError{exit: 2, code: "usage_error", msg: "flag needs an argument: -username"}},
			{[]string{"draft list", "extra"}, cliError{exit: 2, code: "usage_error", msg: "unexpected arguments: extra"}},
			{[]string{"draft", "list", "--", "extra"}, cliError{exit: 2, code: "usage_error", msg: "unexpected arguments: extra"}},
			{[]string{"search", "messages", "--bad"}, cliError{exit: 2, code: "usage_error", msg: "flag provided but not defined: -bad"}},
			{[]string{"bridge", "account", "list", "--json"}, cliError{exit: 2, code: "usage_error", msg: "global flag --json must appear before the resource", hint: "Example: protonmailcli --json draft list"}},
		} {
			leaf := leafCommand{args: tc.args}
			if got := leaf.validateArguments(); got != tc.want {
				t.Errorf("mode=%s args=%q got %#v, want %#v", mode, tc.args, got, tc.want)
			}
		}
	}
}

func BenchmarkLeafArguments(b *testing.B) {
	b.Setenv("PMAIL_USE_LOCAL_STATE", "0")
	for _, cmd := range []string{"search messages", "draft list", "auth status", "doctor", "search messages --query example", "draft list extra", "setup --username example", "bridge account list"} {
		b.Run(cmd, func(b *testing.B) {
			args := strings.Fields(cmd)
			b.ReportAllocs()
			var err error
			for b.Loop() {
				leaf := leafCommand{args: args}
				err = leaf.validateArguments()
			}
			if (err != nil) != (cmd == "draft list extra") {
				b.Fatalf("unexpected validation result for %q: %v", cmd, err)
			}
		})
	}
}
