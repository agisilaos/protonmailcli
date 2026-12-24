package app

import (
	"bytes"
	"flag"
	"sort"
	"strings"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

type imapDraftClient interface {
	TLSPolicy() *bridge.TLSPolicy
	AppendDraft(raw string) (string, error)
	DraftMailboxName() (string, error)
	ExamineDraftDestination() error
	SearchUIDs(mailbox, criteria string) ([]string, error)
	MoveUID(srcMailbox, uid, dstMailbox string) error
	Close() error
}

var smtpSendFn = bridge.Send
var openBridgeClientFn = func(cfg config.Config, st *model.State, policy *bridge.TLSPolicy) (imapDraftClient, string, string, error) {
	return bridgeClientWithPolicy(cfg, st, "", policy)
}

func cmdMailboxIMAP(action string, args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	if action != "list" && action != "resolve" {
		return nil, false, cliError{exit: 2, code: "usage_error", msg: "unknown mailbox action: " + action}
	}
	if action == "resolve" {
		fs, _ := newMailboxResolveFlags()
		if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "mailbox resolve", runtimeStdout); err != nil {
			return nil, false, err
		} else if handled {
			return helpData, false, nil
		}
	}
	c, _, _, err := bridgeClient(cfg, st, "")
	if err != nil {
		return nil, false, err
	}
	defer c.Close()
	boxes, err := c.ListMailboxes()
	if err != nil {
		return nil, false, cliError{exit: 4, code: "imap_list_failed", msg: err.Error()}
	}
	res := make([]mailboxInfo, 0, len(boxes))
	for _, b := range boxes {
		id, kind := classifyMailbox(b.Name, b.Flags...)
		res = append(res, mailboxInfo{ID: id, Name: b.Name, Kind: kind})
	}
	return mailboxAction(action, args, res, "imap")
}

func cmdTagIMAP(action string, args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	var c *bridge.IMAPClient
	ensureClient := func() error {
		if c != nil {
			return nil
		}
		client, _, _, err := bridgeClient(cfg, st, "")
		if err != nil {
			return err
		}
		c = client
		return nil
	}
	defer func() {
		if c != nil {
			_ = c.Close()
		}
	}()
	switch action {
	case "list":
		if len(args) > 0 {
			fs := emptyHelpFlags("tag list")
			if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "tag list", runtimeStdout); err != nil {
				return nil, false, err
			} else if handled {
				return helpData, false, nil
			}
		}
		if err := ensureClient(); err != nil {
			return nil, false, err
		}
		msgs, err := c.ListMessages("INBOX", "ALL")
		if err != nil {
			return nil, false, cliError{exit: 4, code: "imap_tag_list_failed", msg: err.Error()}
		}
		out := sortedUserKeywords(msgs)
		return tagListResponse{Tags: out, Count: len(out), Source: "imap"}, false, nil
	case "create":
		fs, opts := newIMAPTagCreateFlags()
		if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "tag create", runtimeStdout); err != nil {
			return nil, false, err
		} else if handled {
			return helpData, false, nil
		}
		if strings.TrimSpace(opts.name) == "" {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: "--name required"}
		}
		return tagCreateResponse{Tag: tagInfo{Name: opts.name}, Changed: false, Source: "imap"}, false, nil
	case "add", "remove":
		fs, opts := newIMAPTagAddRemoveFlags()
		if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "tag "+action, runtimeStdout); err != nil {
			return nil, false, err
		} else if handled {
			return helpData, false, nil
		}
		if err := ensureClient(); err != nil {
			return nil, false, err
		}
		mailbox, uid, err := parseMailboxUID(opts.msgID, "INBOX")
		if err != nil {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
		}
		if strings.TrimSpace(opts.tag) == "" {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: "--tag required"}
		}
		if err := bridge.ValidateKeyword(opts.tag); err != nil {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
		}
		if g.dryRun {
			return tagUpdateResponse{MessageID: imapMessageIDForMailbox(mailbox, uid), Tag: opts.tag, Changed: false, Source: "imap"}, false, nil
		}
		if err := c.SetKeyword(mailbox, uid, opts.tag, action == "add"); err != nil {
			return nil, false, cliError{exit: 4, code: "imap_tag_update_failed", msg: err.Error()}
		}
		return tagUpdateResponse{MessageID: imapMessageIDForMailbox(mailbox, uid), Tag: opts.tag, Changed: true, Source: "imap"}, false, nil
	default:
		return nil, false, cliError{exit: 2, code: "usage_error", msg: "unknown tag action: " + action}
	}
}

func sortedUserKeywords(msgs []bridge.DraftMessage) []string {
	set := map[string]struct{}{}
	for _, m := range msgs {
		for _, f := range m.Flags {
			if strings.HasPrefix(f, "\\") {
				continue
			}
			set[f] = struct{}{}
		}
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func usageForFlagSet(fs *flag.FlagSet) string {
	var b bytes.Buffer
	prev := fs.Output()
	fs.SetOutput(&b)
	fs.PrintDefaults()
	fs.SetOutput(prev)
	return strings.TrimRight("Usage of "+fs.Name()+":\n"+b.String(), "\n") + "\n\n" + commandHelpNotes(fs.Name())
}
