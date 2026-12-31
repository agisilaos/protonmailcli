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
	ToUnparsed bool `json:"-"`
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
	var msg DraftMessage
	decodeErr := errEmptyMessage
	var flags []string
	fetched := false
	for {
		line, err := c.readLine()
		if err != nil {
			return DraftMessage{}, err
		}
		if strings.HasPrefix(line, "*") && strings.Contains(strings.ToUpper(line), "FETCH") {
			metadata := line
			responseUID := fetchResponseUID(line)
			var candidate DraftMessage
			var candidateErr error
			hasLiteral := false
			if lm := literalRe.FindStringSubmatch(line); len(lm) == 2 {
				n, err := strconv.Atoi(lm[1])
				if err != nil {
					return DraftMessage{}, fmt.Errorf("invalid FETCH literal size: %w", err)
				}
				literal := &fetchLiteral{LimitedReader: io.LimitedReader{R: c.r, N: int64(n)}}
				if responseUID == "" || responseUID == uid {
					candidate, candidateErr = readMessage(literal, kind == fullMessage)
				}
				// Parsing may stop early. Finish exactly this literal before
				// reading the suffix, even on a MIME error or unrelated UID.
				if err := literal.finish(n); err != nil {
					return DraftMessage{}, err
				}
				suffix, err := c.readLine()
				if err != nil {
					return DraftMessage{}, err
				}
				metadata += " " + suffix
				if responseUID == "" {
					responseUID = fetchResponseUID(metadata)
				}
				hasLiteral = true
			}
			// Unsolicited flag updates may concern another UID or omit UID.
			// UID can precede or follow the body literal in a FETCH response.
			if responseUID != uid {
				continue
			}
			fetched = true
			if fm := flagsRe.FindStringSubmatch(metadata); len(fm) == 2 {
				flags = strings.Fields(strings.TrimSpace(fm[1]))
			}
			if hasLiteral {
				msg, decodeErr = candidate, candidateErr
			}
			continue
		}
		switch taggedStatus(line, tag) {
		case "OK":
			if !fetched {
				return DraftMessage{}, ErrMessageNotFound
			}
			if decodeErr != nil {
				return DraftMessage{}, decodeErr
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

func fetchResponseUID(metadata string) string {
	// Keywords inside FLAGS can themselves look like "UID 41".
	if match := uidRe.FindStringSubmatch(flagsRe.ReplaceAllString(metadata, "")); len(match) == 2 {
		return match[1]
	}
	return ""
}

// A parser may wrap or suppress a transport error. Keep it separate from
// candidate decoding errors, which only matter for a matching UID and tagged OK.
type fetchLiteral struct {
	io.LimitedReader
	err error
}

func (l *fetchLiteral) Len() int { return int(l.N) }

func (l *fetchLiteral) Read(p []byte) (int, error) {
	if l.err != nil {
		return 0, l.err
	}
	n, err := l.LimitedReader.Read(p)
	if l.N > 0 {
		l.err = err
	}
	return n, err
}

func (l *fetchLiteral) finish(size int) error {
	if l.N > 0 && l.err == nil {
		// Read records premature EOF even though io.Copy treats it as success.
		if _, err := io.Copy(io.Discard, l); err != nil {
			return err
		}
	}
	if l.err == io.EOF && l.N < int64(size) {
		return io.ErrUnexpectedEOF
	}
	return l.err
}

func uidInt(uid string) int {
	n, err := strconv.Atoi(strings.TrimSpace(uid))
	if err != nil {
		return 0
	}
	return n
}
