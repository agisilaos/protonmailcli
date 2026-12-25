package bridge

import (
	"slices"
	"strings"
	"testing"
)

func TestIMAPRejectsUnsafeSelectorsBeforeDispatch(t *testing.T) {
	for _, uid := range []string{"0", "-1", "4294967296", "41:42", "41,42", "*", "41 UID STORE 1 +FLAGS (x)", "41\r\nA9999 UID STORE 1 +FLAGS (x)"} {
		for _, method := range []string{"get", "delete", "keyword", "move"} {
			t.Run(method+"/"+uid, func(t *testing.T) {
				err, sent := runIMAPExchange(t, func(c *IMAPClient) error {
					switch method {
					case "get":
						_, err := c.GetDraft(uid)
						return err
					case "delete":
						return c.DeleteDraft(uid)
					case "keyword":
						return c.SetKeyword("INBOX", uid, "safe", true)
					default:
						return c.MoveUID("INBOX", uid, "Drafts")
					}
				}, nil)
				if err == nil || len(sent) != 0 {
					t.Fatalf("invalid UID dispatched: error=%v commands=%q", err, sent)
				}
			})
		}
	}
	for _, tc := range []struct {
		name string
		run  func(*IMAPClient) error
	}{
		{"mailbox", func(c *IMAPClient) error { _, err := c.ListMessages("INBOX\r\nA9999 NOOP", "ALL"); return err }},
		{"destination", func(c *IMAPClient) error { return c.MoveUID("INBOX", "41", "Drafts\nNOOP") }},
		{"criteria", func(c *IMAPClient) error { _, err := c.SearchUIDs("INBOX", "ALL\r\nA9999 NOOP"); return err }},
		{"quote", func(c *IMAPClient) error { _, err := c.SearchUIDs("INBOX", `TEXT "unfinished`); return err }},
		{"literal", func(c *IMAPClient) error { _, err := c.SearchUIDs("INBOX", "TEXT {4}"); return err }},
		{"keyword", func(c *IMAPClient) error { return c.SetKeyword("INBOX", "41", "x)\r\nA9999 NOOP", true) }},
		{"keyword flags", func(c *IMAPClient) error { return c.SetKeyword("INBOX", "41", `\Deleted`, true) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err, sent := runIMAPExchange(t, tc.run, nil)
			if err == nil || len(sent) != 0 {
				t.Fatalf("unsafe selector dispatched: error=%v commands=%q", err, sent)
			}
		})
	}
}

func TestIMAPQuotesMailboxBackslashesAndQuotes(t *testing.T) {
	err, sent := runIMAPExchange(t, func(c *IMAPClient) error { _, err := c.SearchUIDs(`Work\2026 "mail"`, `TEXT "a\\b\"c"`); return err }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(sent) != 2 || sent[0] != `A0001 EXAMINE "Work\\2026 \"mail\""` {
		t.Fatalf("mailbox incorrectly escaped: %q", sent)
	}
}

func TestIMAPDiscoveredMailboxQuotesRoundTrip(t *testing.T) {
	const mailbox = `Projects\2026 "mail"`
	const raw = "Subject: discovered\r\n\r\nbody"
	var boxes []Mailbox
	err, sent := runIMAPExchange(t, func(c *IMAPClient) error {
		var err error
		boxes, err = c.ListMailboxes()
		if err != nil {
			return err
		}
		_, err = c.GetDraft("41")
		return err
	}, func(tag, command string) string {
		if strings.HasPrefix(command, "LIST ") {
			return `* LIST (\Drafts) "/" "Projects\\2026 \"mail\""` + "\r\n" + tag + " OK listed\r\n"
		}
		return syntheticMessageReply(raw)(tag, command)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(boxes) != 1 || boxes[0].Name != mailbox {
		t.Fatalf("mailbox name changed: %q", boxes)
	}
	if len(sent) != 4 || sent[2] != `A0003 EXAMINE "Projects\\2026 \"mail\""` {
		t.Fatalf("discovered mailbox selected incorrectly: %q", sent)
	}
}

func TestIMAPKeywordAtomSearchAndMutation(t *testing.T) {
	for _, keyword := range []string{"work", "phase}2"} {
		t.Run(keyword, func(t *testing.T) {
			err, sent := runIMAPExchange(t, func(c *IMAPClient) error {
				if err := c.SetKeyword("INBOX", "41", keyword, true); err != nil {
					return err
				}
				_, err := c.SearchUIDs("INBOX", "KEYWORD "+keyword)
				return err
			}, nil)
			if err != nil {
				t.Fatalf("valid keyword atom rejected: %v; commands=%q", err, sent)
			}
			if len(sent) != 4 || sent[3] != "A0004 UID SEARCH KEYWORD "+keyword {
				t.Fatalf("incorrect keyword search: %q", sent)
			}
		})
	}
	for _, criteria := range []string{`KEYWORD "work"`, `KEYWORD phase{2`, `KEYWORD \Seen`} {
		err, sent := runIMAPExchange(t, func(c *IMAPClient) error { _, err := c.SearchUIDs("INBOX", criteria); return err }, nil)
		if err == nil || len(sent) != 0 {
			t.Fatalf("invalid keyword search dispatched: %q error=%v commands=%q", criteria, err, sent)
		}
	}
}

func TestDiscoverAtomMailboxNames(t *testing.T) {
	var boxes []Mailbox
	var drafts string
	err, _ := runIMAPExchange(t, func(c *IMAPClient) (err error) {
		boxes, err = c.ListMailboxes()
		if err != nil {
			return err
		}
		drafts, err = c.DraftMailboxName()
		return err
	}, func(tag, command string) string {
		return "* LIST () NIL INBOX\r\n" + `* LIST (\Drafts) "/" Entwuerfe` + "\r\n" + tag + " OK listed\r\n"
	})
	if err != nil || len(boxes) != 2 || boxes[0].Name != "Entwuerfe" || boxes[1].Name != "INBOX" || drafts != "Entwuerfe" {
		t.Fatalf("mailboxes %+v, Drafts %q, error %v", boxes, drafts, err)
	}
}

func TestIMAPReadAfterKeywordUpdateReexaminesMailbox(t *testing.T) {
	err, sent := runIMAPExchange(t, func(c *IMAPClient) error {
		if _, err := c.GetMessage("INBOX", "41"); err != nil {
			return err
		}
		if err := c.SetKeyword("INBOX", "41", "reviewed", true); err != nil {
			return err
		}
		_, err := c.GetMessage("INBOX", "41")
		return err
	}, syntheticMessageReply("Subject: synthetic\r\n\r\nbody"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		`A0001 EXAMINE "INBOX"`,
		"A0002 UID FETCH 41 (UID FLAGS BODY.PEEK[])",
		`A0003 SELECT "INBOX"`,
		"A0004 UID STORE 41 +FLAGS.SILENT (reviewed)",
		`A0005 EXAMINE "INBOX"`,
		"A0006 UID FETCH 41 (UID FLAGS BODY.PEEK[])",
	}
	if !slices.Equal(sent, want) {
		t.Fatalf("commands = %q, want %q", sent, want)
	}
}
