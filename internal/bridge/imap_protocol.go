package bridge

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

var literalRe = regexp.MustCompile(`\{(\d+)\}\r?$`)

func (c *IMAPClient) simple(cmd string) error {
	_, err := c.simpleLines(cmd)
	return err
}

func (c *IMAPClient) simpleLines(cmd string) ([]string, error) {
	var lines []string
	err := c.commandLines(cmd, func(line string) error {
		lines = append(lines, line)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return lines, nil
}

func (c *IMAPClient) commandLines(cmd string, visit func(string) error) error {
	tag := c.nextTag()
	if _, err := fmt.Fprintf(c.w, "%s %s\r\n", tag, cmd); err != nil {
		return err
	}
	if err := c.w.Flush(); err != nil {
		return err
	}
	c.debugf("C: %s %s", tag, cmd)
	for {
		line, err := c.readLine()
		if err != nil {
			return err
		}
		if err := visit(line); err != nil {
			// A failed decoder can leave unread literal bytes and a tagged reply.
			if c.conn != nil {
				_ = c.conn.Close()
			}
			return err
		}
		switch taggedStatus(line, tag) {
		case "OK":
			return nil
		case "NO", "BAD":
			return fmt.Errorf("imap command failed: %s", line)
		}
	}
}

func taggedStatus(line, tag string) string {
	replyTag, response, tagged := strings.Cut(line, " ")
	if !tagged || replyTag != tag {
		return ""
	}
	status, _, _ := strings.Cut(response, " ")
	return strings.ToUpper(status)
}

func (c *IMAPClient) nextTag() string {
	t := fmt.Sprintf("A%04d", c.tag)
	c.tag++
	return t
}

func (c *IMAPClient) readLine() (string, error) {
	line, err := c.r.ReadString('\n')
	if err != nil {
		return "", err
	}
	out := strings.TrimRight(line, "\r\n")
	c.debugf("S: %s", out)
	return out, nil
}

var imapEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`)

func escape(s string) string {
	if strings.IndexByte(s, '\\') < 0 && strings.IndexByte(s, '"') < 0 {
		return s
	}
	return imapEscaper.Replace(s)
}

func (c *IMAPClient) debugf(format string, args ...interface{}) {
	if !c.debug {
		return
	}
	fmt.Fprintf(os.Stderr, "imap-debug: "+format+"\n", args...)
}

func validateUID(uid string) error {
	if len(uid) == 0 || uid[0] < '1' || uid[0] > '9' {
		return fmt.Errorf("invalid UID %q: expected one positive 32-bit integer", uid)
	}
	for _, ch := range uid {
		if ch < '0' || ch > '9' {
			return fmt.Errorf("invalid UID %q: expected one positive 32-bit integer", uid)
		}
	}
	if _, err := strconv.ParseUint(uid, 10, 32); err != nil {
		return fmt.Errorf("invalid UID %q: expected one positive 32-bit integer", uid)
	}
	return nil
}

func validateIMAPString(value string) error {
	for _, ch := range value {
		if ch < 32 || ch == 127 {
			return errors.New("control characters are not allowed")
		}
	}
	return nil
}

func validateIMAPAtom(value string) error {
	if value == "" {
		return errors.New("empty atom")
	}
	for _, ch := range value {
		if ch <= 32 || ch >= 127 || strings.ContainsRune(`(){%*"\]`, ch) {
			return errors.New("expected an IMAP atom")
		}
	}
	return nil
}

// ValidateKeyword accepts a user-defined IMAP flag atom, excluding system flags.
func ValidateKeyword(keyword string) error {
	if err := validateIMAPAtom(keyword); err != nil {
		return fmt.Errorf("invalid IMAP keyword: %w", err)
	}
	return nil
}
