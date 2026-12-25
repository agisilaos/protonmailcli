package app

import (
	"errors"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func (a App) cmdMessageIMAP(action string, args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	switch action {
	case "get":
		return a.cmdMessageGetIMAP(args, cfg, st)
	case "send":
		return a.cmdSendIMAP(args, g, cfg, st)
	case "send-many":
		return a.cmdSendManyIMAP(args, g, cfg, st)
	case "follow-up":
		return a.cmdFollowUpIMAP(args, g, cfg, st)
	default:
		return nil, false, cliError{exit: 2, code: "usage_error", msg: "unknown message action: " + action}
	}
}

func (a App) cmdMessageGetIMAP(args []string, cfg config.Config, st *model.State) (any, bool, error) {
	fs, opts := newIMAPMessageGetFlags()
	if err := fs.Parse(args); err != nil {
		return nil, false, cliError{exit: 2, code: "usage_error", msg: err.Error()}
	}
	mailbox, uid, err := parseMailboxUID(opts.id, "INBOX")
	if err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	if err := a.loadState(false, ""); err != nil {
		return nil, false, err
	}
	c, _, _, err := a.bridgeClient(cfg, st, opts.passwordFile)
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
