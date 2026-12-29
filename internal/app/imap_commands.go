package app

import (
	"sort"
	"strings"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func (a App) listIMAPMailboxes(cfg config.Config, st *model.State) ([]mailboxInfo, error) {
	c, _, _, err := a.bridgeClient(cfg, st, "")
	if err != nil {
		return nil, err
	}
	defer c.Close()
	boxes, err := c.ListMailboxes()
	if err != nil {
		return nil, cliError{exit: 4, code: "imap_list_failed", msg: err.Error()}
	}
	res := make([]mailboxInfo, 0, len(boxes))
	for _, b := range boxes {
		id, kind := classifyMailbox(b.Name, b.Flags...)
		res = append(res, mailboxInfo{ID: id, Name: b.Name, Kind: kind})
	}
	return res, nil
}

func (a App) imapTag(r commandRoute, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	switch r.action {
	case "create":
		name := r.stringFlag("name")
		if strings.TrimSpace(name) == "" {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: "--name required"}
		}
		return tagCreateResponse{Tag: tagInfo{Name: name}, Changed: false, Source: "imap"}, false, nil
	case "list", "add", "remove":
	default:
		return nil, false, cliError{exit: 2, code: "usage_error", msg: "unknown tag action: " + r.action}
	}
	c, _, _, err := a.bridgeClient(cfg, st, "")
	if err != nil {
		return nil, false, err
	}
	defer c.Close()
	if r.action == "list" {
		msgs, err := c.ListMessages("INBOX", "ALL")
		if err != nil {
			return nil, false, cliError{exit: 4, code: "imap_tag_list_failed", msg: err.Error()}
		}
		out := r.inventory.tags(sortedUserKeywords(msgs))
		return tagListResponse{Tags: out, Count: len(out), Source: "imap"}, false, nil
	}
	return updateIMAPTag(c, r.stringFlag("message-id"), r.stringFlag("tag"), r.action == "add", g.dryRun)
}

func updateIMAPTag(c *bridge.IMAPClient, messageID, tag string, add, dryRun bool) (any, bool, error) {
	mailbox, uid, err := parseMailboxUID(messageID, "INBOX")
	if err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	if strings.TrimSpace(tag) == "" {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: "--tag required"}
	}
	if err := bridge.ValidateKeyword(tag); err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	if !dryRun {
		if err := c.SetKeyword(mailbox, uid, tag, add); err != nil {
			return nil, false, cliError{exit: 4, code: "imap_tag_update_failed", msg: err.Error()}
		}
	}
	return tagUpdateResponse{MessageID: imapMessageIDForMailbox(mailbox, uid), Tag: tag, Changed: !dryRun, Source: "imap"}, false, nil
}

func isUserKeyword(flag string) bool { return !strings.HasPrefix(flag, "\\") }

func sortedUserKeywords(msgs []bridge.DraftMessage) []string {
	set := map[string]struct{}{}
	for _, m := range msgs {
		for _, f := range m.Flags {
			if !isUserKeyword(f) {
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
