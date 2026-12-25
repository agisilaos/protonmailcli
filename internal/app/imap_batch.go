package app

import (
	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

// Check pending command keys before reading a manifest or consuming stdin.
func (a App) checkBatchKey(st *model.State, key, operation string) error {
	if key == "" {
		return nil
	}
	return a.loadReceiptState(st, key, operation)
}

type imapBatch struct {
	app                App
	cfg                config.Config
	state              *model.State
	options            globalOptions
	key                string
	client             *bridge.IMAPClient
	username, password string
	result             batchResultResponse
}

// Delay authentication until a row needs Bridge, unless a command-level
// send reservation requires a connection first.
func (b *imapBatch) connect(passwordFile string) error {
	if b.client != nil {
		return nil
	}
	client, user, pass, err := b.app.bridgeClient(b.cfg, b.state, passwordFile)
	if err != nil {
		return err
	}
	b.client, b.username, b.password = client, user, pass
	return nil
}

func (b *imapBatch) close() {
	if b.client != nil {
		_ = b.client.Close()
	}
}

func (b *imapBatch) replay(cached any, index int) error {
	item, err := replayBatchItem(cached, index)
	if err != nil {
		return err
	}
	b.result.add(item)
	return nil
}
