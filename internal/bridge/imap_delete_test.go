package bridge

import (
	"strings"
	"testing"
)

func TestDeleteDraftDeletesOnlyRequestedUID(t *testing.T) {
	deleted := map[string]bool{"99": true}
	expunged := map[string]bool{}
	err, sent := runIMAPExchange(t, func(c *IMAPClient) error { return c.DeleteDraft("41") }, func(tag, command string) string {
		switch command {
		case "CAPABILITY":
			return "* CAPABILITY IMAP4rev1 UIDPLUS\r\n" + tag + " OK capabilities\r\n"
		case `UID STORE 41 +FLAGS.SILENT (\Deleted)`:
			deleted["41"] = true
		case "UID EXPUNGE 41":
			if deleted["41"] {
				expunged["41"] = true
			}
		case "EXPUNGE":
			for uid := range deleted {
				expunged[uid] = true
			}
		default:
			if strings.HasPrefix(command, "UID STORE") {
				return tag + " BAD invalid flags\r\n"
			}
		}
		return ""
	})
	if err != nil {
		t.Fatalf("valid draft delete failed: %v; commands=%q", err, sent)
	}
	if !expunged["41"] || expunged["99"] {
		t.Fatalf("unexpected deletions: %v; commands=%q", expunged, sent)
	}
}

func TestDeleteDraftWithoutUIDPLUSDoesNotMarkOrExpunge(t *testing.T) {
	err, sent := runIMAPExchange(t, func(c *IMAPClient) error { return c.DeleteDraft("41") }, nil)
	if err == nil {
		t.Fatal("delete without scoped expunge support succeeded")
	}
	for _, command := range sent {
		if strings.Contains(command, "STORE") || strings.Contains(command, "EXPUNGE") {
			t.Fatalf("mutated without safe deletion support: %q", sent)
		}
	}
}

func TestDeleteDraftSupportsIMAP4rev2ScopedExpunge(t *testing.T) {
	var expunged bool
	err, sent := runIMAPExchange(t, func(c *IMAPClient) error { return c.DeleteDraft("41") }, func(tag, command string) string {
		switch command {
		case "CAPABILITY":
			return "* CAPABILITY IMAP4rev2\r\n" + tag + " OK capabilities\r\n"
		case "UID EXPUNGE 41":
			expunged = true
		case "EXPUNGE":
			return tag + " BAD mailbox-wide expunge forbidden\r\n"
		}
		return ""
	})
	if err != nil || !expunged {
		t.Fatalf("IMAP4rev2 scoped deletion rejected: error=%v commands=%q", err, sent)
	}
}
