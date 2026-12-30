package app

import (
	"flag"
	"fmt"
	"slices"
	"strings"

	"protonmailcli/internal/eml"
	"protonmailcli/internal/mailview"
)

// Help, validation and dispatch can share parsed flags within one invocation.
// Never reuse a mutable flag set across commands or backends.
type leafCommand struct {
	args     []string
	local    bool
	parsed   bool
	eml      *eml.Options
	path     string
	parseErr error
	options  *mailview.Options
	setup    *setupFlags
	commandFlags
}

// Build routes through leafCommand.route after validation. Handlers rely on
// these bindings and never reconstruct account options from raw arguments.
type commandFlags struct {
	plan        *mailview.Plan
	inventory   *inventoryFlags
	flags       *flag.FlagSet
	logoutYes   *bool
	search      *imapSearchFlags
	draftList   *imapDraftListFlags
	draftCreate *draftCreateFlags
	draftBatch  *draftBatchFlags
	draftUpdate *draftUpdateFlags
	send        *messageSendFlags
	sendMany    *messageBatchFlags
	followUp    *messageFollowUpFlags
}

func newLeafCommand(args []string) leafCommand {
	return leafCommand{args: args, local: useLocalStateMode()}
}

func (cmd *leafCommand) parse() {
	if cmd.parsed {
		return
	}
	cmd.parsed = true
	// Prefer the longest registered command, including bridge account actions.
	for n := min(3, len(cmd.args)); n > 0; n-- {
		path := strings.Join(cmd.args[:n], " ")
		if fs := cmd.bindFlags(path); fs != nil {
			cmd.path, cmd.flags = path, fs
			if cmd.eml != nil {
				cmd.parseErr = cmd.eml.Parse(cmd.args[n:])
			} else {
				cmd.parseErr = fs.Parse(cmd.args[n:])
			}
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
	if cmd.options != nil {
		plan, err := cmd.options.Compile(cmd.flags)
		if err != nil {
			return cliError{exit: 2, code: "validation_error", msg: err.Error()}
		}
		cmd.plan = plan
	}
	if flagWasSet(cmd.flags, "audit") && !slices.Contains(auditNames(cmd.path), cmd.flags.Lookup("audit").Value.String()) {
		return cliError{exit: 2, code: "validation_error", msg: "--audit must be one of " + strings.Join(auditNames(cmd.path), ", ")}
	}
	if cmd.inventory != nil {
		if err := cmd.inventory.validate(cmd.path, cmd.flags); err != nil {
			return cliError{exit: 2, code: "validation_error", msg: err.Error()}
		}
	}
	return nil
}

func (cmd *leafCommand) bindFlags(path string) *flag.FlagSet {
	if name, ok := strings.CutPrefix(path, "eml "); ok {
		fs := newLeafFlagSet(path)
		cmd.eml = eml.Bind(fs, name)
		if cmd.eml == nil {
			return nil
		}
		return fs
	}
	fs := cmd.baseFlags(path)
	if names := auditNames(path); len(names) > 0 && (path != "tag list" || cmd.local) {
		fs.Var(&auditFlag{}, "audit", "read-only local report `name`: "+strings.Join(names, ", "))
	}
	switch path {
	case "draft list", "search drafts", "search messages", "draft get", "message get":
		if path == "draft list" && cmd.local {
			fs.String("query", "", "search subject, body and To addresses")
		}
		cmd.options = mailview.Bind(fs, mailview.Scope{
			Local: cmd.local, DraftList: path == "draft list",
			Drafts: path == "draft list" || path == "draft get" || path == "search drafts",
			Single: strings.HasSuffix(path, " get"),
		})
	case "mailbox list", "filter list", "tag list", "bridge account list":
		cmd.inventory = inventoryOptions(path, fs)
	}
	return fs
}

func (cmd *leafCommand) baseFlags(path string) *flag.FlagSet {
	switch path {
	case "setup":
		fs, opts := newSetupFlags()
		cmd.setup = opts
		return fs
	case "message follow-up":
		fs, opts := newMessageFollowUpFlags()
		cmd.followUp = opts
		return fs
	case "message send-many":
		fs, opts := newMessageBatchFlags(cmd.local)
		cmd.sendMany = opts
		return fs
	case "message send":
		fs, opts := newMessageSendFlags(cmd.local)
		cmd.send = opts
		return fs
	case "message get":
		return messageGetFlags()
	case "draft get", "draft delete":
		return draftIDFlags(path)
	case "draft update":
		fs, opts := newDraftUpdateFlags()
		cmd.draftUpdate = opts
		return fs
	case "draft create-many":
		fs, opts := newDraftBatchFlags(cmd.local)
		cmd.draftBatch = opts
		return fs
	case "draft create":
		fs, opts := newDraftCreateFlags(cmd.local)
		cmd.draftCreate = opts
		return fs
	case "draft list":
		if cmd.local {
			return newLeafFlagSet(path)
		}
		fs, opts := newIMAPDraftListFlags()
		cmd.draftList = opts
		return fs
	case "tag add", "tag remove":
		return tagUpdateFlags()
	case "tag create":
		return tagCreateFlags()
	case "tag list":
		return newLeafFlagSet(path)
	case "search messages", "search drafts":
		if cmd.local {
			fs, _ := newLocalSearchFlags()
			return fs
		}
		fs, opts := newIMAPSearchFlags()
		cmd.search = opts
		return fs
	case "mailbox resolve":
		return mailboxResolveFlags()
	case "filter test", "filter apply", "filter delete":
		return filterIDFlags(path)
	case "filter create":
		return filterCreateFlags()
	case "bridge account use":
		return bridgeAccountUseFlags()
	case "auth logout":
		fs, yes := logoutFlags()
		cmd.logoutYes = yes
		return fs
	case "auth migrate":
		return migrateFlags()
	case "auth login":
		return authLoginFlags()
	case "mailbox list", "filter list", "auth status", "bridge account list", "doctor", "completion":
		return newLeafFlagSet(path)
	default:
		return nil
	}
}
