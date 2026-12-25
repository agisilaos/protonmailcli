package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"protonmailcli/internal/config"
	"protonmailcli/internal/keychain"
	"protonmailcli/internal/model"
	"protonmailcli/internal/store"
)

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

func TestUnsupportedMigrationDoesNotPreviewOrReadFile(t *testing.T) {
	if keychain.Supported {
		t.Skip("requires a build without Keychain support")
	}
	cfg := config.Default()
	cfg.Bridge.Username = "user@example.invalid"
	cfg.Bridge.PasswordFile = filepath.Join(t.TempDir(), "does-not-exist")
	for _, preview := range []bool{true, false} {
		_, _, err := (App{}).cmdAuth(accountTestRoute(t, "auth", "migrate", "--to", "keychain"), globalOptions{dryRun: preview}, cfg, &model.State{})
		if ce, ok := err.(cliError); !ok || ce.exit != 3 || ce.msg != keychain.ErrUnavailable.Error() {
			t.Fatalf("preview %t: %v", preview, err)
		}
	}
}

func TestMigrationDetectsReplacedStateDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	w, err := store.New(filepath.Join(dir, "state.json")).LockWriter()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	original, err := w.Load()
	if err != nil {
		t.Fatal(err)
	}
	publication := authPublication{writer: w, selected: original}
	if err := publication.checkSelection(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir, dir+".old"); err != nil {
		t.Skip(err)
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if e, ok := publication.checkSelection().(cliError); !ok || e.exit != 6 {
		t.Fatal("state replacement went undetected")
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
