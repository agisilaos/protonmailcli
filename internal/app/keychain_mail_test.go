package app

import (
	"encoding/json"
	"strings"
	"testing"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/keychain"
	"protonmailcli/internal/model"
)

func TestKeychainDraftFallbackAuthError(t *testing.T) {
	app, v := newKeychainApp(t)
	v.denied = true
	cfg := config.Default()
	cfg.Bridge.CredentialStore = "keychain"
	cfg.Bridge.Username = "user@example.invalid"
	_, err := app.createDraftViaMoveFallback(cfg, &model.State{}, nil, "Drafts", cfg.Bridge.Username, nil, "", "", "", nil)
	if err == nil {
		t.Fatal("expected credential failure")
	}
	if e := draftCreationError(err); e.exit != 3 || e.code != "auth_missing" || e.hint == "" {
		t.Fatalf("%+v", e)
	}
}

func TestKeychainSMTPPasswordPreserved(t *testing.T) {
	app, v := newKeychainApp(t)
	args := imapCommandArgs(t, newWorkflowServer(t, &workflowServer{}))
	cfg, err := config.Load(args[2])
	if err != nil {
		t.Fatal(err)
	}
	out := app.runAuthFixture(t, args, 0, "bridge", "account", "list")
	if !strings.Contains(out, `"active":"`+cfg.Bridge.Username+`"`) {
		t.Fatal(out)
	}
	cfg.Bridge.CredentialStore = "keychain"
	if err := config.Save(args[2], cfg); err != nil {
		t.Fatal(err)
	}
	const password = " fixture-password "
	v.items[credentialItem(cfg, cfg.Bridge.Username)] = password

	called := false
	app.transport.send = func(got bridge.SMTPConfig, _ bridge.SendInput) error {
		called = true
		if got.Password != password {
			t.Fatal("SMTP password changed")
		}
		return nil
	}
	code, _ := app.runWorkflow(t, append(args, "message", "send-many", "--stdin"), `[{"draft_id":"41","confirm_send":"41"}]`)
	if code != 0 || !called {
		t.Fatalf("SMTP fixture exit %d", code)
	}
}

func TestKeychainDraftBatchAuthReplay(t *testing.T) {
	failure := credentialError(keychain.ErrMissing)
	row := draftBatchFailure(0, failure)
	result := draftCreationBatchResult([]batchItemResponse{row}, 0)
	if result.ExitCode() != 3 || !strings.Contains(row.Error, "auth login") {
		t.Fatal(result)
	}
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := payloadHash("fixture")
	if err != nil {
		t.Fatal(err)
	}
	rec := model.IdempotencyRecord{Operation: "draft.create-many", PayloadHash: hash, Response: raw}
	_, cached, err := replayReceipt(rec, rec.Operation, "fixture")
	if err != nil || normalizeExitCode(cached) != 3 || cached.(batchResultResponse).Results[0].Error != row.Error {
		t.Fatal(cached, err)
	}
	if draftCreationBatchResult([]batchItemResponse{row, {OK: true}}, 1).ExitCode() != 10 {
		t.Fatal("mixed batch exit")
	}
}
