package app

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func accountTestRoute(t *testing.T, args ...string) commandRoute {
	t.Helper()
	leaf := validatedAccountCommand(t, args...)
	return leaf.route()
}

func validatedAccountCommand(t *testing.T, args ...string) leafCommand {
	t.Helper()
	leaf := newLeafCommand(args)
	if _, handled, err := leaf.offlineHelp(globalOptions{}, io.Discard); handled || err != nil {
		t.Fatal(handled, err)
	}
	if err := leaf.validateArguments(); err != nil {
		t.Fatal(err)
	}
	return leaf
}

// Replace values in argv after validation. Dispatch must use the original bindings.
func TestAccountUsesValidatedFlags(t *testing.T) {
	t.Run("file login", func(t *testing.T) {
		path := t.TempDir() + "/password"
		if err := os.WriteFile(path, []byte("fixture-password"), 0600); err != nil {
			t.Fatal(err)
		}
		leaf := validatedAccountCommand(t, "auth", "login", "--username", "old", "--username", "--help", "--password-file", path)
		leaf.args[5], leaf.args[7] = "other", path+".missing"
		var st model.State
		_, changed, err := fileAuthApp(t).dispatch(leaf.route(), globalOptions{noInput: true}, config.Default(), &st)
		if err != nil || !changed || st.Auth.Username != "--help" || st.Auth.PasswordFile != path {
			t.Fatalf("login: %+v changed=%v err=%v", st.Auth, changed, err)
		}
	})
	t.Run("account use", func(t *testing.T) {
		leaf := validatedAccountCommand(t, "bridge", "account", "use", "--username=old", "--username", " exact ")
		leaf.args[5] = "other"
		var st model.State
		_, changed, err := (App{}).dispatch(leaf.route(), globalOptions{}, config.Default(), &st)
		if err != nil || !changed || st.Bridge.ActiveUsername != " exact " {
			t.Fatalf("account: %+v changed=%v err=%v", st.Bridge, changed, err)
		}
	})
	for _, action := range []string{"login", "migrate"} {
		t.Run(action+" preview", func(t *testing.T) {
			app, v := newKeychainApp(t)
			cfg := config.Default()
			cfg.Bridge.Username, cfg.Bridge.PasswordFile = "selected", t.TempDir()+"/missing"
			flag, value, want := "--to", "keychain", "selected"
			if action == "login" {
				cfg.Bridge.CredentialStore = "keychain"
				flag, value, want = "--username", " exact ", " exact "
			}
			leaf := validatedAccountCommand(t, "auth", action, flag, value)
			leaf.args[3] = "other"
			data, changed, err := app.dispatch(leaf.route(), globalOptions{dryRun: true}, cfg, &model.State{})
			preview, ok := data.(map[string]any)
			if err != nil || changed || !ok || preview["username"] != want || preview["action"] != action || v.reads+v.writes+v.deletes != 0 {
				t.Fatalf("preview: %v changed=%v err=%v", data, changed, err)
			}
		})
	}
}

func TestLogoutUsesValidatedConfirmation(t *testing.T) {
	app, v := newKeychainApp(t)
	cfg := config.Default()
	cfg.Bridge.Username, cfg.Bridge.CredentialStore = "selected", "keychain"
	path := t.TempDir() + "/config.toml"
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	var diag bytes.Buffer
	app.Stderr = &diag
	leaf := validatedAccountCommand(t, "auth", "logout", "--yes", "--yes=false")
	leaf.args[3] = "--yes"
	_, changed, err := app.dispatch(leaf.route(), globalOptions{config: path, noInput: true}, cfg, &model.State{})
	if ce, ok := err.(cliError); !ok || ce.exit != 7 || ce.code != "confirmation_required" || changed || v.deletes != 0 || diag.Len() != 0 {
		t.Fatalf("changed=%v deletes=%d notice=%q err=%v", changed, v.deletes, diag.String(), err)
	}
}

func TestSetupUsesValidatedFlags(t *testing.T) {
	t.Setenv("PMAIL_PROFILE", "")
	app := fileAuthApp(t)
	var out bytes.Buffer
	app.Stdout, app.Stderr = &out, io.Discard
	dir := t.TempDir()
	g := globalOptions{config: dir + "/config.toml", statePath: dir + "/state.json", noInput: true}
	leaf := validatedAccountCommand(t, "setup", "--profile", "work", "--username", "--help", "--bridge-smtp-port=465", "--smtp-implicit-tls")
	leaf.args[4], leaf.args[5], leaf.args[6] = "other", "--bridge-smtp-port=0", "--smtp-implicit-tls=false"
	if code := app.runConfigured(&leaf, g, "test", time.Now()); code != 0 {
		t.Fatalf("setup: exit %d %s", code, &out)
	}
	cfg, err := config.Load(g.config)
	if err != nil || cfg.Profile != "work" || cfg.Bridge.Username != "--help" || cfg.Bridge.SMTPPort != 465 || !cfg.Bridge.SMTPImplicitTLS || cfg.Bridge.IMAPPort != 1143 {
		t.Fatalf("setup: %+v err=%v", cfg, err)
	}
}

func TestAccountValidationOrder(t *testing.T) {
	app, v := newKeychainApp(t)
	dir := t.TempDir()
	prefix := []string{"--json", "--dry-run", "--config", dir + "/missing", "--state", dir + "/state"}
	for _, tc := range []struct {
		command, want string
		exit          int
	}{
		{"--expect-account x auth login --bad", "flag provided but not defined", 2},
		{"--expect-account x setup --bridge-smtp-port=0", "--expect-account applies", 2},
		{"auth logout --yes -- extra", "unexpected arguments", 2},
		{"auth migrate --to other", "config_missing", 3},
		{"bridge account use", "config_missing", 3},
		{"auth login --username --help", "config_missing", 3},
	} {
		if out := app.runAuthFixture(t, prefix, tc.exit, strings.Fields(tc.command)...); !strings.Contains(out, tc.want) {
			t.Errorf("%s: %s", tc.command, out)
		}
	}
	if v.reads+v.writes+v.deletes != 0 {
		t.Fatal("validation accessed credentials")
	}
}

func TestKeychainLoginRejectsValidatedPasswordFileBeforePreview(t *testing.T) {
	app, v := newKeychainApp(t)
	cfg := config.Default()
	cfg.Bridge.CredentialStore = "keychain"
	cfg.Bridge.Username = "selected"
	leaf := validatedAccountCommand(t, "auth", "login", "--password-file", "--help")
	leaf.args[3] = ""
	data, changed, err := app.dispatch(leaf.route(), globalOptions{dryRun: true}, cfg, &model.State{})
	if ce, ok := err.(cliError); !ok || ce.exit != 2 || !strings.Contains(ce.msg, "hidden password prompt") || data != nil || changed || v.reads+v.writes+v.deletes != 0 {
		t.Fatalf("login: %v changed=%v err=%v", data, changed, err)
	}
}

func TestAccountRequirementsFollowStateLoad(t *testing.T) {
	app, v := newKeychainApp(t)
	app.vault = observeUnlock{v, func() { t.Error("invalid command acquired the credential lock") }}
	dir := t.TempDir()
	path, state := dir+"/config.toml", dir+"/state.json"
	cfg := config.Default()
	cfg.Bridge.Username = "selected"
	cfg.Bridge.CredentialStore = "keychain"
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	prefix := []string{"--json", "--no-input", "--config", path, "--state", state}
	for _, tc := range []struct{ command, want string }{
		{"auth login --password-file unused", "hidden password prompt"},
		{"auth migrate", "use auth migrate --to keychain"},
		{"auth migrate --to other", "use auth migrate --to keychain"},
		{"bridge account use", "--username is required"},
	} {
		args := strings.Fields(tc.command)
		if err := os.WriteFile(state, []byte("{"), 0600); err != nil {
			t.Fatal(err)
		}
		if out := app.runAuthFixture(t, prefix, 1, args...); !strings.Contains(out, "state_error") {
			t.Errorf("%s: %s", tc.command, out)
		}
		if err := os.WriteFile(state, []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
		if out := app.runAuthFixture(t, prefix, 2, args...); !strings.Contains(out, tc.want) {
			t.Errorf("%s: %s", tc.command, out)
		}
	}
	if v.reads+v.writes+v.deletes != 0 {
		t.Fatal("invalid command accessed credentials")
	}
}
