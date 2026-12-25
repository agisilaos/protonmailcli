package bridge

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var ErrAppendRejected = errors.New("IMAP server rejected APPEND")

var ErrAppendUncertain = errors.New("draft append outcome or identity is uncertain; inspect Drafts before retrying")

func (c *IMAPClient) AppendDraft(raw string) (string, error) {
	mb, err := c.DraftMailboxName()
	if err != nil {
		return "", err
	}
	if err := c.selectMailbox(mb); err != nil {
		return "", err
	}
	tag := c.nextTag()
	cmd := fmt.Sprintf("%s APPEND \"%s\" () {%d}\r\n", tag, escape(mb), len(raw))
	c.debugf("C: %s APPEND \"%s\" () {%d}", tag, mb, len(raw))
	if _, err := c.w.WriteString(cmd); err != nil {
		return "", err
	}
	if err := c.w.Flush(); err != nil {
		return "", err
	}
	line, err := c.readAppendReply(tag)
	if err != nil {
		return "", err
	}
	c.debugf("S: %s", line)
	if !strings.HasPrefix(line, "+") {
		if appendRejected(tag, strings.Fields(line)) {
			return "", fmt.Errorf("%w: %s", ErrAppendRejected, line)
		}
		return "", fmt.Errorf("expected IMAP APPEND continuation: %s", line)
	}

	c.debugf("C: [literal %d bytes]", len(raw))
	if _, err := c.w.WriteString(raw + "\r\n"); err != nil {
		return "", fmt.Errorf("%w: %v", ErrAppendUncertain, err)
	}
	if err := c.w.Flush(); err != nil {
		return "", fmt.Errorf("%w: %v", ErrAppendUncertain, err)
	}
	line, err = c.readAppendReply(tag)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrAppendUncertain, err)
	}
	fields := strings.Fields(line)
	if appendRejected(tag, fields) {
		return "", fmt.Errorf("%w: %s", ErrAppendRejected, line)
	}
	// APPENDUID identifies this append even when another client writes concurrently.
	if len(fields) >= 5 && fields[0] == tag && strings.EqualFold(fields[1], "OK") &&
		strings.EqualFold(fields[2], "[APPENDUID") && strings.HasSuffix(fields[4], "]") {
		validity, validityErr := strconv.ParseUint(fields[3], 10, 32)
		uid, uidErr := strconv.ParseUint(strings.TrimSuffix(fields[4], "]"), 10, 32)
		if validityErr == nil && uidErr == nil && validity > 0 && uid > 0 {
			return strconv.FormatUint(uid, 10), nil
		}
	}
	return "", ErrAppendUncertain
}

// APPEND may receive unsolicited status or mailbox updates before either the
// literal continuation or the tagged completion.
func (c *IMAPClient) readAppendReply(tag string) (string, error) {
	for {
		line, err := c.readLine()
		if err != nil {
			return "", err
		}
		if strings.HasPrefix(line, "+") || strings.HasPrefix(line, tag+" ") {
			return line, nil
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "*" && !strings.EqualFold(fields[1], "BYE") && !literalRe.MatchString(line) {
			continue
		}
		// An unsupported literal may leave unread bytes on the connection.
		if c.conn != nil {
			_ = c.conn.Close()
		}
		return "", fmt.Errorf("unexpected IMAP response during APPEND: %s", line)
	}
}

func appendRejected(tag string, fields []string) bool {
	return len(fields) >= 2 && fields[0] == tag && (strings.EqualFold(fields[1], "NO") || strings.EqualFold(fields[1], "BAD"))
}

func (c *IMAPClient) DeleteDraft(uid string) error {
	if err := validateUID(uid); err != nil {
		return err
	}
	lines, err := c.simpleLines("CAPABILITY")
	if err != nil {
		return err
	}
	scopedExpunge := false
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[0] != "*" || !strings.EqualFold(fields[1], "CAPABILITY") {
			continue
		}
		for _, capability := range fields[2:] {
			scopedExpunge = scopedExpunge || strings.EqualFold(capability, "UIDPLUS") || strings.EqualFold(capability, "IMAP4rev2")
		}
	}
	if !scopedExpunge {
		return errors.New("safe draft deletion requires IMAP UIDPLUS or IMAP4rev2 (UID EXPUNGE); no flags were changed")
	}
	mb, err := c.DraftMailboxName()
	if err != nil {
		return err
	}
	if err := c.selectMailbox(mb); err != nil {
		return err
	}
	if err := c.simple(fmt.Sprintf(`UID STORE %s +FLAGS.SILENT (\Deleted)`, uid)); err != nil {
		return err
	}
	return c.simple("UID EXPUNGE " + uid)
}

func (c *IMAPClient) SetKeyword(mailbox, uid, keyword string, add bool) error {
	if err := validateUID(uid); err != nil {
		return err
	}
	if err := ValidateKeyword(keyword); err != nil {
		return err
	}
	if err := c.selectMailbox(mailbox); err != nil {
		return err
	}
	op := "+FLAGS.SILENT"
	if !add {
		op = "-FLAGS.SILENT"
	}
	return c.simple(fmt.Sprintf("UID STORE %s %s (%s)", uid, op, keyword))
}

func (c *IMAPClient) MoveUID(srcMailbox, uid, dstMailbox string) error {
	if err := validateUID(uid); err != nil {
		return err
	}
	if err := validateIMAPString(dstMailbox); err != nil {
		return fmt.Errorf("invalid destination mailbox: %w", err)
	}
	if err := c.selectMailbox(srcMailbox); err != nil {
		return err
	}
	return c.simple(fmt.Sprintf(`UID MOVE %s "%s"`, uid, escape(dstMailbox)))
}
