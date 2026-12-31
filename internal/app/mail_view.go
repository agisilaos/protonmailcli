package app

import (
	"protonmailcli/internal/bridge"
	"protonmailcli/internal/mailview"
	"protonmailcli/internal/model"
)

func localDraftRecord(d model.Draft) mailview.Record {
	r := mailview.Record{ID: d.ID, To: d.To, Subject: d.Subject, Body: d.Body, Tags: d.Tags, Date: d.CreatedAt, Updated: d.UpdatedAt}
	if d.SentAt != nil {
		r.Sent = *d.SentAt
	}
	return r
}

func localMessageRecord(m model.Message) mailview.Record {
	return mailview.Record{ID: m.ID, DraftID: m.DraftID, From: m.From, To: m.To, Subject: m.Subject, Body: m.Body, Tags: m.Tags, Date: m.SentAt}
}

func (r commandRoute) localView(st *model.State) map[string]any {
	pattern := compilePattern(r.stringFlag("query"))
	var records []mailview.Record
	if r.action == "drafts" || r.resource == "draft" {
		for _, d := range st.Drafts {
			if pattern.matchesSearch(d.Subject, d.Body, d.To) {
				records = append(records, localDraftRecord(d))
			}
		}
	} else {
		for _, m := range st.Messages {
			if pattern.matchesSearch(m.Subject, m.Body, m.To) {
				records = append(records, localMessageRecord(m))
			}
		}
	}
	return r.plan.Run(records, "")
}

func (r commandRoute) imapView(items []bridge.DraftMessage, mailbox, since string) map[string]any {
	// Like imapPage, drop lower UIDs a reversed IMAP n:* range may include.
	lower := uidAsInt(since)
	records := make([]mailview.Record, 0, len(items))
	for _, m := range items {
		if lower > 0 && uidAsInt(m.UID) < lower {
			continue
		}
		v := mailview.Record{
			ID: imapMessageIDForMailbox(mailbox, m.UID), UID: m.UID, To: m.To, ToUnparsed: m.ToUnparsed, From: m.From,
			Subject: m.Subject, Body: m.Body, Date: m.Date, Flags: m.Flags,
			MessageID: m.MessageID, InReplyTo: m.InReplyTo, References: m.References,
		}
		for _, f := range m.Flags {
			if isUserKeyword(f) {
				v.Tags = append(v.Tags, f)
			}
		}
		records = append(records, v)
	}
	return r.plan.Run(records, mailbox)
}

func (r commandRoute) readMatches(c *bridge.IMAPClient, mailbox, criteria string) ([]bridge.DraftMessage, error) {
	if r.plan != nil {
		return c.FetchMatches(mailbox, criteria)
	}
	return c.ListMessages(mailbox, criteria)
}
