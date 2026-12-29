package app

import (
	"errors"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func (a App) cmdMessageIMAP(route commandRoute, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	switch route.action {
	case "get":
		return a.cmdMessageGetIMAP(route, cfg, st)
	case "send":
		return a.cmdSendIMAP(route.send, g, cfg, st)
	case "send-many":
		return a.cmdSendManyIMAP(route.sendMany, g, cfg, st)
	case "follow-up":
		return a.cmdFollowUpIMAP(route.followUp, g, cfg, st)
	default:
		return nil, false, cliError{exit: 2, code: "usage_error", msg: "unknown message action: " + route.action}
	}
}

func (a App) cmdMessageGetIMAP(route commandRoute, cfg config.Config, st *model.State) (any, bool, error) {
	mailbox, uid, err := parseMailboxUID(route.stringFlag("message-id"), "INBOX")
	if err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	if err := a.loadState(false, ""); err != nil {
		return nil, false, err
	}
	c, _, _, err := a.bridgeClient(cfg, st, route.stringFlag("password-file"))
	if err != nil {
		return nil, false, err
	}
	defer c.Close()
	m, err := c.GetMessage(mailbox, uid)
	if errors.Is(err, bridge.ErrMessageNotFound) {
		return nil, false, cliError{exit: 5, code: "not_found", msg: "message not found"}
	}
	if err != nil {
		return nil, false, cliError{exit: 4, code: "imap_message_fetch_failed", msg: err.Error()}
	}
	if route.plan != nil {
		return route.imapView([]bridge.DraftMessage{m}, mailbox, ""), false, nil
	}
	return messageGetResponse{
		Message: messageRecord{
			ID:      imapMessageIDForMailbox(mailbox, m.UID),
			UID:     m.UID,
			From:    m.From,
			To:      m.To,
			Subject: m.Subject,
			Body:    m.Body,
			Flags:   m.Flags,
		},
		Source: "imap",
	}, false, nil
}
