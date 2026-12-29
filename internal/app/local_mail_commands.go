package app

import (
	"protonmailcli/internal/config"
	"protonmailcli/internal/mailview"
	"protonmailcli/internal/model"
)

func (a App) cmdMessage(route commandRoute, g globalOptions, cfg config.Config, st *model.State) (any, bool, error) {
	switch route.action {
	case "get":
		uid, err := parseRequiredUID(route.stringFlag("message-id"), "--message-id")
		if err != nil {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
		}
		m, ok := st.Messages[uid]
		if !ok {
			return nil, false, cliError{exit: 5, code: "not_found", msg: "message not found"}
		}
		if route.plan != nil {
			return route.plan.Run([]mailview.Record{localMessageRecord(m)}, ""), false, nil
		}
		return localMessageGetResponse{Message: m}, false, nil
	case "send":
		return a.cmdLocalSend(route.send, g, cfg, st)
	case "send-many":
		return a.cmdLocalSendMany(route.sendMany, g, cfg, st)
	case "follow-up":
		return a.cmdLocalFollowUp(route.followUp, g, cfg, st)
	default:
		return nil, false, cliError{exit: 2, code: "usage_error", msg: "unknown message action: " + route.action}
	}
}
