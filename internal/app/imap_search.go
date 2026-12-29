package app

import (
	"fmt"
	"strconv"
	"strings"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func (a App) cmdSearchIMAP(route commandRoute, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	action, fs, opts := route.action, route.flags, route.search
	if opts == nil {
		// Bare searches skip validation parsing. Unknown actions also reach
		// dispatch unparsed and must preserve their late help and error order.
		fs, opts = newIMAPSearchFlags()
		if data, handled, err := parseFlagSetWithHelp(fs, route.args, g, "search "+action, a.Stdout); handled || err != nil {
			return data, false, err
		}
	}
	if flagWasSet(fs, "mailbox") {
		if action == "drafts" {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: "--mailbox is only supported for search messages"}
		}
		if opts.mailbox == "" {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: "--mailbox requires a mailbox name"}
		}
	}
	c, _, _, err := a.bridgeClient(cfg, st, "")
	if err != nil {
		return nil, false, err
	}
	defer c.Close()
	criteria, err := buildIMAPCriteria(opts.query, opts.subject, opts.from, opts.to, opts.hasTag, opts.unread, opts.sinceID, opts.after, opts.before)
	if err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	if action == "drafts" {
		mailbox, err := c.DraftMailboxName()
		if err != nil {
			return nil, false, cliError{exit: 4, code: "imap_search_failed", msg: err.Error()}
		}
		items, err := route.readMatches(c, mailbox, criteria)
		if err != nil {
			return nil, false, cliError{exit: 4, code: "imap_search_failed", msg: err.Error()}
		}
		if route.plan != nil {
			return route.imapView(items, mailbox, opts.sinceID), false, nil
		}
		return draftPage(items, mailbox, opts.sinceID, opts.cursor, opts.limit, false), false, nil
	}
	if action != "messages" {
		return nil, false, cliError{exit: 2, code: "usage_error", msg: "search supports messages|drafts"}
	}
	targetMailbox := "INBOX"
	if opts.mailbox != "" {
		boxes, err := c.ListMailboxes()
		if err != nil {
			return nil, false, cliError{exit: 4, code: "imap_search_failed", msg: err.Error()}
		}
		mailboxes := make([]mailboxInfo, 0, len(boxes))
		for _, box := range boxes {
			id, kind := classifyMailbox(box.Name, box.Flags...)
			mailboxes = append(mailboxes, mailboxInfo{ID: id, Name: box.Name, Kind: kind})
		}
		mailbox, _, ambiguous, err := resolveMailboxQuery(mailboxes, opts.mailbox)
		if err != nil {
			return nil, false, mailboxResolutionError(err, ambiguous, "--mailbox")
		}
		targetMailbox = mailbox.Name
	}
	items, err := route.readMatches(c, targetMailbox, criteria)
	if err != nil {
		return nil, false, cliError{exit: 4, code: "imap_search_failed", msg: err.Error()}
	}
	if route.plan != nil {
		return route.imapView(items, targetMailbox, opts.sinceID), false, nil
	}
	return messagePage(items, targetMailbox, opts.sinceID, opts.cursor, opts.limit), false, nil
}

func buildIMAPCriteria(query, subject, from, to, hasTag string, unread bool, sinceID, after, before string) (string, error) {
	// Reject controls even at the edges, before trimming or reporting other errors.
	for _, value := range []string{query, subject, from, to, hasTag, sinceID, after, before} {
		for i := 0; i < len(value); i++ {
			if value[i] < 32 || value[i] == 127 {
				return "", fmt.Errorf("search fields must not contain control characters")
			}
		}
	}
	parts := make([]string, 0, 9)
	for _, field := range [...]struct{ key, value string }{
		{"TEXT", query}, {"SUBJECT", subject}, {"FROM", from}, {"TO", to},
	} {
		if field.value == "" {
			continue
		}
		if value := escapeSearch(field.value); value != "" {
			parts = append(parts, field.key+` "`+value+`"`)
		}
	}
	if tag := strings.TrimSpace(hasTag); tag != "" {
		if err := bridge.ValidateKeyword(tag); err != nil {
			return "", err
		}
		parts = append(parts, "KEYWORD "+tag)
	}
	if unread {
		parts = append(parts, "UNSEEN")
	}
	if id := strings.TrimSpace(sinceID); id != "" {
		n, err := strconv.Atoi(id)
		if err != nil || n <= 0 {
			return "", fmt.Errorf("invalid since-id %q (expected positive integer)", sinceID)
		}
		parts = append(parts, fmt.Sprintf("UID %d:*", n))
	}
	if d, ok, err := parseDateInput(after); err != nil {
		return "", err
	} else if ok {
		parts = append(parts, "SINCE "+d.Format("02-Jan-2006"))
	}
	if d, ok, err := parseDateInput(before); err != nil {
		return "", err
	} else if ok {
		parts = append(parts, "BEFORE "+d.Format("02-Jan-2006"))
	}
	if len(parts) == 0 {
		return "ALL", nil
	}
	return strings.Join(parts, " "), nil
}

var searchEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`)

func escapeSearch(s string) string {
	s = strings.TrimSpace(s)
	if strings.IndexByte(s, '\\') < 0 && strings.IndexByte(s, '"') < 0 {
		return s
	}
	return searchEscaper.Replace(s)
}
