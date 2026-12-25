package bridge

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestListMessagesPreservesUnreadState(t *testing.T) {
	seen := false
	raw := "Subject: unread\r\n\r\nmessage"
	err, sent := runIMAPExchange(t, func(c *IMAPClient) error {
		for i := 0; i < 2; i++ {
			messages, err := c.ListMessages("INBOX", "UNSEEN")
			if err != nil {
				return err
			}
			if len(messages) != 1 {
				return fmt.Errorf("read-only search %d returned %d unread messages, want 1", i+1, len(messages))
			}
		}
		return nil
	}, func(tag, command string) string {
		if strings.HasPrefix(command, "UID SEARCH") && seen {
			return "* SEARCH\r\n" + tag + " OK searched\r\n"
		}
		if strings.HasPrefix(command, "UID FETCH") && !strings.Contains(command, "BODY.PEEK[]") {
			seen = true
		}
		return syntheticMessageReply(raw)(tag, command)
	})
	if err != nil || seen {
		t.Fatalf("read-only fetch marked message seen: error=%v seen=%v commands=%q", err, seen, sent)
	}
}

func TestGetDraftDistinguishesMissingMessageFromBackendFailure(t *testing.T) {
	for _, status := range []string{"OK", "NO", "BAD"} {
		t.Run(status, func(t *testing.T) {
			err, _ := runIMAPExchange(t, func(c *IMAPClient) error { _, err := c.GetDraft("41"); return err }, func(tag, command string) string {
				if strings.HasPrefix(command, "UID FETCH") {
					return tag + " " + status + " synthetic reply\r\n"
				}
				return ""
			})
			if err == nil || errors.Is(err, ErrMessageNotFound) != (status == "OK") {
				t.Fatalf("status %s: incorrect absence classification: %v", status, err)
			}
		})
	}
}

func TestGetDraftExistingEmptyBodyIsNotMissing(t *testing.T) {
	for _, fieldsOnly := range []bool{false, true} {
		t.Run(fmt.Sprint(fieldsOnly), func(t *testing.T) {
			err, _ := runIMAPExchange(t, func(c *IMAPClient) error { _, err := c.GetDraft("41"); return err }, func(tag, command string) string {
				if fieldsOnly && strings.HasPrefix(command, "UID FETCH") {
					return "* 1 FETCH (UID 41 FLAGS ())\r\n" + tag + " OK fetched\r\n"
				}
				return syntheticMessageReply("")(tag, command)
			})
			if err == nil || errors.Is(err, ErrMessageNotFound) {
				t.Fatalf("existing empty message must fail decoding, not become missing: %v", err)
			}
		})
	}
}

func TestGetDraftIgnoresUnrelatedFetchResponses(t *testing.T) {
	const raw = "Subject: requested\r\n\r\nrequested body"
	const other = "Subject: unrelated\r\n\r\nunrelated body"
	requested := fmt.Sprintf("* 1 FETCH (UID 41 FLAGS () BODY[] {%d}\r\n%s)\r\n", len(raw), raw)
	unrelated := fmt.Sprintf("* 2 FETCH (UID 99 FLAGS (\\Seen) BODY[] {%d}\r\n%s)\r\n", len(other), other)
	for _, tc := range []struct {
		name, fetch string
		missing     bool
	}{
		{"absent with unrelated flags", "* 2 FETCH (UID 99 FLAGS (\\Seen))\r\n", true},
		{"absent with no UID notification", "* 2 FETCH (FLAGS (\\Seen))\r\n", true},
		{"absent with UID-like keywords", "* 2 FETCH (FLAGS (UID 41))\r\n", true},
		{"absent with unrelated body", unrelated, true},
		{"present followed by unrelated flags", requested + "* 2 FETCH (UID 99 FLAGS (\\Seen))\r\n", false},
		{"present followed by unrelated body", requested + unrelated, false},
		{"UID after literal", fmt.Sprintf("* 1 FETCH (BODY[] {%d}\r\n%s UID 41 FLAGS ())\r\n", len(raw), raw), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var message DraftMessage
			err, _ := runIMAPExchange(t, func(c *IMAPClient) error { var err error; message, err = c.GetDraft("41"); return err }, func(tag, command string) string {
				if strings.HasPrefix(command, "UID FETCH") {
					return tc.fetch + tag + " OK fetched\r\n"
				}
				return ""
			})
			if tc.missing {
				if !errors.Is(err, ErrMessageNotFound) {
					t.Fatalf("unrelated response changed requested UID absence: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if message.Body != "requested body" || message.Subject != "requested" || len(message.Flags) != 0 {
				t.Fatalf("requested message replaced by unrelated FETCH: %+v", message)
			}
		})
	}
}

func TestGetDraftAcceptsCaseInsensitiveFetchItems(t *testing.T) {
	const raw = "Subject: case\r\n\r\nbody"
	for _, keyword := range []string{"FETCH", "fetch", "fEtCh"} {
		t.Run(keyword, func(t *testing.T) {
			var message DraftMessage
			err, _ := runIMAPExchange(t, func(c *IMAPClient) error { var err error; message, err = c.GetDraft("41"); return err }, func(tag, command string) string {
				if strings.HasPrefix(command, "UID FETCH") {
					return fmt.Sprintf("* 1 %s (uid 41 flags (work) BODY[] {%d}\r\n%s)\r\n* 2 %s (flags (UID 41))\r\n%s OK fetched\r\n", keyword, len(raw), raw, keyword, tag)
				}
				return ""
			})
			if err != nil || message.Body != "body" || len(message.Flags) != 1 || message.Flags[0] != "work" {
				t.Fatalf("case-insensitive FETCH items changed result: message=%+v error=%v", message, err)
			}
		})
	}
}
