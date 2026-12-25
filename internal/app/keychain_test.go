package app

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/keychain"
	"protonmailcli/internal/model"
	"protonmailcli/internal/store"
)

type memoryVault struct {
	items                            map[keychain.Item]string
	denied, corrupt, ui, unsupported bool
	reads, writes, deletes           int
}

func (*memoryVault) Lock(keychain.Item) (io.Closer, error) {
	return io.NopCloser(strings.NewReader("")), nil
}
func (v *memoryVault) Replace(i keychain.Item, password string, ui bool) error {
	if _, ok := v.items[i]; !ok {
		return keychain.ErrMissing
	}
	return v.Save(i, password, ui)
}
func (v *memoryVault) Supported() bool { return !v.unsupported }

func (v *memoryVault) Read(i keychain.Item, ui bool) (string, error) {
	v.ui = v.ui || ui
	v.reads++
	if v.denied {
		return "", keychain.ErrAccess
	}
	s, ok := v.items[i]
	if !ok {
		return "", keychain.ErrMissing
	}
	if v.corrupt {
		return "wrong", nil
	}
	return s, nil
}
func (v *memoryVault) Add(i keychain.Item, s string, ui bool) error {
	if _, ok := v.items[i]; ok {
		return keychain.ErrExists
	}
	return v.Save(i, s, ui)
}
func (v *memoryVault) Save(i keychain.Item, s string, ui bool) error {
	v.ui = v.ui || ui
	v.writes++
	v.items[i] = s
	return nil
}
func (v *memoryVault) Delete(i keychain.Item, ui bool) error {
	v.ui = v.ui || ui
	v.deletes++
	if v.denied {
		return keychain.ErrAccess
	}
	delete(v.items, i)
	return nil
}

func newKeychainApp(t *testing.T) (App, *memoryVault) {
	t.Helper()
	t.Setenv("PMAIL_USE_LOCAL_STATE", "0")
	v := &memoryVault{items: map[keychain.Item]string{}}
	return App{vault: v}, v
}

func fileAuthApp(t *testing.T) App {
	t.Helper()
	v := &memoryVault{items: map[keychain.Item]string{}}
	t.Cleanup(func() {
		if v.reads != 0 || v.writes != 0 || v.deletes != 0 {
			t.Error("file authentication accessed Keychain")
		}
	})
	return App{vault: v}
}

func (a App) runAuthFixture(t *testing.T, prefix []string, want int, args ...string) string {
	t.Helper()
	var out, diag bytes.Buffer
	code := a.runCLI(append(append([]string{}, prefix...), args...), strings.NewReader(""), &out, &diag)
	if code != want || strings.Contains(out.String()+diag.String(), "fixture-password") {
		t.Fatalf("unexpected result for %q: exit %d %s %s", args, code, &out, &diag)
	}
	return out.String()
}

func TestKeychainMigrationAndLogout(t *testing.T) {
	app, v := newKeychainApp(t)
	peer := &workflowServer{}
	prefix := imapCommandArgs(t, newWorkflowServer(t, peer))
	cfg, err := config.Load(prefix[2])
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "pass")
	if err := os.WriteFile(file, []byte("fixture-password\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg.Bridge.PasswordFile = file
	if err = config.Save(prefix[2], cfg); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(prefix[2], os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteString("\n[custom]\nkeep = true\n"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	t.Setenv("PMAIL_PROFILE", "temporary")
	user := cfg.Bridge.Username
	item := credentialItem(cfg, user)
	app.runAuthFixture(t, prefix, 0, "--dry-run", "auth", "migrate", "--to", "keychain")
	app.runAuthFixture(t, prefix, 2, "--expect-account", "wrong", "auth", "migrate", "--to", "keychain")
	if cmds, _ := peer.snapshot(); len(cmds) > 0 || v.reads != 0 || v.writes != 0 {
		t.Fatal("preview or mismatch accessed credentials")
	}
	overlap := append([]string{}, prefix...)
	overlap[4] = prefix[2] + ".credentials.lock"
	app.runAuthFixture(t, overlap, 2, "--dry-run", "auth", "migrate", "--to", "keychain")
	app.runAuthFixture(t, overlap, 2, "--dry-run", "auth", "status")
	if _, err := os.Stat(overlap[4]); !os.IsNotExist(err) || v.reads != 0 {
		t.Fatal("invalid preview touched locks or credentials")
	}
	v.corrupt = true
	app.runAuthFixture(t, prefix, 3, "auth", "migrate", "--to", "keychain")
	if c, e := config.Load(prefix[2]); e != nil || c.Bridge.PasswordFile != file || c.Bridge.CredentialStore != "" {
		t.Fatal("premature configuration switch")
	}
	v.corrupt = false
	app.runAuthFixture(t, prefix, 0, "--no-input", "auth", "migrate", "--to", "keychain")
	if v.items[item] != "fixture-password" || v.ui {
		t.Fatal("wrong credential or interaction")
	}
	if b, e := os.ReadFile(file); e != nil || string(b) != "fixture-password\n" {
		t.Fatal("changed original file")
	}
	for _, p := range []string{prefix[2], prefix[4]} {
		b, e := os.ReadFile(p)
		if e != nil || bytes.Contains(b, []byte("fixture-password")) || bytes.Contains(b, []byte(file)) {
			t.Fatal("persisted secret or file reference")
		}
		if p == prefix[2] && (!bytes.Contains(b, []byte("keep = true")) || bytes.Contains(b, []byte("temporary"))) {
			t.Fatal("lost custom settings or persisted environment")
		}
	}
	app.runAuthFixture(t, prefix, 0, "mailbox", "list")
	cmds, _ := peer.snapshot()
	if !strings.Contains(strings.Join(cmds, "\n"), "fixture-password") || strings.Contains(strings.Join(cmds, "\n"), "synthetic-only") {
		t.Fatal("wrong IMAP credential")
	}
	other := "other@example.invalid"
	otherItem := credentialItem(cfg, other)
	v.items[otherItem] = "second"
	app.runAuthFixture(t, prefix, 0, "bridge", "account", "use", "--username", other)
	if out := app.runAuthFixture(t, prefix, 0, "auth", "status"); !strings.Contains(out, other) || !strings.Contains(out, "available") {
		t.Fatal(out)
	}
	app.runAuthFixture(t, prefix, 0, "--dry-run", "auth", "logout")
	app.runAuthFixture(t, prefix, 7, "--no-input", "auth", "logout")
	app.runAuthFixture(t, prefix, 2, "--expect-account", user, "auth", "logout", "--yes")
	if v.deletes != 0 {
		t.Fatal("unconfirmed deletion")
	}
	app.runAuthFixture(t, prefix, 0, "--expect-account", other, "--no-input", "auth", "logout", "--yes")
	if v.deletes != 1 || v.items[item] == "" || v.items[otherItem] != "" || v.ui {
		t.Fatal("wrong Keychain deletion")
	}
	app.runAuthFixture(t, prefix, 3, "mailbox", "list")
	app.runAuthFixture(t, prefix, 0, "bridge", "account", "use", "--username", user)
	app.runAuthFixture(t, prefix, 0, "mailbox", "list")
}

func TestKeychainFailureAndIsolation(t *testing.T) {
	app, v := newKeychainApp(t)
	cfg := config.Default()
	cfg.Bridge.CredentialStore = "keychain"
	cfg.Bridge.Username = "user@example.invalid"
	st := &model.State{}
	id := credentialItem(cfg, cfg.Bridge.Username)
	v.items[id] = "fixture-password"
	t.Setenv("PMAIL_SMTP_PASSWORD", "inherited")
	for _, change := range []func(*config.Bridge){
		func(b *config.Bridge) { b.Username = "another" },
		func(b *config.Bridge) { b.Host = "localhost" },
		func(b *config.Bridge) { b.IMAPPort++ },
		func(b *config.Bridge) { b.SMTPPort++ },
	} {
		c := cfg
		change(&c.Bridge)
		if _, p, err := app.resolveBridgeCredentials(c, st, ""); err == nil || p != "" {
			t.Fatal("cross-account or cross-endpoint leak")
		}
	}
	v.denied = true
	cfg.AllowKeychainUI = true
	if app.keychainStatus(cfg, id.Username).Status != "authorization required" || v.ui {
		t.Fatal("interactive status")
	}
	if _, ok := app.doctorAuthPrereqs(cfg, st); ok || v.ui {
		t.Fatal("interactive doctor")
	}
	cfg.AllowKeychainUI = false
	if _, _, err := app.resolveBridgeCredentials(cfg, st, ""); err == nil || v.ui {
		t.Fatal("used environment fallback")
	}

	app.transport.send = func(bridge.SMTPConfig, bridge.SendInput) error { t.Fatal("unexpected SMTP send"); return nil }
	if _, err := app.createDraftViaMoveFallback(cfg, st, nil, "Drafts", id.Username, nil, "", "", "inherited", nil); err == nil || !strings.Contains(err.Error(), "Keychain") {
		t.Fatal("draft fallback ignored Keychain error")
	}
	cfg.Bridge.TLSCertFile = filepath.Join(t.TempDir(), "missing")
	v.denied = false
	if err := app.persistCredential(cfg, id.Username, "new", false, true, func() error { return nil }); err == nil || v.writes != 0 || v.items[id] != "fixture-password" {
		t.Fatal("unverified replacement")
	}
}

func TestKeychainSetupPreview(t *testing.T) {
	app, v := newKeychainApp(t)
	path := filepath.Join(t.TempDir(), "config.toml")
	args := []string{"--config", path, "--dry-run", "setup", "--username", "user@example.invalid", "--credential-store", "keychain"}
	v.unsupported = true
	app.runAuthFixture(t, nil, 3, args...)
	v.unsupported = false
	out := app.runAuthFixture(t, nil, 0, args...)
	if !strings.Contains(out, "macOS Keychain") {
		t.Fatal(out)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) || v.writes != 0 || v.reads != 0 {
		t.Fatal("setup preview changed credentials")
	}
	app.runAuthFixture(t, args, 2, "--smtp-password-file", "unused")
}

func TestSetupCannotDowngradeUnreadableStore(t *testing.T) {
	app, _ := newKeychainApp(t)
	for _, tc := range []struct{ env, value, config string }{
		{"PMAIL_TIMEOUT", "invalid", "credential_store = 'keychain'"},
		{"PMAIL_OUTPUT", "invalid", "credential_store = 'keychain'"},
		{"PMAIL_OUTPUT", "", "credential_store = invalid"},
	} {
		t.Run(tc.env+tc.value, func(t *testing.T) {
			t.Setenv(tc.env, tc.value)
			path := filepath.Join(t.TempDir(), "config.toml")
			before := "[bridge]\n" + tc.config + "\n"
			if err := os.WriteFile(path, []byte(before), 0600); err != nil {
				t.Fatal(err)
			}
			app.runAuthFixture(t, nil, 3, "--config", path, "--no-input", "setup", "--username", "user@example.invalid")
			if b, err := os.ReadFile(path); err != nil || string(b) != before {
				t.Fatal("configuration overwritten")
			}
		})
	}
}

type competingVault struct{ *memoryVault }

func (v competingVault) Add(i keychain.Item, password string, ui bool) error {
	v.items[i] = "concurrent"
	return v.memoryVault.Add(i, password, ui)
}

func TestMigrationPreservesConcurrentCredential(t *testing.T) {
	app, v := newKeychainApp(t)
	app.vault = competingVault{v}
	args := imapCommandArgs(t, newWorkflowServer(t, &workflowServer{}))
	cfg, err := config.Load(args[2])
	if err != nil {
		t.Fatal(err)
	}
	cfg.Bridge.PasswordFile = filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(cfg.Bridge.PasswordFile, []byte("fixture-password"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(args[2], cfg); err != nil {
		t.Fatal(err)
	}
	app.runAuthFixture(t, args, 2, "auth", "migrate", "--to", "keychain")
	if v.writes != 0 || v.items[credentialItem(cfg, cfg.Bridge.Username)] != "concurrent" {
		t.Fatal("replaced concurrent credential")
	}
	if saved, err := config.Load(args[2]); err != nil || saved.Bridge != cfg.Bridge {
		t.Fatal("switched configuration")
	}
}

func TestMigrationRejectsSymlinkBeforeCredentialAccess(t *testing.T) {
	app, v := newKeychainApp(t)
	dir := t.TempDir()
	link := filepath.Join(dir, "link")
	if err := os.Symlink(filepath.Join(dir, "missing"), link); err != nil {
		t.Skip(err)
	}
	for _, args := range [][]string{{"--dry-run"}, nil} {
		app.runAuthFixture(t, args, 3, "--config", link, "--state", filepath.Join(dir, "state"), "auth", "migrate", "--to", "keychain")
	}
	if v.reads != 0 || v.writes != 0 {
		t.Fatal("accessed Keychain")
	}
}

type editDuringSetup struct {
	*strings.Reader
	edit func()
}

func (r *editDuringSetup) Read(p []byte) (int, error) {
	if r.edit != nil {
		r.edit()
		r.edit = nil
	}
	return r.Reader.Read(p)
}
func TestSetupRejectsConcurrentMigration(t *testing.T) {
	app, _ := newKeychainApp(t)
	path := filepath.Join(t.TempDir(), "config.toml")
	cfg := config.Default()
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	input := &editDuringSetup{strings.NewReader("\n\n\n\nuser@example.invalid\n\n"), func() {
		if err := config.EnableKeychain(path, cfg.Bridge); err != nil {
			t.Fatal(err)
		}
	}}
	var out, diag bytes.Buffer
	if code := app.runCLI([]string{"--config", path, "setup", "--interactive"}, input, &out, &diag); code != 6 || !strings.Contains(out.String(), "config_changed") {
		t.Fatalf("exit %d: %s %s", code, &out, &diag)
	}
	if got, e := config.Load(path); e != nil || got.Bridge.CredentialStore != "keychain" {
		t.Fatal("setup overwrote a migration")
	}
}
func TestLogoutEOFIsNotConfirmation(t *testing.T) {
	app, v := newKeychainApp(t)
	cfg := config.Default()
	cfg.Bridge.Username = "user@example.invalid"
	cfg.AllowKeychainUI = true
	for _, answer := range []string{"", "y"} {
		app.Stdin, app.Stderr = strings.NewReader(answer), &bytes.Buffer{}
		_, _, err := app.keychainAuth("logout", nil, globalOptions{}, cfg, &model.State{})
		if ce, ok := err.(cliError); !ok || ce.exit != 7 || v.deletes != 0 {
			t.Fatalf("EOF: %v", err)
		}
	}
}
func TestUnsupportedMigrationDoesNotPreviewOrReadFile(t *testing.T) {
	if keychain.Supported {
		t.Skip("requires a build without Keychain support")
	}
	cfg := config.Default()
	cfg.Bridge.Username = "user@example.invalid"
	cfg.Bridge.PasswordFile = filepath.Join(t.TempDir(), "does-not-exist")
	for _, preview := range []bool{true, false} {
		_, _, err := (App{}).migrateCredentials([]string{"--to", "keychain"}, globalOptions{dryRun: preview}, cfg, &model.State{})
		if ce, ok := err.(cliError); !ok || ce.exit != 3 || ce.msg != keychain.ErrUnavailable.Error() {
			t.Fatalf("preview %t: %v", preview, err)
		}
	}
}

func TestLogoutRechecksConfirmedEndpoint(t *testing.T) {
	app, v := newKeychainApp(t)
	cfg := config.Default()
	cfg.Bridge.Username = "user@example.invalid"
	cfg.Bridge.CredentialStore = "keychain"
	cfg.AllowKeychainUI = true
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	out := app.runAuthFixture(t, []string{"--config", path, "--state", path + ".state", "--json"}, 0, "--dry-run", "auth", "logout")
	for _, field := range []string{`"host":"127.0.0.1"`, `"imapPort":1143`, `"smtpPort":1025`, cfg.Bridge.Username} {
		if !strings.Contains(out, field) {
			t.Fatal(out)
		}
	}
	input := &editDuringSetup{strings.NewReader("yes\n"), func() {
		changed := cfg
		changed.Bridge.SMTPPort++
		if err := config.Save(path, changed); err != nil {
			t.Fatal(err)
		}
	}}
	var prompt bytes.Buffer
	app.Stdin, app.Stderr = input, &prompt
	_, _, err := app.keychainAuth("logout", nil, globalOptions{config: path}, cfg, &model.State{})
	if ce, ok := err.(cliError); !ok || ce.exit != 6 || v.deletes != 0 || !strings.Contains(prompt.String(), "IMAP 1143, SMTP 1025") {
		t.Fatalf("err %v prompt %s", err, &prompt)
	}
}
func TestKeychainWriteRechecksAfterVerification(t *testing.T) {
	app, v := newKeychainApp(t)
	peer := &workflowServer{}
	args := imapCommandArgs(t, newWorkflowServer(t, peer))
	cfg, err := config.Load(args[2])
	if err != nil {
		t.Fatal(err)
	}
	for _, replace := range []bool{false, true} {
		err := app.persistCredential(cfg, cfg.Bridge.Username, "fixture-password", false, replace, func() error {
			cmds, _ := peer.snapshot()
			if !strings.Contains(strings.Join(cmds, " "), "LOGIN") {
				t.Fatal("expected verification before check")
			}
			return configurationChanged()
		})
		if ce, ok := err.(cliError); !ok || ce.exit != 6 || v.writes != 0 {
			t.Fatalf("unexpected result: %v", err)
		}
	}
}

func TestKeychainStatusPreviewAndLogoutNotice(t *testing.T) {
	app, v := newKeychainApp(t)
	cfg := config.Default()
	cfg.Bridge.CredentialStore = "keychain"
	cfg.Bridge.Username = "user@example.invalid"
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	prefix := []string{"--json", "--config", path, "--state", filepath.Join(dir, "state.json")}
	out := app.runAuthFixture(t, prefix, 0, "--dry-run", "auth", "status")
	if !strings.Contains(out, `"action":"status"`) || v.reads != 0 {
		t.Fatal(out)
	}
	var result, diag bytes.Buffer
	code := app.runCLI(append(prefix, "--no-input", "auth", "logout", "--yes"), strings.NewReader(""), &result, &diag)
	if code != 0 || v.deletes != 1 || !strings.Contains(diag.String(), credentialTarget(cfg, cfg.Bridge.Username)) {
		t.Fatalf("exit %d, diagnostics %s", code, &diag)
	}
}

func TestFileAuthRejectsConcurrentMigration(t *testing.T) {
	dir := t.TempDir()
	g := globalOptions{config: filepath.Join(dir, "config.toml"), statePath: filepath.Join(dir, "state.json")}
	cfg := config.Default()
	cfg.Bridge.Username = "user@example.invalid"
	cfg.Bridge.PasswordFile = filepath.Join(dir, "password")
	if err := os.WriteFile(cfg.Bridge.PasswordFile, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	updated := cfg
	updated.Bridge.CredentialStore = "keychain"
	updated.Bridge.PasswordFile = ""
	if err := config.Save(g.config, updated); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"login", "logout"} {
		_, err := fileAuthApp(t).dispatchWithState(commandRoute{resource: "auth", action: action}, g, cfg)
		if e, ok := err.(cliError); !ok || e.code != "config_changed" {
			t.Fatalf("%s: %v", action, err)
		}
		if _, err := os.Stat(g.statePath); !os.IsNotExist(err) {
			t.Fatal("unexpected state write")
		}
	}
}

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

func TestUnsupportedKeychainLogin(t *testing.T) {
	if keychain.Supported {
		t.Skip("requires a build without Keychain support")
	}
	cfg := config.Default()
	cfg.Bridge.CredentialStore = "keychain"
	cfg.Bridge.Username = "user@example.invalid"
	cfg.AllowKeychainUI = true
	var diag bytes.Buffer
	a := App{Stdin: strings.NewReader(""), Stderr: &diag}
	_, _, err := a.keychainAuth("login", nil, globalOptions{}, cfg, &model.State{})
	if e, ok := err.(cliError); !ok || e.exit != 3 || e.msg != keychain.ErrUnavailable.Error() || diag.Len() != 0 {
		t.Fatalf("%v %s", err, diag.String())
	}
}

func TestFileAuthReadOnlyConfigDirectory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	cfg := config.Default()
	cfg.Bridge.Username = "user@example.invalid"
	cfg.Bridge.PasswordFile = filepath.Join(dir, "password")
	if err := os.WriteFile(cfg.Bridge.PasswordFile, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0700)
	prefix := []string{"--config", path, "--state", filepath.Join(t.TempDir(), "state.json"), "--json"}
	for _, action := range []string{"login", "logout"} {
		fileAuthApp(t).runAuthFixture(t, prefix, 0, "auth", action)
	}
}

func TestKeychainAccountHistory(t *testing.T) {
	cfg := config.Default()
	cfg.Bridge.CredentialStore = "keychain"
	cfg.Bridge.Username = "a"
	st := model.State{}
	for _, name := range []string{"a", "b", "b", "c"} {
		rememberKeychainUser(&st, name)
		st.Auth.Username = name
		st.Bridge.ActiveUsername = name
	}
	result, _, err := cmdBridge("account", []string{"list"}, cfg, &st)
	if err != nil {
		t.Fatal(err)
	}
	list := result.(bridgeAccountListResponse)
	if list.Count != 3 || list.Active != "c" || list.Accounts[2].Username != "b" || len(st.Bridge.KeychainUsernames) != 3 {
		t.Fatalf("%+v", list)
	}
}

func TestFileAuthHardLinkedConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	cfg := config.Default()
	cfg.Bridge.Username = "user@example.invalid"
	cfg.Bridge.PasswordFile = filepath.Join(dir, "password")
	if err := os.WriteFile(cfg.Bridge.PasswordFile, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, path+".copy"); err != nil {
		t.Skip(err)
	}
	prefix := []string{"--config", path, "--state", filepath.Join(dir, "state.json"), "--json"}
	for _, action := range []string{"login", "logout"} {
		fileAuthApp(t).runAuthFixture(t, prefix, 0, "auth", action)
	}
	lock, err := lockConfiguration(path)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	fileAuthApp(t).runAuthFixture(t, prefix, 6, "auth", "logout")
}

func TestKeychainLogoutRemembersSelectedAccount(t *testing.T) {
	app, _ := newKeychainApp(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	cfg := config.Default()
	cfg.Bridge.CredentialStore = "keychain"
	cfg.Bridge.Username = "a@example.invalid"
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	prefix := []string{"--config", path, "--state", filepath.Join(dir, "state.json"), "--json"}
	app.runAuthFixture(t, prefix, 0, "bridge", "account", "use", "--username", " b@example.invalid ")
	app.runAuthFixture(t, prefix, 0, "auth", "logout", "--yes")
	app.runAuthFixture(t, prefix, 0, "bridge", "account", "use", "--username", cfg.Bridge.Username)
	if out := app.runAuthFixture(t, prefix, 0, "bridge", "account", "list"); !strings.Contains(out, " b@example.invalid ") {
		t.Fatal(out)
	}
}

func TestFileAuthPrivateSidecar(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	cfg := config.Default()
	cfg.Bridge.Username = "user@example.invalid"
	cfg.Bridge.PasswordFile = filepath.Join(dir, "password")
	if err := os.WriteFile(cfg.Bridge.PasswordFile, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".credentials.lock", nil, 0000); err != nil {
		t.Fatal(err)
	}
	prefix := []string{"--config", path, "--state", filepath.Join(dir, "state.json"), "--json"}
	for _, action := range []string{"login", "logout"} {
		fileAuthApp(t).runAuthFixture(t, prefix, 0, "auth", action)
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

func TestMigrationDetectsReplacedStateDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	w, err := store.New(filepath.Join(dir, "state.json")).LockWriter()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	g := globalOptions{authWriter: w}
	cfg := config.Default()
	original, err := w.Load()
	if err != nil {
		t.Fatal(err)
	}
	st := &original
	if err := g.checkAuthSelection(cfg, st); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir, dir+".old"); err != nil {
		t.Skip(err)
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if e, ok := g.checkAuthSelection(cfg, st).(cliError); !ok || e.exit != 6 {
		t.Fatal("state replacement went undetected")
	}
}

func TestSetupMissingDirectoryDetectsChangedAncestor(t *testing.T) {
	link := filepath.Join(t.TempDir(), "current")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Skip(err)
	}
	path := filepath.Join(link, "missing", "nested", "config.toml")
	snapshot, err := readConfigurationSnapshot(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Fatal(err)
	}
	if e, ok := snapshot.check(path).(cliError); !ok || e.exit != 6 {
		t.Fatal("changed ancestor accepted")
	}
}

func TestSetupRejectsInsertedSymlinks(t *testing.T) {
	for _, missing := range []bool{false, true} {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.toml")
		if missing {
			path = filepath.Join(dir, "missing", "nested", "config.toml")
		} else if err := config.Save(path, config.Default()); err != nil {
			t.Fatal(err)
		}
		s, err := readConfigurationSnapshot(path)
		if err != nil {
			t.Fatal(err)
		}
		link := path
		if missing {
			link = filepath.Join(dir, "missing")
		} else if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(t.TempDir(), link); err != nil {
			t.Skip(err)
		}
		if e, ok := s.check(path).(cliError); !ok || e.exit != 6 {
			t.Fatal("expected configuration conflict")
		}
	}
}

func TestSetupMissingDirectoryWithForwardSlashes(t *testing.T) {
	path := filepath.ToSlash(filepath.Join(t.TempDir(), "one", "two", "config.toml"))
	snapshot, err := readConfigurationSnapshot(path)
	if err != nil || len(snapshot.missing) != 2 {
		t.Fatalf("missing directories %v, error %v", snapshot.missing, err)
	}
}

func TestFileAuthRejectsRetargetedAlias(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "current")
	path := filepath.Join(dir, "a")
	if err := config.Save(path, config.Default()); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(path+"b", config.Default()); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, link); err != nil {
		t.Skip(err)
	}
	path, err := filepath.EvalSymlinks(link)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := readConfigurationSnapshot(path)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := lockConfiguration(path)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := snapshot.checkFileAuth(link, path, lock); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path+"b", link); err != nil {
		t.Fatal(err)
	}
	for _, l := range []*store.ConfigurationLock{lock, nil} {
		if e, ok := snapshot.checkFileAuth(link, path, l).(cliError); !ok || e.exit != 6 {
			t.Fatal("retargeted path accepted")
		}
	}
}

func TestFileAuthGuardedLogoutRejectsDifferentSession(t *testing.T) {
	cfg := config.Default()
	st := &model.State{}
	st.Bridge.ActiveUsername = "b"
	st.Auth.Username = "a"
	st.Auth.LoggedIn = true
	_, changed, err := fileAuthApp(t).cmdAuth("logout", nil, globalOptions{expectAccount: "b"}, cfg, st)
	if e, ok := err.(cliError); !ok || e.exit != 2 || changed || !st.Auth.LoggedIn {
		t.Fatal("wrong session logged out")
	}
}

func TestKeychainRejectsRetargetedStateParent(t *testing.T) {
	link := filepath.Join(t.TempDir(), "current")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Skip(err)
	}
	w, err := store.New(filepath.Join(link, "state.json")).LockWriter()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	cfg := config.Default()
	cfg.Bridge.Username = "user@example.invalid"
	g := globalOptions{authWriter: w}
	if err := checkSetupAccount(w, cfg); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{checkSetupAccount(w, cfg), g.checkAuthSelection(cfg, &model.State{})} {
		if e, ok := err.(cliError); !ok || e.exit != 6 {
			t.Fatalf("expected state conflict, got %v", err)
		}
	}
}

type migrationEditVault struct {
	*memoryVault
	edit func()
}

func (v migrationEditVault) Add(i keychain.Item, password string, ui bool) error {
	v.edit()
	return v.memoryVault.Add(i, password, ui)
}

func TestMigrationRechecksBothSourceFiles(t *testing.T) {
	for _, kind := range []string{"password", "replacement", "safety", "whitespace"} {
		t.Run(kind, func(t *testing.T) {
			app, v := newKeychainApp(t)
			args := imapCommandArgs(t, newWorkflowServer(t, &workflowServer{}))
			cfg, err := config.Load(args[2])
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "password")
			cfg.Bridge.PasswordFile = path
			if err := os.WriteFile(path, []byte("fixture-password"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := config.Save(args[2], cfg); err != nil {
				t.Fatal(err)
			}
			app.vault = migrationEditVault{v, func() {
				switch kind {
				case "safety":
					cfg.Safety.AllowForceSend = false
					err = config.Save(args[2], cfg)
				case "whitespace":
					err = os.WriteFile(path, []byte(" fixture-password "), 0600)
				case "password":
					err = os.WriteFile(path, []byte("rotated"), 0600)
				default:
					if err = os.Rename(path, path+".old"); err == nil {
						err = os.WriteFile(path, []byte("fixture-password"), 0600)
					}
				}
				if err != nil {
					t.Fatal(err)
				}
			}}
			app.runAuthFixture(t, args, 6, "auth", "migrate", "--to", "keychain")
			got, err := config.Load(args[2])
			if err != nil || got.Bridge != cfg.Bridge || got.Safety != cfg.Safety {
				t.Fatal("overwrote changed source")
			}
		})
	}
}

func TestKeychainReuseRechecksSharedItem(t *testing.T) {
	for _, remove := range []bool{false, true} {
		app, v := newKeychainApp(t)
		args := imapCommandArgs(t, newWorkflowServer(t, &workflowServer{}))
		cfg, err := config.Load(args[2])
		if err != nil {
			t.Fatal(err)
		}
		cfg.Bridge.SMTPPort = cfg.Bridge.IMAPPort
		item := credentialItem(cfg, cfg.Bridge.Username)
		v.items[item] = "fixture-password"
		input := &editDuringSetup{strings.NewReader("yes\n"), func() {
			if remove {
				delete(v.items, item)
			} else {
				v.items[item] = "rotated"
			}
		}}
		app.Stdin, app.Stderr = input, &bytes.Buffer{}
		check, outcome, err := app.setupKeychain(cfg, func() error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		if err := check(); err == nil || outcome != "reused" || v.writes != 0 {
			t.Fatal("stale credential accepted")
		}
	}
}

func TestKeychainReplacementRechecksOriginal(t *testing.T) {
	for _, interactive := range []bool{false, true} {
		for _, remove := range []bool{true, false} {
			app, v := newKeychainApp(t)
			args := imapCommandArgs(t, newWorkflowServer(t, &workflowServer{}))
			cfg, err := config.Load(args[2])
			if err != nil {
				t.Fatal(err)
			}
			item := credentialItem(cfg, cfg.Bridge.Username)
			if !remove {
				v.items[item] = "rotated"
			}
			check := func() error { return app.verifyCredential(item, "original", interactive, func() error { return nil }) }
			err = app.persistCredential(cfg, cfg.Bridge.Username, "fixture-password", interactive, true, check)
			if err == nil || v.writes != 0 || v.ui != interactive || v.reads != 1 {
				t.Fatalf("replacement check failed: %v", err)
			}
		}
	}
}

func TestSetupRejectsCoincidentPaths(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "shared")
	link := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(dir, link); err != nil {
		t.Skip(err)
	}
	for _, state := range []string{path, filepath.Join(link, "shared"), path + ".credentials.lock"} {
		fileAuthApp(t).runAuthFixture(t, []string{"--config", path, "--state", state, "--json"}, 2, "setup", "--non-interactive", "--username", "user@example.invalid")
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("published conflicting setup")
		}
	}
}

func TestKeychainLogoutPreservesOtherSession(t *testing.T) {
	app, _ := newKeychainApp(t)
	path := filepath.Join(t.TempDir(), "config.toml")
	cfg := config.Default()
	cfg.Bridge.CredentialStore = "keychain"
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	st := &model.State{}
	st.Auth.Username = "a"
	st.Auth.LoggedIn = true
	st.Bridge.ActiveUsername = "b"
	app.Stderr = &bytes.Buffer{}
	_, _, err := app.keychainAuth("logout", []string{"--yes"}, globalOptions{config: path}, cfg, st)
	if err != nil || !st.Auth.LoggedIn || st.Auth.LastLogoutAt != nil {
		t.Fatalf("unrelated session changed: %v", err)
	}
}

func TestSetupPathCaseMatchesFilesystem(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "mail")
	state := filepath.Join(dir, "MAIL")
	lock, err := lockConfiguration(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	_, err = os.Stat(state + ".credentials.lock")
	if setupPathsOverlap(cfg, state) != (err == nil) {
		t.Fatal("case comparison disagrees with filesystem")
	}
}

func TestKeychainHumanMigrationSummary(t *testing.T) {
	app, _ := newKeychainApp(t)
	args := imapCommandArgs(t, newWorkflowServer(t, &workflowServer{}))
	cfg, err := config.Load(args[2])
	if err != nil {
		t.Fatal(err)
	}
	cfg.Bridge.PasswordFile = filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(cfg.Bridge.PasswordFile, []byte("fixture-password"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(args[2], cfg); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PMAIL_OUTPUT", "human")
	out := app.runAuthFixture(t, args[1:], 0, "auth", "migrate", "--to", "keychain")
	if !strings.Contains(out, credentialTarget(cfg, cfg.Bridge.Username)) || !strings.Contains(out, "password file was retained") {
		t.Fatal(out)
	}
	out = app.runAuthFixture(t, args[1:], 0, "auth", "logout", "--yes")
	if !strings.Contains(out, "Signed out") || !strings.Contains(out, cfg.Bridge.Username) {
		t.Fatal(out)
	}
}

type stateChangeOnDelete struct {
	*memoryVault
	edit func()
}

func (v stateChangeOnDelete) Delete(i keychain.Item, ui bool) error {
	v.edit()
	return v.memoryVault.Delete(i, ui)
}

type editBeforeSave struct{ stateChangeOnDelete }
type publicationLock struct {
	*memoryVault
	checked bool
	edit    func()
}

func (l *publicationLock) Close() error { return nil }
func (l *publicationLock) Valid() bool {
	if l.deletes > 0 {
		if l.checked {
			l.edit()
		}
		l.checked = true
	}
	return true
}

type editCloser func()

func (edit editCloser) Close() error { edit(); return nil }

func (v editBeforeSave) Lock(keychain.Item) (io.Closer, error) {
	return &publicationLock{memoryVault: v.memoryVault, edit: v.edit}, nil
}

func (v editBeforeSave) Delete(i keychain.Item, ui bool) error {
	return v.memoryVault.Delete(i, ui)
}

func TestKeychainLogoutRechecksAfterAuthorization(t *testing.T) {
	for _, late := range []bool{false, true} {
		t.Run(map[bool]string{false: "during deletion", true: "before save"}[late], func(t *testing.T) {
			app, v := newKeychainApp(t)
			dir := t.TempDir()
			path := filepath.Join(dir, "config.toml")
			state := filepath.Join(dir, "state.json")
			cfg := config.Default()
			cfg.Bridge.CredentialStore = "keychain"
			cfg.Bridge.Username = "a"
			if err := config.Save(path, cfg); err != nil {
				t.Fatal(err)
			}
			v.items[credentialItem(cfg, "a")] = "fixture-password"
			change := stateChangeOnDelete{v, func() {
				if err := os.WriteFile(state, []byte(`{"bridge":{"activeUsername":"b"}}`), 0600); err != nil {
					t.Fatal(err)
				}
			}}
			app.vault = change
			if late {
				app.vault = editBeforeSave{change}
			}
			out := app.runAuthFixture(t, []string{"--json", "--config", path, "--state", state}, 6, "auth", "logout", "--yes")
			saved, err := store.New(state).Load()
			if err != nil || saved.Bridge.ActiveUsername != "b" || !strings.Contains(out, "Keychain password removed") {
				t.Fatal(out, err)
			}
		})
	}
}

func TestSetupUnicodeAliasMatchesFilesystem(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "caf\u00e9")
	state := filepath.Join(dir, "cafe\u0301")
	lock, err := lockConfiguration(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	_, err = os.Stat(state + ".credentials.lock")
	if setupPathsOverlap(cfg, state) != (err == nil) {
		t.Fatal("Unicode alias comparison disagrees with filesystem")
	}
}

func TestFileAuthRejectsStateAtConfigurationLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := config.Save(path, config.Default()); err != nil {
		t.Fatal(err)
	}
	state := path + ".credentials.lock"
	for _, action := range []string{"login", "logout"} {
		fileAuthApp(t).runAuthFixture(t, []string{"--json", "--config", path, "--state", state}, 2, "auth", action)
		for _, p := range []string{state, state + ".lock"} {
			if _, err := os.Stat(p); !os.IsNotExist(err) {
				t.Fatal("created lock before overlap check")
			}
		}
	}
}

func TestFileAuthRechecksLockAlias(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := config.Save(path, config.Default()); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(dir, "CONFIG.TOML.credentials.lock")
	if _, err := os.Stat(filepath.Join(dir, "CONFIG.TOML")); err != nil {
		t.Skip("case-sensitive volume")
	}
	fileAuthApp(t).runAuthFixture(t, []string{"--json", "--config", path, "--state", state}, 2, "auth", "logout")
	info, err := os.Stat(path + ".credentials.lock")
	if !os.IsNotExist(err) {
		t.Fatalf("unexpected credential lock: %v %v", info, err)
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

func TestStateWriterRejectsLockAlias(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := config.Save(path, config.Default()); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(dir, "CONFIG.TOML.credentials.lock")
	if _, err := os.Stat(filepath.Join(dir, "CONFIG.TOML")); err != nil {
		t.Skip("case-sensitive volume")
	}
	fileAuthApp(t).runAuthFixture(t, []string{"--json", "--config", path, "--state", state}, 2, "bridge", "account", "use", "--username", "a")
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatal("wrote state at credential lock")
	}
}

func TestKeychainLogoutPreservesConcurrentHistory(t *testing.T) {
	app, v := newKeychainApp(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	state := filepath.Join(dir, "state.json")
	cfg := config.Default()
	cfg.Bridge.CredentialStore = "keychain"
	cfg.Bridge.Username = "a"
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	app.vault = stateChangeOnDelete{v, func() {
		if err := os.WriteFile(state, []byte(`{"bridge":{"keychainUsernames":["new"]}}`), 0600); err != nil {
			t.Fatal(err)
		}
	}}
	app.runAuthFixture(t, []string{"--json", "--config", path, "--state", state}, 6, "auth", "logout", "--yes")
	saved, err := store.New(state).Load()
	if err != nil || len(saved.Bridge.KeychainUsernames) != 1 || saved.Bridge.KeychainUsernames[0] != "new" {
		t.Fatal("lost account history")
	}
}

func TestSetupRejectsDanglingStateSymlink(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.toml")
	state := filepath.Join(dir, "state.json")
	if err := os.Symlink("config.toml", state); err != nil {
		t.Skip(err)
	}
	for _, prefix := range [][]string{{}, {"--dry-run"}} {
		via := filepath.Join(dir, "new") + "/../state.json"
		fileAuthApp(t).runAuthFixture(t, append(prefix, "--json", "--config", cfg, "--state", via), 2, "setup", "--non-interactive", "--username", "user@example.invalid")
		if _, err := os.Stat(filepath.Join(dir, "new")); !os.IsNotExist(err) {
			t.Fatal("setup created intermediate directory")
		}
	}
	fileAuthApp(t).runAuthFixture(t, []string{"--json", "--config", cfg, "--state", state}, 2, "setup", "--non-interactive", "--username", "user@example.invalid")
	if _, err := os.Stat(cfg); !os.IsNotExist(err) {
		t.Fatal("setup populated a dangling state alias")
	}
}

func TestSetupRejectsAncestorDestinationsBeforeProvisioning(t *testing.T) {
	for _, pair := range [][2]string{{"profile", "profile/state"}, {"profile/config", "profile"}, {"profile", "profile.credentials.lock/state"}, {"profile.lock/config", "profile"}} {
		dir := t.TempDir()
		cfg, state := filepath.Join(dir, pair[0]), filepath.Join(dir, pair[1])
		fileAuthApp(t).runAuthFixture(t, []string{"--json", "--config", cfg, "--state", state}, 2, "setup", "--non-interactive", "--username", "user@example.invalid")
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 0 {
			t.Fatal("created conflicting setup paths")
		}
	}
}

func TestSetupRejectsTemporaryAncestorCollisions(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, "profile")
	for _, component := range []string{"profile", "profile.lock"} {
		path := filepath.Join(dir, component) + "/../config.toml"
		fileAuthApp(t).runAuthFixture(t, []string{"--json", "--config", path, "--state", state}, 2, "setup", "--non-interactive", "--username", "user@example.invalid")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("created an intermediate directory")
	}
}

func TestSetupResolvesSymlinksAfterParentTraversal(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	if err := os.Mkdir(real, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(dir, "alias")); err != nil {
		t.Skip(err)
	}
	state := filepath.Join(dir, "missing") + "/../alias/profile"
	cfg := filepath.Join(real, "profile", "config.toml")
	fileAuthApp(t).runAuthFixture(t, []string{"--json", "--config", cfg, "--state", state}, 2, "setup", "--non-interactive", "--username", "user@example.invalid")
	for _, p := range []string{filepath.Join(dir, "missing"), filepath.Join(real, "profile")} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatal("created conflicting directory")
		}
	}
}

func TestKeychainSetupPublicationConflictReportsOutcome(t *testing.T) {
	for _, outcome := range []string{"added", "replaced", "reused"} {
		err := credentialOutcome(configurationChanged(), outcome, config.Default(), "user@example.invalid")
		if e, ok := err.(cliError); !ok || e.exit != 6 || !strings.Contains(e.msg, "password "+outcome) || !strings.Contains(e.msg, "user@example.invalid") || !strings.Contains(e.msg, "Configuration was not saved") {
			t.Fatal(err)
		}
	}
}

func TestSetupRejectsHardLinkedLocksAcrossDirectories(t *testing.T) {
	cfg, state := filepath.Join(t.TempDir(), "config"), filepath.Join(t.TempDir(), "state")
	if err := os.WriteFile(cfg+".credentials.lock", nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(cfg+".credentials.lock", state+".lock"); err != nil {
		t.Skip(err)
	}
	fileAuthApp(t).runAuthFixture(t, []string{"--json", "--config", cfg, "--state", state}, 2, "setup", "--non-interactive", "--username", "user@example.invalid")
}

func TestSetupKeepsExistingAliasAfterParentTraversal(t *testing.T) {
	dir := t.TempDir()
	target := t.TempDir()
	if err := os.Symlink(target, filepath.Join(dir, "alias")); err != nil {
		t.Skip(err)
	}
	cfg := filepath.Join(dir, "missing") + "/../alias/config.toml"
	fileAuthApp(t).runAuthFixture(t, []string{"--json", "--config", cfg, "--state", filepath.Join(dir, "state")}, 0, "setup", "--non-interactive", "--username", "user@example.invalid")
	if _, err := config.Load(filepath.Join(target, "config.toml")); err != nil {
		t.Fatal(err)
	}
}

type removedAfterReadVault struct{ *memoryVault }

func (v removedAfterReadVault) Read(i keychain.Item, ui bool) (string, error) {
	pass, err := v.memoryVault.Read(i, ui)
	delete(v.items, i)
	return pass, err
}

func TestMigrationDoesNotRestoreDeletedItem(t *testing.T) {
	app, v := newKeychainApp(t)
	app.vault = removedAfterReadVault{v}
	args := imapCommandArgs(t, newWorkflowServer(t, &workflowServer{}))
	cfg, err := config.Load(args[2])
	if err != nil {
		t.Fatal(err)
	}
	cfg.Bridge.PasswordFile = filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(cfg.Bridge.PasswordFile, []byte("fixture-password"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(args[2], cfg); err != nil {
		t.Fatal(err)
	}
	v.items[credentialItem(cfg, cfg.Bridge.Username)] = "fixture-password"
	app.runAuthFixture(t, args, 3, "auth", "migrate", "--to", "keychain")
	current, err := config.Load(args[2])
	if err != nil || current.Bridge != cfg.Bridge || v.writes != 0 {
		t.Fatal("migration restored deleted password or changed configuration")
	}
}

func TestKeychainUncertainStatePublication(t *testing.T) {
	err := authStateFailure(stateSaveError(store.ErrCheckpointUncertain), "Keychain password removed").(cliError)
	if err.exit != 1 || !strings.Contains(err.msg, "Keychain password removed") || !strings.Contains(err.hint, "published") || strings.Contains(err.hint, "not saved") {
		t.Fatal(err.msg, err.hint)
	}
}

type observeUnlock struct {
	*memoryVault
	onClose func()
}

func (v observeUnlock) Lock(keychain.Item) (io.Closer, error) { return editCloser(v.onClose), nil }

func TestKeychainLocksThroughMigrationPublication(t *testing.T) {
	app, v := newKeychainApp(t)
	args := imapCommandArgs(t, newWorkflowServer(t, &workflowServer{}))
	cfg, err := config.Load(args[2])
	if err != nil {
		t.Fatal(err)
	}
	cfg.Bridge.PasswordFile = filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(cfg.Bridge.PasswordFile, []byte("fixture-password"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(args[2], cfg); err != nil {
		t.Fatal(err)
	}
	released := false
	app.vault = observeUnlock{v, func() {
		released = true
		saved, err := store.New(args[4]).Load()
		if err != nil || !saved.Auth.LoggedIn || saved.Auth.Username != cfg.Bridge.Username {
			t.Error("item unlocked before account publication", err)
		}
		if lock, err := store.LockConfiguration(args[2]); err == nil {
			lock.Close()
			t.Error("configuration unlocked early")
		}
	}}
	app.runAuthFixture(t, args, 0, "auth", "migrate", "--to", "keychain")
	if !released {
		t.Fatal("credential lock leaked")
	}
}
