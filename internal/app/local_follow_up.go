package app

import (
	"fmt"
	"time"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func (a App) cmdLocalFollowUp(args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	fs, opts := newIMAPMessageFollowUpFlags()
	if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "message follow-up", a.Stdout); err != nil {
		return nil, false, err
	} else if handled {
		return helpData, false, nil
	}
	uid, err := parseRequiredUID(opts.msgID, "--message-id")
	if err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	orig, ok := st.Messages[uid]
	if !ok {
		return nil, false, cliError{exit: 5, code: "not_found", msg: "message not found"}
	}
	recipients := []string(opts.to)
	if len(recipients) == 0 {
		recipients = localFollowUpRecipients(orig, firstNonEmpty(st.Auth.Username, cfg.Bridge.Username))
	}
	if len(recipients) == 0 {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: "could not resolve recipients; pass --to"}
	}
	bodyText, err := loadBody(a.Stdin, opts.body, opts.bodyFile, opts.stdinBody)
	if err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	followUpSubject := followUpSubject(opts.subject, orig.Subject)
	buildPayload := func() map[string]any {
		return map[string]any{
			"messageId": opts.msgID,
			"to":        recipients,
			"subject":   followUpSubject,
			"body":      bodyText,
		}
	}
	if found, cached, err := followUpIdempotencyLookup(st, opts.idempotencyKey, "", "", buildPayload); err != nil {
		return nil, false, err
	} else if found {
		return cached, false, nil
	}
	if g.dryRun {
		return messageFollowUpPlanResponse{
			Action:      "follow_up",
			MessageID:   orig.ID,
			To:          recipients,
			Subject:     followUpSubject,
			WouldCreate: true,
			DryRun:      true,
			Source:      "local",
		}, true, nil
	}
	now := time.Now().UTC()
	id := fmt.Sprintf("d_%d", now.UnixNano())
	d := model.Draft{
		ID:        id,
		To:        recipients,
		Subject:   followUpSubject,
		Body:      bodyText,
		CreatedAt: now,
		UpdatedAt: now,
	}
	st.Drafts[id] = d
	resp := localMessageFollowUpResponse{Draft: d, CreatePath: "local_state", Source: "local"}
	_ = idempotencyStore(st, opts.idempotencyKey, "message.follow-up", buildPayload(), resp)
	return resp, true, nil
}
