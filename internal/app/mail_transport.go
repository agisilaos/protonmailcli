package app

import (
	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

// Each invocation owns its transport. The zero value uses Bridge.
type mailTransport struct {
	send      func(bridge.SMTPConfig, bridge.SendInput) error
	reconnect func(config.Config, *model.State, *bridge.TLSPolicy) (imapDraftClient, error)
}

func (m mailTransport) sendSMTP(cfg bridge.SMTPConfig, in bridge.SendInput) error {
	if m.send != nil {
		return m.send(cfg, in)
	}
	return bridge.Send(cfg, in)
}

func (m mailTransport) reopenDraftClient(cfg config.Config, st *model.State, policy *bridge.TLSPolicy) (imapDraftClient, error) {
	if m.reconnect != nil {
		return m.reconnect(cfg, st, policy)
	}
	client, _, _, err := bridgeClientWithPolicy(cfg, st, "", policy)
	return client, err
}
