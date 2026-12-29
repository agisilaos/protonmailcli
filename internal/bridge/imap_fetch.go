package bridge

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type DraftMessage struct {
	UID        string
	Mailbox    string
	From       string
	To         []string
	Subject    string
	Body       string
	Date       time.Time
	Flags      []string
	MessageID  string
	InReplyTo  string
	References string
}

var ErrMessageNotFound = errors.New("message not found")

var (
	uidRe   = regexp.MustCompile(`(?i)UID\s+(\d+)`)
	flagsRe = regexp.MustCompile(`(?i)FLAGS\s+\(([^)]*)\)`)
)

func (c *IMAPClient) ListDrafts() ([]DraftMessage, error) {
	mb, err := c.DraftMailboxName()
	if err != nil {
		return nil, err
	}
	return c.ListMessages(mb, "ALL")
}

func (c *IMAPClient) GetDraft(uid string) (DraftMessage, error) {
	if err := validateUID(uid); err != nil {
		return DraftMessage{}, err
	}
	mb, err := c.DraftMailboxName()
	if err != nil {
		return DraftMessage{}, err
	}
	return c.GetMessage(mb, uid)
}

type fetchKind uint8

const (
	fullMessage fetchKind = iota
	followUpHeaders
)

// GetMessage fetches a known UID from its exact mailbox without a SEARCH or
// special-use mailbox lookup.
func (c *IMAPClient) GetMessage(mailbox, uid string) (DraftMessage, error) {
	return c.getMessage(mailbox, uid, fullMessage)
}

// GetFollowUpSource reads only the recipient, subject and threading headers
// used for preview, draft creation and receipt verification.
func (c *IMAPClient) GetFollowUpSource(mailbox, uid string) (DraftMessage, error) {
	return c.getMessage(mailbox, uid, followUpHeaders)
}

func (c *IMAPClient) getMessage(mailbox, uid string, kind fetchKind) (DraftMessage, error) {
	if err := validateUID(uid); err != nil {
		return DraftMessage{}, err
	}
	if err := c.examineMailbox(mailbox); err != nil {
		return DraftMessage{}, err
	}
	return c.fetchUID(mailbox, uid, kind)
}

func (c *IMAPClient) ListMessages(mailbox, criteria string) ([]DraftMessage, error) {
	msgs, err := c.FetchMatches(mailbox, criteria)
	if err != nil {
		return nil, err
	}
	sort.Slice(msgs, func(i, j int) bool { return uidInt(msgs[i].UID) < uidInt(msgs[j].UID) })
	return msgs, nil
}

// FetchMatches returns decoded messages in server SEARCH order. Clients
// that do their own stable sort need the original order of repeated UIDs.
func (c *IMAPClient) FetchMatches(mailbox, criteria string) ([]DraftMessage, error) {
	uids, err := c.SearchUIDs(mailbox, criteria)
	if err != nil {
		return nil, err
	}
	msgs := make([]DraftMessage, 0, len(uids))
	for _, uid := range uids {
		m, err := c.fetchUID(mailbox, uid, fullMessage)
		if err != nil {
			return nil, fmt.Errorf("fetch message UID %s from mailbox %q: %w", uid, mailbox, err)
		}
		msgs = append(msgs, m)
	}
	return msgs, nil
}

func (c *IMAPClient) fetchUID(mailbox, uid string, kind fetchKind) (DraftMessage, error) {
	if err := validateUID(uid); err != nil {
		return DraftMessage{}, err
	}
	fields := "(UID FLAGS BODY.PEEK[])"
	if kind == followUpHeaders {
		fields = "(UID BODY.PEEK[HEADER.FIELDS (FROM TO SUBJECT MESSAGE-ID REFERENCES)])"
	}
	tag := c.nextTag()
	cmd := fmt.Sprintf("%s UID FETCH %s %s\r\n", tag, uid, fields)
	if _, err := c.w.WriteString(cmd); err != nil {
		return DraftMessage{}, err
	}
	if err := c.w.Flush(); err != nil {
		return DraftMessage{}, err
	}
	var raw []byte
	var flags []string
	fetched := false
	for {
		line, err := c.readLine()
		if err != nil {
			return DraftMessage{}, err
		}
		if strings.HasPrefix(line, "*") && strings.Contains(strings.ToUpper(line), "FETCH") {
			metadata := line
			var messageRaw []byte
			hasLiteral := false
			if lm := literalRe.FindStringSubmatch(line); len(lm) == 2 {
				n, err := strconv.Atoi(lm[1])
				if err != nil {
					return DraftMessage{}, fmt.Errorf("invalid FETCH literal size: %w", err)
				}
				messageRaw = make([]byte, n)
				if _, err := io.ReadFull(c.r, messageRaw); err != nil {
					return DraftMessage{}, err
				}
				suffix, err := c.readLine()
				if err != nil {
					return DraftMessage{}, err
				}
				metadata += " " + suffix
				hasLiteral = true
			}
			// Unsolicited flag updates may concern another UID or omit UID.
			// UID can precede or follow the body literal in a FETCH response.
			um := uidRe.FindStringSubmatch(flagsRe.ReplaceAllString(metadata, ""))
			if len(um) != 2 || um[1] != uid {
				continue
			}
			fetched = true
			if fm := flagsRe.FindStringSubmatch(metadata); len(fm) == 2 {
				flags = strings.Fields(strings.TrimSpace(fm[1]))
			}
			if hasLiteral {
				raw = messageRaw
			}
			continue
		}
		switch taggedStatus(line, tag) {
		case "OK":
			if !fetched {
				return DraftMessage{}, ErrMessageNotFound
			}
			msg, err := parseRawMessage(raw, kind == fullMessage)
			if err != nil {
				return DraftMessage{}, err
			}
			msg.UID = uid
			msg.Mailbox = mailbox
			msg.Flags = flags
			return msg, nil
		case "NO", "BAD":
			return DraftMessage{}, fmt.Errorf("imap fetch failed: %s", line)
		}
	}
}

func uidInt(uid string) int {
	n, err := strconv.Atoi(strings.TrimSpace(uid))
	if err != nil {
		return 0
	}
	return n
}
