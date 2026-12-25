package app

import (
	"flag"
	"fmt"
	"io"
	"strings"
)

// Help and validation share one parse per invocation. A flag set is mutable
// and must never be reused across commands or local/Bridge modes.
type leafCommand struct {
	args     []string
	parsed   bool
	path     string
	flags    *flag.FlagSet
	parseErr error
}

func (cmd *leafCommand) parse() {
	if cmd.parsed {
		return
	}
	cmd.parsed = true
	local := useLocalStateMode()
	// Prefer the longest registered command, including bridge account actions.
	for n := min(3, len(cmd.args)); n > 0; n-- {
		path := strings.Join(cmd.args[:n], " ")
		if fs := leafFlags(path, local); fs != nil {
			cmd.path, cmd.flags = path, fs
			cmd.parseErr = fs.Parse(cmd.args[n:])
			return
		}
	}
}

// Validate the complete command before config, state, or remote access. flag.Parse
// intentionally stops at a positional argument; none of our leaf commands accepts
// positional data except completion's one shell name.
func (cmd *leafCommand) validateArguments() error {
	rest := cmd.args
	// The resources below have no flags before the action.
	// Dispatch still checks the action and required options.
	if len(rest) == 1 {
		return nil
	}
	if len(rest) == 2 {
		switch rest[0] {
		case "auth", "draft", "filter", "mailbox", "message", "search", "tag":
			return nil
		}
	}
	if rest[0] == "completion" {
		if len(rest) > 2 {
			return cliError{exit: 2, code: "usage_error", msg: "completion accepts one shell name"}
		}
		return nil
	}
	cmd.parse()
	if cmd.flags == nil {
		return nil
	}
	if err := cmd.parseErr; err != nil {
		unknown := strings.TrimPrefix(err.Error(), "flag provided but not defined: ")
		switch unknown {
		case "-json", "-plain", "-no-input", "-dry-run", "-n", "-config", "-state", "-profile", "-expect-account":
			name := "-" + unknown
			if unknown == "-n" {
				name = "-n"
			}
			return cliError{exit: 2, code: "usage_error", msg: fmt.Sprintf("global flag %s must appear before the resource", name), hint: "Example: protonmailcli --json draft list"}
		}
		return cliError{exit: 2, code: "usage_error", msg: err.Error()}
	}
	if cmd.flags.NArg() != 0 {
		return cliError{exit: 2, code: "usage_error", msg: "unexpected arguments: " + strings.Join(cmd.flags.Args(), " ")}
	}
	return nil
}

func leafFlags(path string, local bool) *flag.FlagSet {
	switch path {
	case "setup":
		fs, _ := newSetupFlags()
		return fs
	case "message follow-up":
		fs, _ := newIMAPMessageFollowUpFlags()
		return fs
	case "message send-many":
		if local {
			fs, _ := newLocalMessageSendManyFlags()
			return fs
		}
		fs, _ := newIMAPMessageSendManyFlags()
		return fs
	case "message send":
		if local {
			fs, _ := newLocalMessageSendFlags()
			return fs
		}
		fs, _ := newIMAPMessageSendFlags()
		return fs
	case "message get":
		fs, _ := newIMAPMessageGetFlags()
		return fs
	case "draft delete":
		fs, _ := newIMAPDraftDeleteFlags()
		return fs
	case "draft update":
		fs, _ := newIMAPDraftUpdateFlags()
		return fs
	case "draft create-many":
		if local {
			fs, _ := newLocalDraftCreateManyFlags()
			return fs
		}
		fs, _ := newIMAPDraftCreateManyFlags()
		return fs
	case "draft create":
		if local {
			fs, _ := newLocalDraftCreateFlags()
			return fs
		}
		fs, _ := newIMAPDraftCreateFlags()
		return fs
	case "draft get":
		fs, _ := newIMAPDraftGetFlags()
		return fs
	case "draft list":
		if local {
			return newLeafFlagSet(path)
		}
		fs, _ := newIMAPDraftListFlags()
		return fs
	case "tag add", "tag remove":
		fs := newLeafFlagSet("tag add/remove")
		fs.String("message-id", "", "message id")
		fs.String("tag", "", "tag name")
		return fs
	case "tag create":
		fs := newLeafFlagSet(path)
		fs.String("name", "", "tag name")
		return fs
	case "tag list":
		return newLeafFlagSet(path)
	case "search messages", "search drafts":
		if local {
			fs, _ := newLocalSearchFlags()
			return fs
		}
		fs, _ := newIMAPSearchFlags()
		return fs
	case "mailbox resolve":
		fs := newLeafFlagSet(path)
		fs.String("name", "", "mailbox id or name")
		return fs
	case "filter test", "filter apply":
		fs, _ := newLocalFilterTestApplyFlags()
		return fs
	case "filter delete":
		fs, _ := newLocalFilterDeleteFlags()
		return fs
	case "filter create":
		fs, _ := newLocalFilterCreateFlags()
		return fs
	case "bridge account use":
		fs, _ := newBridgeAccountUseFlags()
		return fs
	case "auth logout":
		fs, _ := logoutFlags()
		return fs
	case "auth migrate":
		fs, _ := migrateFlags()
		return fs
	case "auth login":
		fs, _ := newAuthLoginFlags()
		return fs
	case "mailbox list", "filter list", "auth status", "bridge account list", "doctor", "completion":
		return newLeafFlagSet(path)
	default:
		return nil
	}
}

func newLeafFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}
