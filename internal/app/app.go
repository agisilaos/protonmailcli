package app

import (
	"fmt"
	"io"
	"os"
	"time"

	"golang.org/x/term"

	"protonmailcli/internal/config"
	"protonmailcli/internal/keychain"
	"protonmailcli/internal/model"
	"protonmailcli/internal/output"
)

type App struct {
	vault           keychain.Store
	transport       mailTransport
	loadState       func(write bool, operation string, keys ...string) error
	stateWriteError func() error
	checkpoint      func(model.State) error
	Stdout          io.Writer
	Stderr          io.Writer
	Stdin           io.Reader
}

var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

func Run(args []string, in io.Reader, out io.Writer, errw io.Writer) int {
	a := App{Stdout: out, Stderr: errw, Stdin: in}
	return a.run(args)
}

func (a App) runCommand(args []string) int {
	start := time.Now()
	requestID := fmt.Sprintf("req_%d", time.Now().UnixNano())
	g, rest, err := parseGlobal(args)
	if err != nil {
		_ = output.PrintError(a.Stdout, fallbackMode(g.mode), "usage_error", err.Error(), "Use --help for usage", "usage", false, g.profile, requestID, start)
		return 2
	}
	if g.showVer {
		fmt.Fprintf(a.Stdout, "protonmailcli %s (%s) %s\n", Version, Commit, Date)
		return 0
	}
	if g.showHelp || len(rest) == 0 {
		printHelp(a.Stdout)
		return 0
	}

	leaf := leafCommand{args: rest}
	if data, handled, err := leaf.offlineHelp(g, a.Stdout); handled {
		if err == nil {
			err = output.PrintSuccess(a.Stdout, fallbackMode(g.mode), data, g.profile, requestID, start)
		}
		if err != nil {
			fmt.Fprintf(a.Stderr, "output: %v\n", err)
			return 1
		}
		return 0
	}
	if err := leaf.validateArguments(); err != nil {
		return a.exitWithError(err, fallbackMode(g.mode), g.profile, requestID, start)
	}

	local := useLocalStateMode()
	if err := g.validateAccountScope(rest, local); err != nil {
		return a.exitWithError(err, fallbackMode(g.mode), g.profile, requestID, start)
	}

	if rest[0] == "completion" {
		if err := cmdCompletion(a.Stdout, rest[1:]); err != nil {
			return a.exitWithError(err, fallbackMode(g.mode), g.profile, requestID, start)
		}
		return 0
	}

	return a.runConfigured(&leaf, g, local, requestID, start)
}

func (a App) runConfigured(leaf *leafCommand, g globalOptions, local bool, requestID string, start time.Time) int {
	rest := leaf.args
	if g.config == "" {
		g.config = config.DefaultConfigPath()
	}
	if g.statePath == "" {
		g.statePath = config.DefaultStatePath()
	}
	if rest[0] == "setup" {
		if err := a.cmdSetup(rest[1:], g, g.config); err != nil {
			return a.exitWithError(err, fallbackMode(g.mode), g.profile, requestID, start)
		}
		if mode := fallbackMode(g.mode); mode != output.ModeHuman {
			_ = output.PrintSuccess(a.Stdout, mode, setupResponse{Configured: !g.dryRun, ConfigPath: g.config, DryRun: g.dryRun}, g.profile, requestID, start)
		}
		return 0
	}

	if len(rest) > 1 && rest[0] == "auth" && rest[1] == "migrate" {
		if info, err := os.Lstat(config.Expand(g.config)); err == nil && !info.Mode().IsRegular() {
			return a.exitWithError(cliError{exit: 3, code: "config_error", msg: "migration requires a regular configuration file", hint: "Use --config with the real file path."}, fallbackMode(g.mode), g.profile, requestID, start)
		}
	}
	cfg, err := g.loadConfig()
	if err != nil {
		if ce, ok := err.(cliError); ok && ce.code == "config_missing" {
			issue, details := missingConfiguration(g, rest[0] == "doctor", g.config)
			return a.exitWithError(issue, fallbackMode(g.mode), g.profile, requestID, start, details)
		}
		return a.exitWithError(err, fallbackMode(g.mode), g.profile, requestID, start)
	}
	cfg.AllowKeychainUI = !g.noInput && !g.dryRun && a.stdinIsTTY()
	route := commandRoute{resource: rest[0], local: local, flags: leaf.flags}
	if len(rest) > 1 {
		route.action, route.args = rest[1], rest[2:]
	}
	data, err := a.dispatchWithState(route, g, cfg)
	if err != nil {
		return a.exitWithError(err, g.mode, g.profile, requestID, start, data)
	}
	if g.dryRun {
		fmt.Fprintln(a.Stderr, "dry-run: no changes applied")
	}
	if status, ok := data.(credentialStatus); ok && g.mode == output.ModeHuman {
		fmt.Fprintf(a.Stdout, "Account       %q\nCredentials   macOS Keychain\nStatus        %s (IMAP login not tested)\nBridge        %q\n", status.Username, status.Status, status.Bridge)
		return 0
	}
	if rest[0] == "auth" && g.mode == output.ModeHuman && !g.dryRun {
		if result, ok := data.(authLoginResponse); ok && cfg.Bridge.CredentialStore == "keychain" {
			if result.LoggedIn {
				fmt.Fprintf(a.Stdout, "Verified IMAP login and saved the Bridge password for %q in macOS Keychain.\n", result.Username)
			} else {
				fmt.Fprintf(a.Stdout, "Signed out %q. No Keychain password remains for this account and endpoint.\n", result.Username)
			}
			return 0
		}
		if result, ok := data.(map[string]any); ok && rest[1] == "migrate" {
			username, _ := result["username"].(string)
			fmt.Fprintf(a.Stdout, "Verified IMAP login and switched %s to macOS Keychain. The original password file was retained.\n", credentialTarget(cfg, username))
			return 0
		}
	}
	if rest[0] == "doctor" && g.mode == output.ModeHuman {
		fmt.Fprintln(a.Stdout, "IMAP and SMTP TLS checks passed. Credential settings are present.")
		if !useLocalStateMode() {
			fmt.Fprintf(a.Stdout, "To test IMAP login, replace the example username with your Bridge username.\n  %s --expect-account user@example.invalid mailbox list\n", g.setupCLI())
		}
		return 0
	}
	_ = output.PrintSuccess(a.Stdout, g.mode, data, g.profile, requestID, start)
	return normalizeExitCode(data)
}

func (a App) stdinIsTTY() bool {
	f, ok := a.Stdin.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}
