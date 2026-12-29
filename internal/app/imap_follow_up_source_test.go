package app

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestFollowUpFetchesOnlySourceHeaders(t *testing.T) {
	const raw = "From: Me <synthetic@example.invalid>\r\n" +
		"To: Alice <a@example.invalid>,\r\n b@example.invalid\r\n" +
		"Subject: =?UTF-8?Q?caf=C3=A9?=\r\n" +
		"Message-ID: <parent@example.invalid>\r\n" +
		"References: <root@example.invalid>\r\n\t<earlier@example.invalid> <root@example.invalid>\r\n" +
		"Content-Type: multipart/mixed; boundary=broken\r\n\r\n--broken\r\n\r\nbad"
	s := &workflowServer{raw: raw}
	base := imapCommandArgs(t, newWorkflowServer(t, s))
	cmd := []string{"message", "follow-up", "--message-id", "imap:Project:2026:77", "--body", "reply", "--idempotency-key", "once"}
	code, out := runWorkflow(t, append(append(slices.Clone(base), "--dry-run"), cmd...), "")
	var reply struct{ Data messageFollowUpPlanResponse }
	if err := json.Unmarshal([]byte(out), &reply); code != 0 || err != nil {
		t.Fatalf("preview exit %d: %s (%v)", code, out, err)
	}
	d := reply.Data
	if !d.DryRun || d.Subject != "Re: café" ||
		!slices.Equal(d.To, []string{"a@example.invalid", "b@example.invalid"}) || d.ThreadInReplyTo != "<parent@example.invalid>" ||
		!slices.Equal(d.References, []string{"<root@example.invalid>", "<earlier@example.invalid>", "<parent@example.invalid>"}) {
		t.Fatal(out)
	}
	if _, messages := s.snapshot(); len(messages) != 0 {
		t.Fatal("preview appended a draft")
	}
	args := append(slices.Clone(base), cmd...)
	for range 2 {
		code, out = runWorkflow(t, args, "")
		var created struct{ Data messageFollowUpResponse }
		if err := json.Unmarshal([]byte(out), &created); code != 0 || err != nil || created.Data.Draft.ID != "imap-v2:Drafts:91" ||
			created.Data.Draft.Subject != d.Subject || !slices.Equal(created.Data.Draft.To, d.To) ||
			created.Data.ThreadInReplyTo != d.ThreadInReplyTo || !slices.Equal(created.Data.References, d.References) {
			t.Fatalf("create or replay exit %d: %s", code, out)
		}
	}
	s.mu.Lock()
	s.raw = strings.Replace(raw, "<root@example.invalid>", "<changed@example.invalid>", 1)
	s.mu.Unlock()
	code, out = runWorkflow(t, args, "")
	if code != 6 || !strings.Contains(out, "idempotency_conflict") {
		t.Fatalf("changed thread exit %d: %s", code, out)
	}
	commands, messages := s.snapshot()
	wire := strings.Join(commands, "\n")
	const fetch = "UID FETCH 77 (UID BODY.PEEK[HEADER.FIELDS (FROM TO SUBJECT MESSAGE-ID REFERENCES)])"
	if len(messages) != 1 || strings.Count(wire, fetch) != 4 || strings.Count(wire, "UID FETCH ") != 4 ||
		strings.Count(wire, `EXAMINE "Project:2026"`) != 4 || strings.Contains(wire, "UID SEARCH") {
		t.Fatalf("unexpected reads or writes: %d appends, commands %v", len(messages), commands)
	}
	code, out = runWorkflow(t, append(base, "message", "get", "--message-id", "imap:Project:2026:77"), "")
	if code != 4 || !strings.Contains(out, "imap_message_fetch_failed") {
		t.Fatalf("ordinary get exit %d: %s", code, out)
	}
}

func TestFollowUpSourceFailuresDoNotAppend(t *testing.T) {
	for _, tc := range []struct {
		name   string
		server *workflowServer
		exit   int
		code   string
	}{
		{"missing", &workflowServer{missing: true}, 5, "not_found"},
		{"rejected", &workflowServer{fetchFailure: true}, 4, "imap_message_fetch_failed"},
		{"bad subject", &workflowServer{raw: "From: a@example.invalid\r\nSubject: =?unknown-charset?Q?bad?=\r\nMessage-ID: <id@example.invalid>\r\n\r\n"}, 4, "imap_message_fetch_failed"},
		{"missing ID", &workflowServer{raw: "From: a@example.invalid\r\nSubject: notice\r\n\r\n"}, 2, "validation_error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append(imapCommandArgs(t, newWorkflowServer(t, tc.server)), "message", "follow-up", "--message-id", "41", "--body", "reply")
			code, out := runWorkflow(t, args, "")
			_, msgs := tc.server.snapshot()
			if code != tc.exit || !strings.Contains(out, tc.code) || len(msgs) != 0 {
				t.Fatalf("exit %d, %d appends: %s", code, len(msgs), out)
			}
		})
	}
}
