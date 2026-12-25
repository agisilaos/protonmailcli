package app

import (
	"io"
	"slices"
	"strings"
	"testing"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func messageTestRoute(t testing.TB, local bool, args []string) commandRoute {
	leaf := leafCommand{local: local, args: args}
	if err := leaf.validateArguments(); err != nil {
		t.Helper()
		t.Fatal(err)
	}
	return leaf.route()
}

// Replace raw flags after validation so a second parse fails.
func validatedMessageRoute(t *testing.T, command string) commandRoute {
	t.Helper()
	leaf := newLeafCommand(strings.Fields(command))
	if _, handled, err := leaf.offlineHelp(globalOptions{}, io.Discard); handled || err != nil {
		t.Fatal(command, handled, err)
	}
	if err := leaf.validateArguments(); err != nil {
		t.Fatal(command, err)
	}
	if len(leaf.args) > 2 {
		leaf.args[2] = "--invalid"
	}
	return leaf.route()
}

func TestMessageRouteConfirmation(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	st := &model.State{Drafts: map[string]model.Draft{"d": {ID: "d"}}}
	for _, tc := range []struct {
		flags, code string
		allowForce  bool
	}{
		{"", "confirmation_required", false},
		{"--confirm-send wrong", "confirmation_required", false},
		{"--confirm-send d --confirm-send wrong", "confirmation_required", false},
		{"--confirm-send wrong --confirm-send d", "", false},
		{"--force --force=false", "confirmation_required", true},
		{"--confirm-send d --force", "safety_blocked", false},
		{"--force", "", true},
	} {
		cfg := config.Default()
		cfg.Safety.AllowForceSend = tc.allowForce
		r := validatedMessageRoute(t, "message send --draft-id d "+tc.flags)
		data, dirty, err := (App{Stderr: io.Discard}).dispatch(r, globalOptions{dryRun: true, noInput: true}, cfg, st)
		if dirty || errorCodeFromErr(err, "") != tc.code || (tc.code == "" && (err != nil || !data.(sendPlanResponse).WouldSend)) {
			t.Fatalf("%s: dirty=%v data=%v err=%v", tc.flags, dirty, data, err)
		}
	}
}

func TestMessageRouteSourceAndInput(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	st := &model.State{Messages: map[string]model.Message{"m": {ID: "m", Subject: "notice"}}, Drafts: map[string]model.Draft{"d": {ID: "d"}}}
	input := strings.NewReader("reply")
	a := App{Stdin: input}
	run := func(command string, wantDirty bool) (any, error) {
		t.Helper()
		data, dirty, err := a.dispatch(validatedMessageRoute(t, command), globalOptions{dryRun: true, noInput: true}, config.Default(), st)
		if dirty != wantDirty {
			t.Fatalf("%s: dirty=%v, err=%v", command, dirty, err)
		}
		return data, err
	}
	if data, err := run("message get --message-id wrong --message-id m", false); err != nil || data.(localMessageGetResponse).Message.ID != "m" {
		t.Fatal(data, err)
	}
	if _, err := run("message follow-up --message-id missing --stdin", false); errorCodeFromErr(err, "") != "not_found" || input.Len() != 5 {
		t.Fatal(err, input.Len())
	}
	data, err := run("message follow-up --message-id m --to a,b --to c --subject --help --stdin", true)
	if err != nil {
		t.Fatal(err)
	}
	plan := data.(messageFollowUpPlanResponse)
	if plan.MessageID != "m" || plan.Subject != "--help" || !slices.Equal(plan.To, []string{"a,b", "c"}) || input.Len() != 0 {
		t.Fatal(plan, input.Len())
	}
	input.Reset(`[{"draft_id":"d","confirm_send":"d"},{"draft_id":"d","confirm_send":"wrong"}]`)
	data, err = run("message send-many --stdin", false)
	if err != nil {
		t.Fatal(err)
	}
	batch := data.(batchResultResponse)
	if batch.Success != 1 || batch.Results[1].ErrorCode != "confirmation_required" || input.Len() != 0 {
		t.Fatal(batch, input.Len())
	}
}

func TestMessageRouteRecoveryBeforeInput(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "0")
	for _, tc := range []struct{ action, flags, code string }{
		{"send", "--draft-id imap:Drafts:42 --confirm-send 42", "imap_send_uncertain"},
		{"send-many", "--stdin", "imap_send_uncertain"},
		{"follow-up", "--message-id imap:INBOX:42 --stdin", "imap_draft_create_uncertain"},
		{"follow-up", "--message-id 0 --stdin", "validation_error"},
	} {
		op := "message." + tc.action
		st := &model.State{Idempotency: map[string]model.IdempotencyRecord{"saved": {Operation: op, Status: "pending"}}}
		r := validatedMessageRoute(t, "message "+tc.action+" "+tc.flags+" --idempotency-key saved")
		input := strings.NewReader("unread")
		loaded := false
		a := App{Stdin: input, loadState: func(write bool, operation string, keys ...string) error {
			loaded = true
			if !write || operation != op || !slices.Equal(keys, []string{"saved"}) {
				t.Fatal(write, operation, keys)
			}
			return nil
		}}
		_, dirty, err := a.dispatch(r, globalOptions{noInput: true}, config.Config{}, st)
		if errorCodeFromErr(err, "") != tc.code || dirty || input.Len() != 6 || loaded != (tc.code != "validation_error") {
			t.Fatalf("%s: %v dirty=%v read=%d loaded=%v", tc.action, err, dirty, 6-input.Len(), loaded)
		}
	}
}

func TestBareMessageRoutes(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Setenv("PMAIL_USE_LOCAL_STATE", mode)
		for _, action := range []string{"get", "send", "send-many", "follow-up", "unknown"} {
			r := validatedMessageRoute(t, "message "+action)
			want := "validation_error"
			if action == "unknown" {
				want = "usage_error"
			}
			_, dirty, err := (App{}).dispatch(r, globalOptions{}, config.Config{}, new(model.State))
			if dirty || errorCodeFromErr(err, "") != want {
				t.Fatalf("mode=%s %s: %v", mode, action, err)
			}
		}
	}
}

func TestMessageGetUsesValidatedPasswordFile(t *testing.T) {
	a, vault := newKeychainApp(t)
	a.loadState = func(bool, string, ...string) error { return nil }
	cfg := config.Default()
	cfg.Bridge.Username = "user@example.invalid"
	cfg.Bridge.CredentialStore = "keychain"
	args := []string{"message", "get", "--message-id", "42", "--password-file", t.TempDir() + "/missing"}
	r := messageTestRoute(t, false, args)
	args[4] = "--invalid"
	_, dirty, err := a.dispatch(r, globalOptions{}, cfg, new(model.State))
	want := cliError{exit: 2, code: "validation_error", msg: "cannot read explicit password file"}
	if dirty || err != want || vault.reads != 0 {
		t.Fatalf("dirty=%v err=%v credential reads=%d", dirty, err, vault.reads)
	}
}
