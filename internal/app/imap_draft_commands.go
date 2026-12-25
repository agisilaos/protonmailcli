package app

import (
	"errors"
	"fmt"
	"strings"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func (a App) cmdDraftIMAP(action string, args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	switch action {
	case "list":
		return a.listIMAPDrafts(args, cfg, st)
	case "create":
		return a.cmdIMAPDraftCreate(args, g, cfg, st)
	case "create-many":
		return a.cmdDraftCreateManyIMAP(args, g, cfg, st)
	}
	target, err := parseDraftTarget(action, args)
	if err != nil {
		return nil, false, err
	}
	c, username, _, err := a.bridgeClient(cfg, st, "")
	if err != nil {
		return nil, false, err
	}
	defer c.Close()
	mailbox, err := resolveDraftIdentity(c, newMessageInspection(g, cfg, st, ""), target.id)
	if err != nil {
		return nil, false, err
	}
	if action == "delete" {
		return deleteIMAPDraft(c, mailbox, target.uid, g.dryRun)
	}
	d, err := c.GetMessage(mailbox, target.uid)
	if err != nil {
		return nil, false, draftFetchError(err)
	}
	if action == "update" {
		if err := target.applyUpdate(a.Stdin, &d.Subject, &d.Body); err != nil {
			return nil, false, err
		}
		return replaceIMAPDraft(c, username, mailbox, target.uid, d, g.dryRun)
	}
	return draftResponse{
		Draft:  draftRecord{ID: imapMessageIDForMailbox(d.Mailbox, d.UID), UID: d.UID, To: d.To, Subject: d.Subject, Body: d.Body, Flags: d.Flags},
		Source: "imap",
	}, false, nil
}

func (a App) listIMAPDrafts(args []string, cfg config.Config, st *model.State) (any, bool, error) {
	fs, opts := newIMAPDraftListFlags()
	if err := fs.Parse(args); err != nil {
		return nil, false, cliError{exit: 2, code: "usage_error", msg: err.Error()}
	}
	criteria, err := buildIMAPCriteria(opts.query, "", opts.from, opts.to, "", false, "", opts.after, opts.before)
	if err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	c, _, _, err := a.bridgeClient(cfg, st, "")
	if err != nil {
		return nil, false, err
	}
	defer c.Close()
	mailbox, err := c.DraftMailboxName()
	if err != nil {
		return nil, false, cliError{exit: 4, code: "imap_draft_list_failed", msg: err.Error()}
	}
	drafts, err := c.ListMessages(mailbox, criteria)
	if err != nil {
		return nil, false, cliError{exit: 4, code: "imap_draft_list_failed", msg: err.Error()}
	}
	return draftPage(drafts, mailbox, "", opts.cursor, opts.limit, true), false, nil
}

func (a App) cmdIMAPDraftCreate(args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	fs, opts := newIMAPDraftCreateFlags()
	if err := fs.Parse(args); err != nil {
		return nil, false, cliError{exit: 2, code: "usage_error", msg: err.Error()}
	}
	if len(opts.to) == 0 {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: "at least one --to is required"}
	}
	if err := a.loadReceiptState(st, opts.idempotencyKey, "draft.create"); err != nil {
		return nil, false, err
	}
	b, err := loadBody(a.Stdin, opts.body, opts.bodyFile, opts.stdinBody)
	if err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	payload := draftCreatePayload{To: []string(opts.to), Subject: opts.subject, Body: b}
	if found, cached, err := payload.lookup(st, opts.idempotencyKey, "draft.create"); err != nil {
		return nil, false, err
	} else if found {
		return cached, false, nil
	}
	if err := a.checkStateWrite(); err != nil {
		return nil, false, err
	}
	c, username, _, err := a.bridgeClient(cfg, st, "")
	if err != nil {
		return nil, false, err
	}
	defer c.Close()
	if err := bridge.ValidateMessageHeaders(username, opts.to, opts.subject, nil); err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	if g.dryRun {
		if err := c.ExamineDraftDestination(); err != nil {
			return nil, false, draftCreationError(err)
		}
		return map[string]any{"action": "draft.create", "wouldCreate": true, "source": "imap"}, true, nil
	}
	resp, err := a.createIMAPDraft(c, cfg, st, draftCreation{
		message: bridge.SendInput{From: username, To: opts.to, Subject: opts.subject, Body: b},
		key:     opts.idempotencyKey, operation: "draft.create", payload: payload,
	})
	if err != nil {
		return nil, false, err
	}
	return resp, false, completeDraft(st, opts.idempotencyKey, "draft.create", payload, resp, nil, "", a.checkpoint)
}

func replaceIMAPDraft(c *bridge.IMAPClient, username, mailbox, uid string, d bridge.DraftMessage, dryRun bool) (any, bool, error) {
	headers := draftThreadHeaders(d)
	if err := bridge.ValidateMessageHeaders(username, d.To, d.Subject, headers); err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	if dryRun {
		return map[string]any{"action": "draft.update", "draftId": imapMessageIDForMailbox(mailbox, uid), "wouldUpdate": true, "source": "imap"}, true, nil
	}
	newUID, err := c.AppendDraft(bridge.BuildRawMessageWithHeaders(username, d.To, d.Subject, d.Body, headers))
	if err != nil {
		if errors.Is(err, bridge.ErrAppendUncertain) {
			return nil, false, cliError{exit: 4, code: "imap_draft_update_uncertain", msg: err.Error(), hint: "Original draft " + imapMessageIDForMailbox(mailbox, uid) + " was retained. Inspect Drafts before retrying; a replacement may exist."}
		}
		return nil, false, cliError{exit: 4, code: "imap_draft_update_failed", msg: err.Error()}
	}
	if err := c.DeleteDraft(uid); err != nil {
		return nil, false, cliError{exit: 4, code: "imap_draft_update_uncertain", msg: "replacement was created but original deletion failed: " + err.Error(), hint: "Replacement " + imapMessageIDForMailbox(mailbox, newUID) + " is confirmed. Inspect original " + imapMessageIDForMailbox(mailbox, uid) + " before retrying; do not create another replacement."}
	}
	return draftResponse{
		Draft:  draftRecord{ID: imapMessageIDForMailbox(mailbox, newUID), UID: newUID, To: d.To, Subject: d.Subject, Body: d.Body},
		Source: "imap",
	}, false, nil
}

func deleteIMAPDraft(c *bridge.IMAPClient, mailbox, uid string, dryRun bool) (any, bool, error) {
	if dryRun {
		return map[string]any{"action": "draft.delete", "draftId": imapMessageIDForMailbox(mailbox, uid), "wouldDelete": true, "source": "imap"}, true, nil
	}
	if err := c.DeleteDraft(uid); err != nil {
		return nil, false, cliError{exit: 4, code: "imap_draft_delete_failed", msg: err.Error()}
	}
	return struct {
		Deleted bool   `json:"deleted"`
		DraftID string `json:"draftId"`
		Source  string `json:"source"`
	}{Deleted: true, DraftID: imapMessageIDForMailbox(mailbox, uid), Source: "imap"}, false, nil
}

func draftFetchError(err error) cliError {
	if errors.Is(err, bridge.ErrMessageNotFound) {
		return cliError{exit: 5, code: "not_found", msg: "draft not found"}
	}
	return cliError{exit: 4, code: "imap_draft_fetch_failed", msg: err.Error()}
}

func draftThreadHeaders(d bridge.DraftMessage) map[string]string {
	headers := map[string]string{}
	if d.InReplyTo != "" {
		headers["In-Reply-To"] = d.InReplyTo
	}
	if d.References != "" {
		headers["References"] = d.References
	}
	return headers
}

func resolveDraftIdentity(c *bridge.IMAPClient, inspection messageInspection, id string) (string, error) {
	mailbox, uid, err := parseMailboxUID(id, "Drafts")
	if err != nil {
		return "", cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	discovered, err := c.ResolveDraftMailbox()
	legacy := isLegacyDraftID(id)
	if legacy && discovered.AmbiguousLegacyID {
		reads := make([]string, 0, len(discovered.LegacyCandidates))
		for _, candidate := range discovered.LegacyCandidates {
			exactID := imapMessageIDForMailbox(candidate, uid)
			reads = append(reads, inspection.command(exactID))
		}
		return "", cliError{exit: 2, code: "validation_error", msg: fmt.Sprintf("ambiguous draft ID %q: it could refer to any of %q. Compare the messages below. Use an unambiguous exact ID for the selected Drafts mailbox, or resolve the server's Drafts configuration before retrying.\n%s", id, discovered.LegacyCandidates, strings.Join(reads, "\n"))}
	}
	if err != nil {
		return "", cliError{exit: 4, code: "imap_draft_fetch_failed", msg: err.Error()}
	}
	if !legacy && mailbox != discovered.Name {
		return "", cliError{exit: 2, code: "validation_error", msg: fmt.Sprintf("draft ID mailbox %q does not match Drafts mailbox %q", mailbox, discovered.Name)}
	}
	return discovered.Name, nil
}
