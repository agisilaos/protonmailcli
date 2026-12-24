package bridge

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Mailbox struct {
	Name  string
	Flags []string
}

func (c *IMAPClient) ListMailboxes() ([]Mailbox, error) {
	boxes, err := c.listMailboxRows()
	if err != nil {
		return nil, err
	}
	sort.SliceStable(boxes, func(i, j int) bool { return boxes[i].Name < boxes[j].Name })
	unique := boxes[:0]
	for _, box := range boxes {
		if len(unique) == 0 || unique[len(unique)-1].Name != box.Name {
			unique = append(unique, Mailbox{Name: box.Name})
		}
		merged := &unique[len(unique)-1]
		for _, flag := range box.Flags {
			if !merged.hasFlag(flag) {
				merged.Flags = append(merged.Flags, flag)
			}
		}
	}
	return unique, nil
}

func (m Mailbox) hasFlag(flag string) bool {
	return slices.ContainsFunc(m.Flags, func(f string) bool { return strings.EqualFold(f, flag) })
}

// Flags, delimiter, mailbox name (quoted, literal, or atom), then optional LIST extensions.
var listMailboxRe = regexp.MustCompile(`(?i)^\* LIST \(([^)]*)\) (?:NIL|"(?:\\.|[^"\\])*") (?:"((?:\\["\\]|[^"\\])*)"|\{([0-9]+)\}|([^\s(){"]+))(.*)$`)

// Keep wire order for special-use selection; consume literal bytes before reading
// the next protocol line. An incomplete listing cannot establish draft identity.
func (c *IMAPClient) listMailboxRows() ([]Mailbox, error) {
	boxes := []Mailbox{}
	err := c.commandLines(`LIST "" "*"`, func(line string) error {
		words := strings.Fields(line)
		if len(words) < 2 || words[0] != "*" || !strings.EqualFold(words[1], "LIST") {
			if len(words) > 1 && words[0] == "*" && literalRe.MatchString(line) {
				return errors.New("unsupported literal in response to LIST")
			}
			return nil
		}
		box, err := c.readListedMailbox(line)
		if err != nil {
			return err
		}
		boxes = append(boxes, box)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return boxes, nil
}

func (c *IMAPClient) readListedMailbox(line string) (Mailbox, error) {
	fields := listMailboxRe.FindStringSubmatch(line)
	if fields == nil {
		return Mailbox{}, errors.New("invalid IMAP LIST mailbox row")
	}
	name := fields[4]
	tail := fields[5]
	if fields[3] != "" {
		size, err := strconv.ParseUint(fields[3], 10, 32)
		if err != nil || tail != "" {
			return Mailbox{}, errors.New("invalid IMAP LIST mailbox literal")
		}
		var literal strings.Builder
		if _, err := io.CopyN(&literal, c.r, int64(size)); err != nil {
			return Mailbox{}, fmt.Errorf("read IMAP LIST mailbox literal: %w", err)
		}
		name = literal.String()
		tail, err = c.readLine()
		if err != nil {
			return Mailbox{}, err
		}
	} else if name == "" {
		name = unescapeIMAPQuoted(fields[2])
	}
	if tail != "" && (!strings.HasPrefix(tail, " (") || !strings.HasSuffix(tail, ")")) {
		return Mailbox{}, errors.New("unsupported IMAP LIST mailbox data")
	}
	if name == "" || !utf8.ValidString(name) || validateIMAPString(name) != nil {
		return Mailbox{}, errors.New("unsupported IMAP LIST mailbox name")
	}
	return Mailbox{Name: name, Flags: strings.Fields(fields[1])}, nil
}

var quotedNameDecoder = strings.NewReplacer(`\"`, `"`, `\\`, `\`)

func unescapeIMAPQuoted(value string) string {
	if strings.IndexByte(value, '\\') < 0 {
		return value
	}
	return quotedNameDecoder.Replace(value)
}

// Cache only the untagged command text. Each call still needs a fresh
// tag and server response, even when the mailbox name is unchanged.
type mailboxCommands struct {
	examine, selectWrite mailboxCommand
}
type mailboxCommand struct {
	name, text string
}

func (c *IMAPClient) prepareMailboxCommand(mailbox string, write bool) (string, error) {
	slot, prefix := &c.mailboxCommands.examine, `EXAMINE "`
	if write {
		slot, prefix = &c.mailboxCommands.selectWrite, `SELECT "`
	}
	if slot.name == mailbox && slot.text != "" {
		return slot.text, nil
	}
	if err := validateIMAPString(mailbox); err != nil {
		return "", fmt.Errorf("invalid mailbox: %w", err)
	}
	text := prefix + escape(mailbox) + `"`
	*slot = mailboxCommand{name: mailbox, text: text}
	return text, nil
}

func (c *IMAPClient) examineMailbox(mailbox string) error {
	cmd, err := c.prepareMailboxCommand(mailbox, false)
	if err != nil {
		return err
	}
	return c.simple(cmd)
}

func (c *IMAPClient) selectMailbox(mailbox string) error {
	cmd, err := c.prepareMailboxCommand(mailbox, true)
	if err != nil {
		return err
	}
	return c.simple(cmd)
}
