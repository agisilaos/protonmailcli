package app

import (
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func (a App) cmdMessage(action string, args []string, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	switch action {
	case "get":
		fs, opts := newIMAPMessageGetFlags()
		if err := fs.Parse(args); err != nil {
			return nil, false, cliError{exit: 2, code: "usage_error", msg: err.Error()}
		}
		uid, err := parseRequiredUID(opts.id, "--message-id")
		if err != nil {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
		}
		m, ok := st.Messages[uid]
		if !ok {
			return nil, false, cliError{exit: 5, code: "not_found", msg: "message not found"}
		}
		return localMessageGetResponse{Message: m}, false, nil
	case "send":
		return a.cmdLocalSend(args, g, cfg, st)
	case "send-many":
		return a.cmdLocalSendMany(args, g, cfg, st)
	case "follow-up":
		return a.cmdLocalFollowUp(args, g, cfg, st)
	default:
		return nil, false, cliError{exit: 2, code: "usage_error", msg: "unknown message action: " + action}
	}
}
