package app

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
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

type draftCreateItem struct {
	To             []string `json:"to"`
	Subject        string   `json:"subject"`
	Body           string   `json:"body,omitempty"`
	BodyFile       string   `json:"body_file,omitempty"`
	IdempotencyKey string   `json:"idempotency_key,omitempty"`
	bodyProvided   bool
	fileProvided   bool
}

func (it *draftCreateItem) UnmarshalJSON(data []byte) error {
	type plainItem draftCreateItem
	var decoded plainItem
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	var fields struct {
		Body     json.RawMessage `json:"body"`
		BodyFile json.RawMessage `json:"body_file"`
	}
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	*it = draftCreateItem(decoded)
	it.bodyProvided = fields.Body != nil
	it.fileProvided = fields.BodyFile != nil
	return nil
}

func (it draftCreateItem) bodySourceError() error {
	if (it.bodyProvided || it.Body != "") && (it.fileProvided || it.BodyFile != "") {
		return fmt.Errorf("provide only one of body or body_file")
	}
	return nil
}

func loadDraftItemBody(it draftCreateItem) (string, error) {
	if err := it.bodySourceError(); err != nil {
		return "", err
	}
	return loadBody(it.Body, it.BodyFile, false)
}

type sendManyItem struct {
	DraftID        string `json:"draft_id"`
	ConfirmSend    string `json:"confirm_send"`
	IdempotencyKey string `json:"idempotency_key,omitempty"`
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

func cmdSearchIMAP(action string, args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	fs, opts := newIMAPSearchFlags()
	if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "search "+action, runtimeStdout); err != nil {
		return nil, false, err
	} else if handled {
		return helpData, false, nil
	}
	if flagWasSet(fs, "mailbox") {
		if action == "drafts" {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: "--mailbox is only supported for search messages"}
		}
		if opts.mailbox == "" {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: "--mailbox requires a mailbox name"}
		}
	}
	c, _, _, err := bridgeClient(cfg, st, "")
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
		items, err := c.ListMessages(mailbox, criteria)
		if err != nil {
			return nil, false, cliError{exit: 4, code: "imap_search_failed", msg: err.Error()}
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
	items, err := c.ListMessages(targetMailbox, criteria)
	if err != nil {
		return nil, false, cliError{exit: 4, code: "imap_search_failed", msg: err.Error()}
	}
	return messagePage(items, targetMailbox, opts.sinceID, opts.cursor, opts.limit), false, nil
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

func buildIMAPCriteria(query, subject, from, to, hasTag string, unread bool, sinceID, after, before string) (string, error) {
	for _, value := range []string{query, subject, from, to, hasTag, sinceID, after, before} {
		for _, c := range value {
			if c < 32 || c == 127 {
				return "", fmt.Errorf("search fields must not contain control characters")
			}
		}
	}
	parts := []string{}
	if strings.TrimSpace(query) != "" {
		parts = append(parts, fmt.Sprintf(`TEXT "%s"`, escapeSearch(query)))
	}
	if strings.TrimSpace(subject) != "" {
		parts = append(parts, fmt.Sprintf(`SUBJECT "%s"`, escapeSearch(subject)))
	}
	if strings.TrimSpace(from) != "" {
		parts = append(parts, fmt.Sprintf(`FROM "%s"`, escapeSearch(from)))
	}
	if strings.TrimSpace(to) != "" {
		parts = append(parts, fmt.Sprintf(`TO "%s"`, escapeSearch(to)))
	}
	if strings.TrimSpace(hasTag) != "" {
		if err := bridge.ValidateKeyword(strings.TrimSpace(hasTag)); err != nil {
			return "", err
		}
		parts = append(parts, "KEYWORD "+strings.TrimSpace(hasTag))
	}
	if unread {
		parts = append(parts, "UNSEEN")
	}
	if strings.TrimSpace(sinceID) != "" {
		n, err := strconv.Atoi(strings.TrimSpace(sinceID))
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

func escapeSearch(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(strings.TrimSpace(s))
}

func loadDraftCreateManifest(path string, fromStdin bool) ([]draftCreateItem, error) {
	b, err := readManifest(path, fromStdin)
	if err != nil {
		return nil, err
	}
	var items []draftCreateItem
	if err := json.Unmarshal(b, &items); err != nil {
		return nil, err
	}
	return items, nil
}

func loadSendManyManifest(path string, fromStdin bool) ([]sendManyItem, error) {
	b, err := readManifest(path, fromStdin)
	if err != nil {
		return nil, err
	}
	var items []sendManyItem
	if err := json.Unmarshal(b, &items); err != nil {
		return nil, err
	}
	return items, nil
}

func readManifest(path string, fromStdin bool) ([]byte, error) {
	if fromStdin || path == "-" {
		return readAllStdinFn()
	}
	return os.ReadFile(path)
}

func usageForFlagSet(fs *flag.FlagSet) string {
	var b bytes.Buffer
	prev := fs.Output()
	fs.SetOutput(&b)
	fs.PrintDefaults()
	fs.SetOutput(prev)
	return strings.TrimRight("Usage of "+fs.Name()+":\n"+b.String(), "\n") + "\n\n" + commandHelpNotes(fs.Name())
}
